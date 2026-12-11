package raft

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	bolt "go.etcd.io/bbolt"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authn"
	"github.com/anchor-safe/ans/internal/store"
)

var _ authn.Store = (*Store)(nil)
var _ authn.AuditedStore = (*Store)(nil)

func (f *FSM) applyPutUser(cmd command) ApplyResult {
	user := cmd.User
	if user == nil || user.ID == "" || user.IdentityID == "" || user.PasswordHash == "" {
		return ApplyResult{Code: codeInvalid, Message: "user id, identity id and password hash are required"}
	}
	user.Username = authn.NormalizeUsername(user.Username)
	if err := authn.ValidateUsername(user.Username); err != nil {
		return ApplyResult{Code: codeInvalid, Message: err.Error()}
	}
	if user.Source == "" {
		user.Source = authn.SourceLocal
	}
	if err := validateAuditEvents(cmd.Audit); err != nil {
		return ApplyResult{Code: codeInvalid, Message: err.Error()}
	}
	raw, err := json.Marshal(user)
	if err != nil {
		return ApplyResult{Code: codeInvalid, Message: err.Error()}
	}
	err = f.db.Update(func(tx *bolt.Tx) error {
		users := tx.Bucket([]byte(usersBucket))
		names := tx.Bucket([]byte(usernamesBucket))
		links := tx.Bucket([]byte(userIdentitiesBucket))
		if existing := names.Get([]byte(user.Username)); existing != nil && string(existing) != user.ID {
			return authn.ErrUsernameTaken
		}
		if existing := links.Get([]byte(user.IdentityID)); existing != nil && string(existing) != user.ID {
			return authn.ErrIdentityLinked
		}
		if current := users.Get([]byte(user.ID)); current != nil {
			var old authn.User
			if err := json.Unmarshal(current, &old); err == nil {
				if old.Username != "" && old.Username != user.Username {
					if err := names.Delete([]byte(old.Username)); err != nil {
						return err
					}
				}
				if old.IdentityID != "" && old.IdentityID != user.IdentityID {
					if err := links.Delete([]byte(old.IdentityID)); err != nil {
						return err
					}
				}
			}
		}
		if err := users.Put([]byte(user.ID), raw); err != nil {
			return err
		}
		if err := names.Put([]byte(user.Username), []byte(user.ID)); err != nil {
			return err
		}
		if err := links.Put([]byte(user.IdentityID), []byte(user.ID)); err != nil {
			return err
		}
		return appendAuditTx(tx, cmd.Audit, cmd.AuditMax)
	})
	switch {
	case errors.Is(err, authn.ErrUsernameTaken):
		return ApplyResult{Code: codeConflict, Message: "username already exists"}
	case errors.Is(err, authn.ErrIdentityLinked):
		return ApplyResult{Code: codeConflict, Message: "identity is already linked to a user"}
	case errors.Is(err, errAuditUnavailable):
		return ApplyResult{Code: codeAuditUnavailable, Message: err.Error()}
	case err != nil:
		return ApplyResult{Code: codeInvalid, Message: err.Error()}
	}
	return ApplyResult{}
}

func (f *FSM) applyDeleteUser(cmd command) ApplyResult {
	if cmd.UserID == "" {
		return ApplyResult{Code: codeInvalid, Message: "user id is required"}
	}
	if err := validateAuditEvents(cmd.Audit); err != nil {
		return ApplyResult{Code: codeInvalid, Message: err.Error()}
	}
	err := f.db.Update(func(tx *bolt.Tx) error {
		users := tx.Bucket([]byte(usersBucket))
		raw := users.Get([]byte(cmd.UserID))
		if raw == nil {
			return authn.ErrNotFound
		}
		var user authn.User
		if err := json.Unmarshal(raw, &user); err != nil {
			return err
		}
		if err := users.Delete([]byte(cmd.UserID)); err != nil {
			return err
		}
		if err := tx.Bucket([]byte(usernamesBucket)).Delete([]byte(user.Username)); err != nil {
			return err
		}
		if err := tx.Bucket([]byte(userIdentitiesBucket)).Delete([]byte(user.IdentityID)); err != nil {
			return err
		}
		if err := deleteUserSessionsTx(tx, cmd.UserID); err != nil {
			return err
		}
		return appendAuditTx(tx, cmd.Audit, cmd.AuditMax)
	})
	switch {
	case errors.Is(err, authn.ErrNotFound):
		return ApplyResult{Code: codeNotFound, Message: "user does not exist"}
	case errors.Is(err, errAuditUnavailable):
		return ApplyResult{Code: codeAuditUnavailable, Message: err.Error()}
	case err != nil:
		return ApplyResult{Code: codeInvalid, Message: err.Error()}
	}
	return ApplyResult{}
}

func (f *FSM) applyPutSession(cmd command) ApplyResult {
	session := cmd.Session
	if session == nil || session.TokenHash == "" || session.UserID == "" || session.IdentityID == "" || session.ExpiresAt.IsZero() {
		return ApplyResult{Code: codeInvalid, Message: "session token hash, user, identity and expiry are required"}
	}
	raw, err := json.Marshal(session)
	if err != nil {
		return ApplyResult{Code: codeInvalid, Message: err.Error()}
	}
	err = f.db.Update(func(tx *bolt.Tx) error {
		sessions := tx.Bucket([]byte(sessionsBucket))
		index := tx.Bucket([]byte(userSessionsBucket))
		if existing := sessions.Get([]byte(session.TokenHash)); existing != nil {
			var old authn.Session
			if err := json.Unmarshal(existing, &old); err == nil && old.UserID != "" && old.UserID != session.UserID {
				if err := index.Delete([]byte(old.UserID + "/" + session.TokenHash)); err != nil {
					return err
				}
			}
		}
		if err := sessions.Put([]byte(session.TokenHash), raw); err != nil {
			return err
		}
		return index.Put([]byte(session.UserID+"/"+session.TokenHash), []byte{1})
	})
	if err != nil {
		return ApplyResult{Code: codeInvalid, Message: err.Error()}
	}
	return ApplyResult{}
}

func (f *FSM) applyDeleteSession(cmd command) ApplyResult {
	if cmd.TokenHash == "" {
		return ApplyResult{Code: codeInvalid, Message: "session token hash is required"}
	}
	err := f.db.Update(func(tx *bolt.Tx) error { return deleteSessionTx(tx, cmd.TokenHash) })
	if errors.Is(err, authn.ErrNotFound) {
		return ApplyResult{Code: codeNotFound, Message: "session does not exist"}
	}
	if err != nil {
		return ApplyResult{Code: codeInvalid, Message: err.Error()}
	}
	return ApplyResult{}
}

func (f *FSM) applyDeleteUserSessions(cmd command) ApplyResult {
	if cmd.UserID == "" {
		return ApplyResult{Code: codeInvalid, Message: "user id is required"}
	}
	err := f.db.Update(func(tx *bolt.Tx) error { return deleteUserSessionsTx(tx, cmd.UserID) })
	if err != nil {
		return ApplyResult{Code: codeInvalid, Message: err.Error()}
	}
	return ApplyResult{}
}

// ListUsers returns users sorted by username.
func (f *FSM) ListUsers() ([]authn.User, error) {
	var out []authn.User
	err := f.db.View(func(tx *bolt.Tx) error {
		bucket := tx.Bucket([]byte(usersBucket))
		if bucket == nil {
			return nil
		}
		return bucket.ForEach(func(_, value []byte) error {
			var user authn.User
			if err := json.Unmarshal(value, &user); err != nil {
				return err
			}
			out = append(out, user)
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Username < out[j].Username })
	return out, nil
}

// GetUser returns a user by id.
func (f *FSM) GetUser(id string) (authn.User, error) {
	var user authn.User
	err := f.db.View(func(tx *bolt.Tx) error {
		return unmarshalUser(tx.Bucket([]byte(usersBucket)).Get([]byte(id)), &user)
	})
	return user, err
}

// GetUserByUsername returns a user by normalized username.
func (f *FSM) GetUserByUsername(username string) (authn.User, error) {
	var user authn.User
	err := f.db.View(func(tx *bolt.Tx) error {
		names := tx.Bucket([]byte(usernamesBucket))
		users := tx.Bucket([]byte(usersBucket))
		id := names.Get([]byte(authn.NormalizeUsername(username)))
		if id == nil {
			return authn.ErrNotFound
		}
		return unmarshalUser(users.Get(id), &user)
	})
	return user, err
}

// GetUserByIdentity returns the user linked to identityID.
func (f *FSM) GetUserByIdentity(identityID string) (authn.User, error) {
	var user authn.User
	err := f.db.View(func(tx *bolt.Tx) error {
		links := tx.Bucket([]byte(userIdentitiesBucket))
		users := tx.Bucket([]byte(usersBucket))
		id := links.Get([]byte(identityID))
		if id == nil {
			return authn.ErrNotFound
		}
		return unmarshalUser(users.Get(id), &user)
	})
	return user, err
}

// ListSessions returns sessions of one user.
func (f *FSM) ListSessions(userID string) ([]authn.Session, error) {
	var out []authn.Session
	err := f.db.View(func(tx *bolt.Tx) error {
		sessions := tx.Bucket([]byte(sessionsBucket))
		index := tx.Bucket([]byte(userSessionsBucket))
		prefix := []byte(userID + "/")
		return index.ForEach(func(key, _ []byte) error {
			if !strings.HasPrefix(string(key), string(prefix)) {
				return nil
			}
			var session authn.Session
			if err := unmarshalSession(sessions.Get([]byte(strings.TrimPrefix(string(key), string(prefix)))), &session); err != nil {
				return err
			}
			out = append(out, session)
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

// GetSession returns a session by token hash.
func (f *FSM) GetSession(tokenHash string) (authn.Session, error) {
	var session authn.Session
	err := f.db.View(func(tx *bolt.Tx) error {
		return unmarshalSession(tx.Bucket([]byte(sessionsBucket)).Get([]byte(tokenHash)), &session)
	})
	return session, err
}

func deleteSessionTx(tx *bolt.Tx, tokenHash string) error {
	sessions := tx.Bucket([]byte(sessionsBucket))
	raw := sessions.Get([]byte(tokenHash))
	if raw == nil {
		return authn.ErrNotFound
	}
	var session authn.Session
	if err := json.Unmarshal(raw, &session); err != nil {
		return err
	}
	if err := sessions.Delete([]byte(tokenHash)); err != nil {
		return err
	}
	return tx.Bucket([]byte(userSessionsBucket)).Delete([]byte(session.UserID + "/" + tokenHash))
}

func deleteUserSessionsTx(tx *bolt.Tx, userID string) error {
	sessions := tx.Bucket([]byte(sessionsBucket))
	index := tx.Bucket([]byte(userSessionsBucket))
	prefix := []byte(userID + "/")
	var hashes []string
	if err := index.ForEach(func(key, _ []byte) error {
		if strings.HasPrefix(string(key), string(prefix)) {
			hashes = append(hashes, strings.TrimPrefix(string(key), string(prefix)))
		}
		return nil
	}); err != nil {
		return err
	}
	for _, hash := range hashes {
		if err := index.Delete([]byte(userID + "/" + hash)); err != nil {
			return err
		}
		if err := sessions.Delete([]byte(hash)); err != nil {
			return err
		}
	}
	return nil
}

func unmarshalUser(raw []byte, user *authn.User) error {
	if raw == nil {
		return authn.ErrNotFound
	}
	return json.Unmarshal(raw, user)
}

func unmarshalSession(raw []byte, session *authn.Session) error {
	if raw == nil {
		return authn.ErrNotFound
	}
	return json.Unmarshal(raw, session)
}

// ListUsers reads local replicated state.
func (s *Store) ListUsers(context.Context) ([]authn.User, error) { return s.node.FSM().ListUsers() }

// GetUser reads local replicated state.
func (s *Store) GetUser(_ context.Context, id string) (authn.User, error) {
	return s.node.FSM().GetUser(id)
}

// GetUserByUsername reads local replicated state.
func (s *Store) GetUserByUsername(_ context.Context, username string) (authn.User, error) {
	return s.node.FSM().GetUserByUsername(username)
}

// GetUserByIdentity reads local replicated state.
func (s *Store) GetUserByIdentity(_ context.Context, identityID string) (authn.User, error) {
	return s.node.FSM().GetUserByIdentity(identityID)
}

// PutUser applies a user command through Raft.
func (s *Store) PutUser(_ context.Context, user authn.User) error {
	return s.putUser(user, nil, audit.Retention{})
}

// PutUserWithAudit writes the user and its audit event in one command.
func (s *Store) PutUserWithAudit(_ context.Context, user authn.User, event audit.Event, retention audit.Retention) error {
	return s.putUser(user, []audit.Event{event}, retention)
}

func (s *Store) putUser(user authn.User, events []audit.Event, retention audit.Retention) error {
	result, err := s.node.ApplyCommand(command{
		Op:       opPutUser,
		User:     &user,
		Audit:    events,
		AuditMax: retention.MaxEvents,
	})
	if err != nil {
		return mapLeadershipError(err)
	}
	switch result.Code {
	case "":
		return nil
	case codeConflict:
		if strings.Contains(result.Message, "username") {
			return authn.ErrUsernameTaken
		}
		return authn.ErrIdentityLinked
	case codeAuditUnavailable:
		return store.ErrAuditUnavailable
	default:
		return fmt.Errorf("fsm rejected user: %s", result.Message)
	}
}

// DeleteUser applies a delete command through Raft.
func (s *Store) DeleteUser(_ context.Context, id string) error {
	return s.deleteUser(id, nil, audit.Retention{})
}

// DeleteUserWithAudit removes the user and appends its audit event.
func (s *Store) DeleteUserWithAudit(_ context.Context, id string, event audit.Event, retention audit.Retention) error {
	return s.deleteUser(id, []audit.Event{event}, retention)
}

func (s *Store) deleteUser(id string, events []audit.Event, retention audit.Retention) error {
	result, err := s.node.ApplyCommand(command{
		Op:       opDeleteUser,
		UserID:   id,
		Audit:    events,
		AuditMax: retention.MaxEvents,
	})
	if err != nil {
		return mapLeadershipError(err)
	}
	switch result.Code {
	case "":
		return nil
	case codeNotFound:
		return authn.ErrNotFound
	case codeAuditUnavailable:
		return store.ErrAuditUnavailable
	default:
		return fmt.Errorf("fsm rejected user delete: %s", result.Message)
	}
}

// PutSession applies a session command through Raft.
func (s *Store) PutSession(_ context.Context, session authn.Session) error {
	result, err := s.node.ApplyCommand(command{Op: opPutSession, Session: &session})
	if err != nil {
		return mapLeadershipError(err)
	}
	if result.Code != "" {
		return fmt.Errorf("fsm rejected session: %s", result.Message)
	}
	return nil
}

// DeleteSession applies a session delete command through Raft.
func (s *Store) DeleteSession(_ context.Context, tokenHash string) error {
	result, err := s.node.ApplyCommand(command{Op: opDeleteSession, TokenHash: tokenHash})
	if err != nil {
		return mapLeadershipError(err)
	}
	switch result.Code {
	case "":
		return nil
	case codeNotFound:
		return authn.ErrNotFound
	default:
		return fmt.Errorf("fsm rejected session delete: %s", result.Message)
	}
}

// DeleteUserSessions removes every session of one user through Raft.
func (s *Store) DeleteUserSessions(_ context.Context, userID string) error {
	result, err := s.node.ApplyCommand(command{Op: opDeleteUserSessions, UserID: userID})
	if err != nil {
		return mapLeadershipError(err)
	}
	if result.Code != "" {
		return fmt.Errorf("fsm rejected session cleanup: %s", result.Message)
	}
	return nil
}

// ListSessions reads local replicated state.
func (s *Store) ListSessions(_ context.Context, userID string) ([]authn.Session, error) {
	return s.node.FSM().ListSessions(userID)
}

// GetSession reads local replicated state.
func (s *Store) GetSession(_ context.Context, tokenHash string) (authn.Session, error) {
	return s.node.FSM().GetSession(tokenHash)
}

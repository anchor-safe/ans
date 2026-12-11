package bbolt

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	bolt "go.etcd.io/bbolt"

	"github.com/anchor-safe/ans/internal/audit"
	"github.com/anchor-safe/ans/internal/authn"
)

const (
	usersBucket          = "users"
	usernamesBucket      = "usernames"
	userIdentitiesBucket = "user_identities"
	sessionsBucket       = "sessions"
	userSessionsBucket   = "user_sessions"
)

var _ authn.Store = (*Store)(nil)
var _ authn.AuditedStore = (*Store)(nil)

// ListUsers returns local users sorted by username.
func (s *Store) ListUsers(context.Context) ([]authn.User, error) {
	var out []authn.User
	err := s.db.View(func(tx *bolt.Tx) error {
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
		return nil, fmt.Errorf("list users: %w", err)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Username < out[j].Username })
	return out, nil
}

// GetUser returns a user by id.
func (s *Store) GetUser(_ context.Context, id string) (authn.User, error) {
	var user authn.User
	err := s.db.View(func(tx *bolt.Tx) error {
		bucket := tx.Bucket([]byte(usersBucket))
		if bucket == nil {
			return authn.ErrNotFound
		}
		return unmarshalUser(bucket.Get([]byte(id)), &user)
	})
	if err != nil {
		return authn.User{}, err
	}
	return user, nil
}

// GetUserByUsername returns a user by normalized username.
func (s *Store) GetUserByUsername(_ context.Context, username string) (authn.User, error) {
	key := authn.NormalizeUsername(username)
	var user authn.User
	err := s.db.View(func(tx *bolt.Tx) error {
		users := tx.Bucket([]byte(usersBucket))
		names := tx.Bucket([]byte(usernamesBucket))
		if users == nil || names == nil {
			return authn.ErrNotFound
		}
		id := names.Get([]byte(key))
		if id == nil {
			return authn.ErrNotFound
		}
		return unmarshalUser(users.Get(id), &user)
	})
	if err != nil {
		return authn.User{}, err
	}
	return user, nil
}

// GetUserByIdentity returns the user linked to identityID.
func (s *Store) GetUserByIdentity(_ context.Context, identityID string) (authn.User, error) {
	var user authn.User
	err := s.db.View(func(tx *bolt.Tx) error {
		users := tx.Bucket([]byte(usersBucket))
		links := tx.Bucket([]byte(userIdentitiesBucket))
		if users == nil || links == nil {
			return authn.ErrNotFound
		}
		id := links.Get([]byte(identityID))
		if id == nil {
			return authn.ErrNotFound
		}
		return unmarshalUser(users.Get(id), &user)
	})
	if err != nil {
		return authn.User{}, err
	}
	return user, nil
}

// PutUser inserts or updates a user and its unique indexes.
func (s *Store) PutUser(_ context.Context, user authn.User) error {
	return s.db.Update(func(tx *bolt.Tx) error { return putUserTx(tx, user) })
}

// PutUserWithAudit writes the user and its audit event in one transaction.
func (s *Store) PutUserWithAudit(_ context.Context, user authn.User, event audit.Event, retention audit.Retention) error {
	if err := validateAuditEvent(event); err != nil {
		return err
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		if err := putUserTx(tx, user); err != nil {
			return err
		}
		return appendAuditTx(tx, []audit.Event{event}, retention)
	})
}

func putUserTx(tx *bolt.Tx, user authn.User) error {
	if user.ID == "" || user.IdentityID == "" || user.PasswordHash == "" {
		return fmt.Errorf("user id, identity id and password hash are required")
	}
	user.Username = authn.NormalizeUsername(user.Username)
	if err := authn.ValidateUsername(user.Username); err != nil {
		return err
	}
	if user.Source == "" {
		user.Source = authn.SourceLocal
	}
	raw, err := json.Marshal(user)
	if err != nil {
		return fmt.Errorf("encode user: %w", err)
	}
	users, err := tx.CreateBucketIfNotExists([]byte(usersBucket))
	if err != nil {
		return err
	}
	names, err := tx.CreateBucketIfNotExists([]byte(usernamesBucket))
	if err != nil {
		return err
	}
	links, err := tx.CreateBucketIfNotExists([]byte(userIdentitiesBucket))
	if err != nil {
		return err
	}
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
	return links.Put([]byte(user.IdentityID), []byte(user.ID))
}

// DeleteUser removes a user and all of its sessions. The linked identity is
// left intact.
func (s *Store) DeleteUser(_ context.Context, id string) error {
	return s.db.Update(func(tx *bolt.Tx) error { return deleteUserTx(tx, id) })
}

// DeleteUserWithAudit removes the user and appends its audit event in one
// transaction.
func (s *Store) DeleteUserWithAudit(_ context.Context, id string, event audit.Event, retention audit.Retention) error {
	if err := validateAuditEvent(event); err != nil {
		return err
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		if err := deleteUserTx(tx, id); err != nil {
			return err
		}
		return appendAuditTx(tx, []audit.Event{event}, retention)
	})
}

func deleteUserTx(tx *bolt.Tx, id string) error {
	users := tx.Bucket([]byte(usersBucket))
	if users == nil {
		return authn.ErrNotFound
	}
	raw := users.Get([]byte(id))
	if raw == nil {
		return authn.ErrNotFound
	}
	var user authn.User
	if err := json.Unmarshal(raw, &user); err != nil {
		return err
	}
	if err := users.Delete([]byte(id)); err != nil {
		return err
	}
	if names := tx.Bucket([]byte(usernamesBucket)); names != nil {
		if err := names.Delete([]byte(user.Username)); err != nil {
			return err
		}
	}
	if links := tx.Bucket([]byte(userIdentitiesBucket)); links != nil {
		if err := links.Delete([]byte(user.IdentityID)); err != nil {
			return err
		}
	}
	return deleteUserSessionsTx(tx, id)
}

// ListSessions returns all sessions of one user.
func (s *Store) ListSessions(_ context.Context, userID string) ([]authn.Session, error) {
	var out []authn.Session
	err := s.db.View(func(tx *bolt.Tx) error {
		sessions := tx.Bucket([]byte(sessionsBucket))
		index := tx.Bucket([]byte(userSessionsBucket))
		if sessions == nil || index == nil {
			return nil
		}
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
func (s *Store) GetSession(_ context.Context, tokenHash string) (authn.Session, error) {
	var session authn.Session
	err := s.db.View(func(tx *bolt.Tx) error {
		bucket := tx.Bucket([]byte(sessionsBucket))
		if bucket == nil {
			return authn.ErrNotFound
		}
		return unmarshalSession(bucket.Get([]byte(tokenHash)), &session)
	})
	if err != nil {
		return authn.Session{}, err
	}
	return session, nil
}

// PutSession inserts or replaces one session record.
func (s *Store) PutSession(_ context.Context, session authn.Session) error {
	return s.db.Update(func(tx *bolt.Tx) error { return putSessionTx(tx, session) })
}

func putSessionTx(tx *bolt.Tx, session authn.Session) error {
	if session.TokenHash == "" || session.UserID == "" || session.IdentityID == "" || session.ExpiresAt.IsZero() {
		return fmt.Errorf("session token hash, user, identity and expiry are required")
	}
	raw, err := json.Marshal(session)
	if err != nil {
		return fmt.Errorf("encode session: %w", err)
	}
	sessions, err := tx.CreateBucketIfNotExists([]byte(sessionsBucket))
	if err != nil {
		return err
	}
	index, err := tx.CreateBucketIfNotExists([]byte(userSessionsBucket))
	if err != nil {
		return err
	}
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
}

// DeleteSession removes one session token.
func (s *Store) DeleteSession(_ context.Context, tokenHash string) error {
	return s.db.Update(func(tx *bolt.Tx) error { return deleteSessionTx(tx, tokenHash) })
}

func deleteSessionTx(tx *bolt.Tx, tokenHash string) error {
	sessions := tx.Bucket([]byte(sessionsBucket))
	if sessions == nil {
		return authn.ErrNotFound
	}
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
	if index := tx.Bucket([]byte(userSessionsBucket)); index != nil {
		if err := index.Delete([]byte(session.UserID + "/" + tokenHash)); err != nil {
			return err
		}
	}
	return nil
}

// DeleteUserSessions removes every session of one user.
func (s *Store) DeleteUserSessions(_ context.Context, userID string) error {
	return s.db.Update(func(tx *bolt.Tx) error { return deleteUserSessionsTx(tx, userID) })
}

func deleteUserSessionsTx(tx *bolt.Tx, userID string) error {
	sessions := tx.Bucket([]byte(sessionsBucket))
	index := tx.Bucket([]byte(userSessionsBucket))
	if sessions == nil || index == nil {
		return nil
	}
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

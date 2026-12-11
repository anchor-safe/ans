// Package storetest provides the authn.Store contract suite.
package storetest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/anchor-safe/ans/internal/authn"
)

// Run exercises the user/session Store contract. open must return a fresh,
// empty store for each subtest.
func Run(t *testing.T, open func(t *testing.T) authn.Store) {
	t.Helper()
	ctx := context.Background()
	now := time.Unix(1000, 0).UTC()

	user := func(id, username, identityID string) authn.User {
		return authn.User{
			ID: id, Username: username, IdentityID: identityID,
			PasswordHash: "hash-" + id, Source: authn.SourceLocal,
			CreatedAt: now, UpdatedAt: now, PasswordChangedAt: now,
		}
	}

	t.Run("empty", func(t *testing.T) {
		store := open(t)
		list, err := store.ListUsers(ctx)
		if err != nil || len(list) != 0 {
			t.Fatalf("ListUsers = %+v, %v", list, err)
		}
	})

	t.Run("create and lookup", func(t *testing.T) {
		store := open(t)
		want := user("u1", "Alice.Admin", "id-1")
		if err := store.PutUser(ctx, want); err != nil {
			t.Fatalf("PutUser: %v", err)
		}
		got, err := store.GetUser(ctx, "u1")
		if err != nil || got.Username != "alice.admin" || got.IdentityID != "id-1" {
			t.Fatalf("GetUser = %+v, %v", got, err)
		}
		got, err = store.GetUserByUsername(ctx, " ALICE.ADMIN ")
		if err != nil || got.ID != "u1" {
			t.Fatalf("GetUserByUsername = %+v, %v", got, err)
		}
		got, err = store.GetUserByIdentity(ctx, "id-1")
		if err != nil || got.ID != "u1" {
			t.Fatalf("GetUserByIdentity = %+v, %v", got, err)
		}
	})

	t.Run("unique username and identity", func(t *testing.T) {
		store := open(t)
		if err := store.PutUser(ctx, user("u1", "alice", "id-1")); err != nil {
			t.Fatalf("first: %v", err)
		}
		if err := store.PutUser(ctx, user("u2", "ALICE", "id-2")); !errors.Is(err, authn.ErrUsernameTaken) {
			t.Fatalf("duplicate username = %v", err)
		}
		if err := store.PutUser(ctx, user("u2", "bob", "id-1")); !errors.Is(err, authn.ErrIdentityLinked) {
			t.Fatalf("duplicate identity = %v", err)
		}
	})

	t.Run("update indexes", func(t *testing.T) {
		store := open(t)
		first := user("u1", "alice", "id-1")
		if err := store.PutUser(ctx, first); err != nil {
			t.Fatalf("create: %v", err)
		}
		first.Username = "alice2"
		first.IdentityID = "id-2"
		if err := store.PutUser(ctx, first); err != nil {
			t.Fatalf("update: %v", err)
		}
		if _, err := store.GetUserByUsername(ctx, "alice"); !errors.Is(err, authn.ErrNotFound) {
			t.Fatalf("old username = %v", err)
		}
		if got, err := store.GetUserByUsername(ctx, "alice2"); err != nil || got.ID != "u1" {
			t.Fatalf("new username = %+v, %v", got, err)
		}
		if got, err := store.GetUserByIdentity(ctx, "id-2"); err != nil || got.ID != "u1" {
			t.Fatalf("new identity = %+v, %v", got, err)
		}
		if _, err := store.GetUserByIdentity(ctx, "id-1"); !errors.Is(err, authn.ErrNotFound) {
			t.Fatalf("old identity = %v", err)
		}
	})

	t.Run("sessions", func(t *testing.T) {
		store := open(t)
		if err := store.PutUser(ctx, user("u1", "alice", "id-1")); err != nil {
			t.Fatalf("user: %v", err)
		}
		first := authn.Session{TokenHash: "h1", UserID: "u1", IdentityID: "id-1", ExpiresAt: now.Add(time.Hour)}
		second := authn.Session{TokenHash: "h2", UserID: "u1", IdentityID: "id-1", ExpiresAt: now.Add(2 * time.Hour)}
		for _, session := range []authn.Session{first, second} {
			if err := store.PutSession(ctx, session); err != nil {
				t.Fatalf("PutSession: %v", err)
			}
		}
		got, err := store.GetSession(ctx, "h1")
		if err != nil || got.UserID != "u1" {
			t.Fatalf("GetSession = %+v, %v", got, err)
		}
		list, err := store.ListSessions(ctx, "u1")
		if err != nil || len(list) != 2 {
			t.Fatalf("ListSessions = %+v, %v", list, err)
		}
		if err := store.DeleteSession(ctx, "h1"); err != nil {
			t.Fatalf("DeleteSession: %v", err)
		}
		if _, err := store.GetSession(ctx, "h1"); !errors.Is(err, authn.ErrNotFound) {
			t.Fatalf("deleted session = %v", err)
		}
		if err := store.DeleteUserSessions(ctx, "u1"); err != nil {
			t.Fatalf("DeleteUserSessions: %v", err)
		}
		if list, _ := store.ListSessions(ctx, "u1"); len(list) != 0 {
			t.Fatalf("sessions after cleanup = %+v", list)
		}
	})

	t.Run("delete user removes sessions", func(t *testing.T) {
		store := open(t)
		if err := store.PutUser(ctx, user("u1", "alice", "id-1")); err != nil {
			t.Fatalf("user: %v", err)
		}
		if err := store.PutSession(ctx, authn.Session{TokenHash: "h1", UserID: "u1", IdentityID: "id-1", ExpiresAt: now.Add(time.Hour)}); err != nil {
			t.Fatalf("session: %v", err)
		}
		if err := store.DeleteUser(ctx, "u1"); err != nil {
			t.Fatalf("DeleteUser: %v", err)
		}
		if _, err := store.GetUser(ctx, "u1"); !errors.Is(err, authn.ErrNotFound) {
			t.Fatalf("deleted user = %v", err)
		}
		if _, err := store.GetSession(ctx, "h1"); !errors.Is(err, authn.ErrNotFound) {
			t.Fatalf("session after delete = %v", err)
		}
	})
}

package api

import (
	"sync"
	"testing"
	"time"
)

func TestKeyedLocksSerializeSameProject(t *testing.T) {
	locks := newKeyedLocks()
	unlock := locks.lock("payments")
	acquired := make(chan struct{})
	go func() {
		second := locks.lock("payments")
		close(acquired)
		second()
	}()
	select {
	case <-acquired:
		t.Fatal("second lock for the same project was not blocked")
	case <-time.After(20 * time.Millisecond):
	}
	unlock()
	select {
	case <-acquired:
	case <-time.After(time.Second):
		t.Fatal("second lock did not proceed after unlock")
	}
}

func TestKeyedLocksDoNotBlockDifferentProjects(t *testing.T) {
	locks := newKeyedLocks()
	unlockPayments := locks.lock("payments")
	defer unlockPayments()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		unlockBilling := locks.lock("billing")
		unlockBilling()
	}()
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("a different project was blocked")
	}
}

package usersys

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestDirectoryCacheConcurrentReadAndSchemeRefresh(t *testing.T) {
	ctx := context.Background()
	var cache DirectoryCache
	var calls atomic.Int32
	fetch := func() ([]byte, error) {
		calls.Add(1)
		return []byte(`{"entries":[]}`), nil
	}
	var callers sync.WaitGroup
	for range 12 {
		callers.Go(func() {
			if _, err := cache.Read(ctx, 1, time.Minute, "ldap", "user-get", "alice", fetch); err != nil {
				t.Error(err)
			}
		})
	}
	callers.Wait()
	if n := calls.Load(); n != 1 {
		t.Fatalf("concurrent reads made %d LDAP calls", n)
	}
	for _, generation := range []uint64{2, 2} {
		if _, err := cache.Read(ctx, generation, time.Minute, "ldap", "user-get", "alice", fetch); err != nil {
			t.Fatal(err)
		}
	}
	if n := calls.Load(); n != 2 {
		t.Fatalf("new Scheme generation did not refresh the value once, calls=%d", n)
	}
	_, _ = cache.Read(ctx, 2, time.Minute, "ldap", "group-get", "staff", func() ([]byte, error) {
		return nil, errors.New("LDAP unavailable")
	})
	if _, err := cache.Read(ctx, 2, time.Minute, "ldap", "group-get", "staff", fetch); err != nil {
		t.Fatal("LDAP failures should not be cached")
	}
}

package usersys

import (
	"bytes"
	"context"
	"encoding/json"
	"sync"
	"time"
)

const maxDirectoryEntries = 256
const maxDirectoryEntryBytes = 1 << 20

type directoryResult struct {
	done    chan struct{}
	data    []byte
	err     error
	expires time.Time
}

// DirectoryCache shares successful read-only directory responses within a Scheme generation.
type DirectoryCache struct {
	mu         sync.Mutex
	generation uint64
	entries    map[[3]string]*directoryResult
}

func (c *DirectoryCache) Read(ctx context.Context, generation uint64, ttl time.Duration,
	connector, op, name string, lookup func() ([]byte, error)) ([]byte, error) {
	if ttl <= 0 {
		return lookup()
	}
	key := [3]string{connector, op, name}
	c.mu.Lock()
	if generation < c.generation {
		c.mu.Unlock()
		return lookup()
	}
	if c.entries == nil || generation > c.generation {
		c.generation = generation
		c.entries = make(map[[3]string]*directoryResult)
	}
	now := time.Now()
	for key, value := range c.entries {
		if !value.expires.IsZero() && !now.Before(value.expires) {
			delete(c.entries, key)
		}
	}
	if value := c.entries[key]; value != nil {
		c.mu.Unlock()
		select {
		case <-value.done:
			return bytes.Clone(value.data), value.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if len(c.entries) >= maxDirectoryEntries {
		c.mu.Unlock()
		return lookup()
	}
	value := &directoryResult{done: make(chan struct{})}
	c.entries[key] = value
	c.mu.Unlock()

	data, err := lookup()
	c.mu.Lock()
	value.data, value.err = bytes.Clone(data), err
	value.expires = time.Now().Add(ttl)
	if c.entries[key] == value && (err != nil || len(data) > maxDirectoryEntryBytes || !json.Valid(data)) {
		delete(c.entries, key)
	}
	close(value.done)
	c.mu.Unlock()
	return data, err
}

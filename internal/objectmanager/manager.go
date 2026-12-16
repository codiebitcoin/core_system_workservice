// Package objectmanager assembles process-local, immutable runtime objects from
// committed declarations. The document repository remains the source of truth.
package objectmanager

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/repository"
	"github.com/friddle-self-recursive-agent/core_system_workservice/internal/scheme"
	"gopkg.in/yaml.v3"
)

type Key struct{ Kind, Scope, Name string }

// Build prepares a value without running any business operation. Published values
// must be immutable and safe for concurrent use.
type Build func(*repository.Object, func(Key) *repository.Object) (any, error)

type entry struct {
	revision int64
	digest   [sha256.Size]byte
	value    any
	err      error
	inputs   map[Key][sha256.Size]byte
}

type kindSnapshot struct {
	change   uint64
	contract [sha256.Size]byte
	objects  map[Key]*repository.Object
	entries  map[Key]entry
}

type snapshot struct {
	scheme   uint64
	kinds    map[string]kindSnapshot
	revision string
}

type revisionSource interface {
	CommittedRevision(context.Context) (string, error)
	ListRevision(ctx context.Context, revision, kind, scope string) ([]*repository.Object, error)
}

type Status struct {
	State            string `json:"state"`
	ResourceVersion  int64  `json:"resourceVersion,omitempty"`
	SchemeGeneration uint64 `json:"schemeGeneration"`
}

type Manager struct {
	scheme  *scheme.Scheme
	repo    repository.Repository
	factory map[string]Build
	kinds   []string
	changes map[string]*atomic.Uint64

	refresh sync.Mutex
	current atomic.Pointer[snapshot]
}

func New(sch *scheme.Scheme, factories map[string]Build) *Manager {
	m := &Manager{
		scheme: sch, factory: make(map[string]Build, len(factories)),
		changes: make(map[string]*atomic.Uint64, len(factories)),
	}
	for kind, build := range factories {
		m.kinds = append(m.kinds, kind)
		m.factory[kind] = build
		m.changes[kind] = &atomic.Uint64{}
	}
	sort.Strings(m.kinds)
	m.current.Store(&snapshot{kinds: map[string]kindSnapshot{}})
	return m
}

// Invalidate runs at the commit boundary. A request after a local commit must
// observe the changed declaration, even before a background pass runs.
func (m *Manager) Invalidate(kind string) {
	if change := m.changes[kind]; change != nil {
		change.Add(1)
	}
}

func (m *Manager) Start(ctx context.Context, repo repository.Repository, interval time.Duration, report func(error)) func() {
	m.repo = repo
	if err := m.reconcile(ctx, true); err != nil && report != nil {
		report(err)
	}
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(interval)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if err := m.reconcile(ctx, true); err != nil && ctx.Err() == nil && report != nil {
					report(err)
				}
			}
		}
	}()
	return func() { cancel(); <-done }
}

func (m *Manager) reconcile(ctx context.Context, full bool) error {
	m.refresh.Lock()
	defer m.refresh.Unlock()
	for {
		old := m.current.Load()
		generation := m.scheme.Generation()
		next := &snapshot{scheme: generation, kinds: make(map[string]kindSnapshot, len(m.kinds))}
		list := m.repo.List
		reloadAll := full
		if source, ok := m.repo.(revisionSource); ok {
			revision, err := source.CommittedRevision(ctx)
			if err != nil {
				m.current.Store(next)
				return err
			}
			next.revision = revision
			reloadAll = old.revision != revision
			list = func(ctx context.Context, kind, scope string) ([]*repository.Object, error) {
				return source.ListRevision(ctx, revision, kind, scope)
			}
		}
		var problems []error
		for _, kind := range m.kinds {
			if err := ctx.Err(); err != nil {
				return err
			}
			previous, initialized := old.kinds[kind]
			change := m.changes[kind].Load()
			if !reloadAll && initialized && old.scheme == generation && previous.change == change {
				next.kinds[kind] = previous
				continue
			}
			current, err := m.loadKind(ctx, kind, change, list)
			if err != nil {
				// No entry from an unverified snapshot may be handed out.
				problems = append(problems, fmt.Errorf("%s: %w", kind, err))
				continue
			}
			next.kinds[kind] = current
		}
		if m.scheme.Generation() == generation {
			m.build(next, old)
			m.current.Store(next)
			return errors.Join(problems...)
		}
	}
}

func (m *Manager) loadKind(ctx context.Context, kind string, change uint64,
	list func(context.Context, string, string) ([]*repository.Object, error)) (kindSnapshot, error) {
	decl, _ := m.scheme.Lookup(kind)
	if !m.scheme.ReadAdmitted(kind) {
		return kindSnapshot{change: change}, nil
	}
	contract, err := yaml.Marshal(decl)
	if err != nil {
		return kindSnapshot{}, err
	}
	state := kindSnapshot{change: change, contract: sha256.Sum256(contract), objects: map[Key]*repository.Object{}}
	objects, err := list(ctx, kind, "")
	if errors.Is(err, repository.ErrNotRegistered) {
		return state, nil
	}
	if err != nil {
		return state, err
	}
	for _, obj := range objects {
		if obj == nil {
			continue
		}
		state.objects[Key{Kind: kind, Scope: obj.Scope, Name: obj.Name}] = obj
	}
	return state, nil
}

func (s *snapshot) object(key Key) *repository.Object {
	return s.kinds[key.Kind].objects[key]
}

func (s *snapshot) input(key Key) [sha256.Size]byte {
	if o := s.object(key); o != nil {
		return sha256.Sum256(o.Content)
	}
	return [sha256.Size]byte{}
}

func (m *Manager) build(next, old *snapshot) {
	for kind, state := range next.kinds {
		build := m.factory[kind]
		if build == nil {
			continue
		}
		previous := old.kinds[kind]
		state.entries = make(map[Key]entry, len(state.objects))
		for key, obj := range state.objects {
			digest := sha256.Sum256(obj.Content)
			cached, ok := previous.entries[key]
			inputs := make(map[Key][sha256.Size]byte, len(cached.inputs))
			for ref := range cached.inputs {
				inputs[ref] = next.input(ref)
			}
			if !ok || state.contract != previous.contract || cached.digest != digest || !maps.Equal(inputs, cached.inputs) {
				inputs = make(map[Key][sha256.Size]byte)
				value, err := build(obj, func(ref Key) *repository.Object {
					inputs[ref] = next.input(ref)
					return next.object(ref)
				})
				cached = entry{digest: digest, value: value, err: err, inputs: inputs}
			}
			cached.revision = obj.ResourceVersion
			state.entries[key] = cached
		}
		next.kinds[kind] = state
	}
}

func (m *Manager) currentEnough(s *snapshot) bool {
	if s.scheme != m.scheme.Generation() {
		return false
	}
	for kind, change := range m.changes {
		state, ok := s.kinds[kind]
		if ok && state.change != change.Load() {
			return false
		}
	}
	return true
}

func (m *Manager) kind(ctx context.Context, kind string) (kindSnapshot, uint64, error) {
	_, managed := m.changes[kind]
	if !managed {
		return kindSnapshot{}, 0, fmt.Errorf("%w: %s", repository.ErrNotRegistered, kind)
	}
	for {
		s := m.current.Load()
		entry, ok := s.kinds[kind]
		if ok && m.currentEnough(s) {
			return entry, s.scheme, nil
		}
		if err := m.reconcile(ctx, false); err != nil {
			s = m.current.Load()
			entry, ok = s.kinds[kind]
			if !ok || !m.currentEnough(s) {
				return kindSnapshot{}, s.scheme, err
			}
		}
	}
}

// Get resolves an exact declaration key. An empty scope is reserved for legacy
// callers that used names across scopes and must reject ambiguous matches.
func (m *Manager) Get(ctx context.Context, key Key) (any, error) {
	state, _, err := m.kind(ctx, key.Kind)
	if err != nil {
		return nil, err
	}
	e, found := state.entries[key]
	if key.Scope == "" {
		for k, candidate := range state.entries {
			if k.Name != key.Name {
				continue
			}
			if found {
				return nil, fmt.Errorf("%s %s 在多个作用域中同名", key.Kind, key.Name)
			}
			e, found = candidate, true
		}
	}
	if !found {
		return nil, repository.ErrNotFound
	}
	return e.value, e.err
}

// Status returns a redacted projection suitable for the object editor.
func (m *Manager) Status(ctx context.Context, key Key) (Status, bool) {
	if m.factory[key.Kind] == nil {
		return Status{}, false
	}
	state, generation, err := m.kind(ctx, key.Kind)
	if err != nil {
		return Status{State: "unavailable", SchemeGeneration: generation}, true
	}
	e, ok := state.entries[key]
	status := Status{State: "pending", ResourceVersion: e.revision, SchemeGeneration: generation}
	if ok {
		status.State = "active"
		if e.err != nil {
			status.State = "invalid"
		}
	}
	return status, true
}

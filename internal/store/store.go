package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"stormbridge/internal/domain"
)

type Clock interface {
	Now() time.Time
}

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now().UTC() }

type Store struct {
	mu       sync.RWMutex
	path     string
	clock    Clock
	state    domain.Snapshot
	closed   bool
	fileMode os.FileMode
}

type Option func(*Store)

func WithClock(clock Clock) Option {
	return func(store *Store) {
		if clock != nil {
			store.clock = clock
		}
	}
}

func WithFileMode(mode os.FileMode) Option {
	return func(store *Store) {
		if mode != 0 {
			store.fileMode = mode
		}
	}
}

func Open(path string, options ...Option) (*Store, error) {
	if path == "" {
		return nil, fmt.Errorf("%w: store path is empty", domain.ErrInvalid)
	}
	store := &Store{
		path:     filepath.Clean(path),
		clock:    systemClock{},
		fileMode: 0o600,
	}
	for _, option := range options {
		option(store)
	}
	if err := store.load(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *Store) Path() string { return s.path }

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	return nil
}

func (s *Store) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		s.state = domain.NewSnapshot(s.clock.Now())
		return s.persistLocked(s.state)
	}
	if err != nil {
		return fmt.Errorf("read store %s: %w", s.path, err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var state domain.Snapshot
	if err := decoder.Decode(&state); err != nil {
		return fmt.Errorf("decode store %s: %w", s.path, err)
	}
	if err := ensureEOF(decoder); err != nil {
		return fmt.Errorf("decode store %s: %w", s.path, err)
	}
	state.Normalize(s.clock.Now())
	if err := state.Validate(); err != nil {
		return fmt.Errorf("validate store %s: %w", s.path, err)
	}
	s.state = state
	return nil
}

func ensureEOF(decoder *json.Decoder) error {
	var extra any
	if err := decoder.Decode(&extra); errors.Is(err, io.EOF) {
		return nil
	} else if err != nil {
		return err
	}
	return fmt.Errorf("multiple JSON values are not allowed")
}

func cloneSnapshot(source domain.Snapshot) (domain.Snapshot, error) {
	data, err := json.Marshal(source)
	if err != nil {
		return domain.Snapshot{}, fmt.Errorf("encode snapshot clone: %w", err)
	}
	var target domain.Snapshot
	if err := json.Unmarshal(data, &target); err != nil {
		return domain.Snapshot{}, fmt.Errorf("decode snapshot clone: %w", err)
	}
	return target, nil
}

func (s *Store) View(fn func(domain.Snapshot) error) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return domain.ErrClosed
	}
	copy, err := cloneSnapshot(s.state)
	if err != nil {
		return err
	}
	return fn(copy)
}

func (s *Store) Snapshot() (domain.Snapshot, error) {
	var result domain.Snapshot
	err := s.View(func(snapshot domain.Snapshot) error {
		result = snapshot
		return nil
	})
	return result, err
}

func (s *Store) Update(actor, action string, fn func(*domain.Snapshot) error) error {
	if fn == nil {
		return fmt.Errorf("%w: update callback is nil", domain.ErrInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return domain.ErrClosed
	}
	next, err := cloneSnapshot(s.state)
	if err != nil {
		return err
	}
	if err := fn(&next); err != nil {
		return err
	}
	now := s.clock.Now().UTC()
	next.Revision = s.state.Revision + 1
	next.Normalize(now)
	if action != "" {
		next.Audit = append(next.Audit, domain.AuditEvent{
			ID:         fmt.Sprintf("AUD-%08d", next.Revision),
			Actor:      actor,
			Action:     action,
			EntityType: "snapshot",
			EntityID:   fmt.Sprintf("REV-%d", next.Revision),
			At:         now,
		})
	}
	if len(next.Audit) > 5000 {
		next.Audit = append([]domain.AuditEvent(nil), next.Audit[len(next.Audit)-5000:]...)
	}
	if err := next.Validate(); err != nil {
		return err
	}
	if err := s.persistLocked(next); err != nil {
		return err
	}
	s.state = next
	return nil
}

func (s *Store) persistLocked(snapshot domain.Snapshot) error {
	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return fmt.Errorf("encode store snapshot: %w", err)
	}
	data = append(data, '\n')
	directory := filepath.Dir(s.path)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return fmt.Errorf("create store directory %s: %w", directory, err)
	}
	temporary, err := os.CreateTemp(directory, ".stormbridge-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary snapshot: %w", err)
	}
	temporaryPath := temporary.Name()
	cleanup := func() {
		_ = temporary.Close()
		_ = os.Remove(temporaryPath)
	}
	if err := temporary.Chmod(s.fileMode); err != nil {
		cleanup()
		return fmt.Errorf("chmod temporary snapshot: %w", err)
	}
	if _, err := temporary.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("write temporary snapshot: %w", err)
	}
	if err := temporary.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync temporary snapshot: %w", err)
	}
	if err := temporary.Close(); err != nil {
		_ = os.Remove(temporaryPath)
		return fmt.Errorf("close temporary snapshot: %w", err)
	}
	if err := os.Rename(temporaryPath, s.path); err != nil {
		_ = os.Remove(temporaryPath)
		return fmt.Errorf("replace store snapshot: %w", err)
	}
	directoryHandle, err := os.Open(directory)
	if err != nil {
		return fmt.Errorf("open store directory for sync: %w", err)
	}
	defer directoryHandle.Close()
	if err := directoryHandle.Sync(); err != nil {
		return fmt.Errorf("sync store directory: %w", err)
	}
	return nil
}

func (s *Store) AppendAudit(actor, action, entityType, entityID string, details map[string]any) error {
	return s.Update(actor, "append_audit", func(snapshot *domain.Snapshot) error {
		now := s.clock.Now().UTC()
		snapshot.Audit = append(snapshot.Audit, domain.AuditEvent{
			ID:         fmt.Sprintf("EVT-%d-%04d", now.Unix(), len(snapshot.Audit)+1),
			Actor:      actor,
			Action:     action,
			EntityType: entityType,
			EntityID:   entityID,
			At:         now,
			Details:    details,
		})
		return nil
	})
}

func (s *Store) CreateIncident(actor string, incident domain.Incident) error {
	incident.ID = domain.NormalizeIncidentID(incident.ID)
	if err := incident.Validate(); err != nil {
		return err
	}
	return s.Update(actor, "create_incident", func(snapshot *domain.Snapshot) error {
		if _, exists := snapshot.Incidents[incident.ID]; exists {
			return fmt.Errorf("create incident %s: %w", incident.ID, domain.ErrDuplicate)
		}
		now := s.clock.Now().UTC()
		incident.ReportedAt = now
		incident.UpdatedAt = now
		incident.Version = 1
		snapshot.Incidents[incident.ID] = incident
		return nil
	})
}

func (s *Store) PutShelter(actor string, shelter domain.Shelter) error {
	shelter.ID = domain.NormalizeShelterID(shelter.ID)
	if err := shelter.Validate(); err != nil {
		return err
	}
	return s.Update(actor, "put_shelter", func(snapshot *domain.Snapshot) error {
		now := s.clock.Now().UTC()
		if existing, exists := snapshot.Shelters[shelter.ID]; exists {
			shelter.Version = existing.Version + 1
		} else {
			shelter.Version = 1
		}
		shelter.UpdatedAt = now
		snapshot.Shelters[shelter.ID] = shelter
		return nil
	})
}

func (s *Store) PutInventory(actor string, item domain.InventoryItem) error {
	item.SKU = domain.NormalizeSKU(item.SKU)
	if err := item.Validate(); err != nil {
		return err
	}
	return s.Update(actor, "put_inventory", func(snapshot *domain.Snapshot) error {
		now := s.clock.Now().UTC()
		if existing, exists := snapshot.Inventory[item.SKU]; exists {
			if item.Reserved < existing.Reserved {
				return fmt.Errorf("%w: cannot reduce reserved stock through inventory update", domain.ErrConflict)
			}
			item.Version = existing.Version + 1
		} else {
			item.Version = 1
		}
		item.UpdatedAt = now
		snapshot.Inventory[item.SKU] = item
		return nil
	})
}

func (s *Store) PutConvoy(actor string, convoy domain.Convoy) error {
	convoy.ID = domain.NormalizeConvoyID(convoy.ID)
	if err := convoy.Validate(); err != nil {
		return err
	}
	return s.Update(actor, "put_convoy", func(snapshot *domain.Snapshot) error {
		now := s.clock.Now().UTC()
		if existing, exists := snapshot.Convoys[convoy.ID]; exists {
			convoy.Version = existing.Version + 1
		} else {
			convoy.Version = 1
		}
		convoy.UpdatedAt = now
		snapshot.Convoys[convoy.ID] = convoy
		return nil
	})
}

func (s *Store) PutRoute(actor string, route domain.RouteCandidate) error {
	route.ID = domain.NormalizeSKU(route.ID)
	if err := route.Validate(); err != nil {
		return err
	}
	return s.Update(actor, "put_route", func(snapshot *domain.Snapshot) error {
		snapshot.Routes[route.ID] = route
		return nil
	})
}

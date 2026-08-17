package service

import (
	"fmt"
	"time"

	"stormbridge/internal/domain"
	"stormbridge/internal/store"
)

type ShelterService struct {
	store *store.Store
	now   func() time.Time
}

func NewShelterService(store *store.Store) *ShelterService {
	return &ShelterService{store: store, now: func() time.Time { return time.Now().UTC() }}
}

func (s *ShelterService) Register(actor string, shelter domain.Shelter) (domain.Shelter, error) {
	if shelter.Status == "" {
		shelter.Status = domain.ShelterStandby
	}
	if err := s.store.PutShelter(actor, shelter); err != nil {
		return domain.Shelter{}, err
	}
	return s.store.Shelter(shelter.ID)
}

func (s *ShelterService) Open(actor, id string) (domain.Shelter, error) {
	id = domain.NormalizeShelterID(id)
	err := s.store.Update(actor, "open_shelter", func(snapshot *domain.Snapshot) error {
		shelter, exists := snapshot.Shelters[id]
		if !exists {
			return fmt.Errorf("shelter %s: %w", id, domain.ErrNotFound)
		}
		if shelter.Status == domain.ShelterClosed && shelter.Occupied > 0 {
			return fmt.Errorf("%w: occupied shelter cannot reopen without reconciliation", domain.ErrConflict)
		}
		shelter.Status = domain.ShelterOpen
		shelter.Version++
		shelter.UpdatedAt = s.now()
		snapshot.Shelters[id] = shelter
		return nil
	})
	if err != nil {
		return domain.Shelter{}, err
	}
	return s.store.Shelter(id)
}

func (s *ShelterService) Admit(actor, id string, people, medicalBeds int) (domain.Shelter, error) {
	id = domain.NormalizeShelterID(id)
	if people <= 0 || medicalBeds < 0 || medicalBeds > people {
		return domain.Shelter{}, fmt.Errorf("%w: invalid admission counts", domain.ErrInvalid)
	}
	err := s.store.Update(actor, "admit_shelter", func(snapshot *domain.Snapshot) error {
		shelter, exists := snapshot.Shelters[id]
		if !exists {
			return fmt.Errorf("shelter %s: %w", id, domain.ErrNotFound)
		}
		if shelter.Status != domain.ShelterOpen {
			return fmt.Errorf("%w: shelter %s is not open", domain.ErrConflict, id)
		}
		if shelter.Occupied+people > shelter.Capacity || shelter.OccupiedBeds+medicalBeds > shelter.MedicalBeds {
			return fmt.Errorf("%w: shelter %s has insufficient capacity", domain.ErrCapacityExceeded, id)
		}
		shelter.Occupied += people
		shelter.OccupiedBeds += medicalBeds
		if shelter.Occupied == shelter.Capacity {
			shelter.Status = domain.ShelterFull
		}
		shelter.Version++
		shelter.UpdatedAt = s.now()
		snapshot.Shelters[id] = shelter
		return nil
	})
	if err != nil {
		return domain.Shelter{}, err
	}
	return s.store.Shelter(id)
}

func (s *ShelterService) Discharge(actor, id string, people, medicalBeds int) (domain.Shelter, error) {
	id = domain.NormalizeShelterID(id)
	if people <= 0 || medicalBeds < 0 || medicalBeds > people {
		return domain.Shelter{}, fmt.Errorf("%w: invalid discharge counts", domain.ErrInvalid)
	}
	err := s.store.Update(actor, "discharge_shelter", func(snapshot *domain.Snapshot) error {
		shelter, exists := snapshot.Shelters[id]
		if !exists {
			return fmt.Errorf("shelter %s: %w", id, domain.ErrNotFound)
		}
		if shelter.Occupied < people || shelter.OccupiedBeds < medicalBeds {
			return fmt.Errorf("%w: shelter occupancy would become negative", domain.ErrConflict)
		}
		shelter.Occupied -= people
		shelter.OccupiedBeds -= medicalBeds
		if shelter.Status == domain.ShelterFull {
			shelter.Status = domain.ShelterOpen
		}
		shelter.Version++
		shelter.UpdatedAt = s.now()
		snapshot.Shelters[id] = shelter
		return nil
	})
	if err != nil {
		return domain.Shelter{}, err
	}
	return s.store.Shelter(id)
}

package domain

import "errors"

var (
	ErrNotFound          = errors.New("not found")
	ErrDuplicate         = errors.New("duplicate record")
	ErrInvalid           = errors.New("invalid data")
	ErrConflict          = errors.New("state conflict")
	ErrCapacityExceeded  = errors.New("capacity exceeded")
	ErrInsufficientStock = errors.New("insufficient stock")
	ErrShelterRequired   = errors.New("incident requires a shelter")
	ErrRouteUnavailable  = errors.New("route unavailable")
	ErrClosed            = errors.New("resource is closed")
)

package domain

import "errors"

type DeliveryState string
type ExecutionStatus string

const (
	Pending    DeliveryState = "PENDING"
	Assigned   DeliveryState = "ASSIGNED"
	InProgress DeliveryState = "IN_PROGRESS"
	Completed  DeliveryState = "COMPLETED"

	Accepted  ExecutionStatus = "ACCEPTED"
	Executing ExecutionStatus = "EXECUTING"
	Succeeded ExecutionStatus = "COMPLETED"
	Rejected  ExecutionStatus = "REJECTED"
	Failed    ExecutionStatus = "FAILED"
)

var (
	ErrInvalid  = errors.New("invalid input")
	ErrNotFound = errors.New("resource not found")
	ErrConflict = errors.New("operation conflicts with current state")
)

func (s DeliveryState) CanAssign() error {
	if s != Pending {
		return ErrConflict
	}
	return nil
}

// ApplyResult handles replays and lets a terminal result arrive before acceptance.
func (s DeliveryState) ApplyResult(previous, incoming ExecutionStatus) (next DeliveryState, active, changed bool) {
	if s != Assigned && s != InProgress || previous == incoming {
		return s, false, false
	}
	switch incoming {
	case Accepted:
		if previous == "" {
			return InProgress, true, true
		}
	case Executing:
		return InProgress, true, true
	case Succeeded:
		return Completed, false, true
	case Failed:
		return Pending, false, true
	case Rejected:
		if previous == "" {
			return Pending, false, true
		}
	}
	return s, false, false
}

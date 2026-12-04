package application

import (
	"context"
	"fmt"
	"time"

	"eventstorm/apps/fleet-api/internal/domain"
	"eventstorm/contracts"

	"github.com/google/uuid"
)

type Delivery struct {
	ID          string               `json:"id"`
	Pickup      *contracts.Position  `json:"pickup,omitempty"`
	Destination contracts.Position   `json:"destination"`
	State       domain.DeliveryState `json:"state"`
	Assignment  *Assignment          `json:"assignment,omitempty"`
}

type Assignment struct {
	ID                string                 `json:"id"`
	VehicleID         string                 `json:"vehicle_id"`
	CommandID         string                 `json:"command_id"`
	PublicationStatus string                 `json:"publication_status"`
	ExecutionStatus   domain.ExecutionStatus `json:"execution_status,omitempty"`
	FailureReason     string                 `json:"failure_reason,omitempty"`
	CommandExpiresAt  time.Time              `json:"command_expires_at"`
}

type Store interface {
	RegisterVehicle(context.Context, string) error
	CreateDelivery(context.Context, Delivery) error
	GetDelivery(context.Context, string) (Delivery, error)
	Assign(context.Context, string, string, func(Delivery) contracts.Command) error
	ApplyResult(context.Context, contracts.Result) error
}

type Fleet struct {
	Store      Store
	CommandTTL time.Duration
}

func (f Fleet) RegisterVehicle(ctx context.Context, id string) error {
	if !contracts.ValidVehicleID(id) {
		return fmt.Errorf("%w: invalid vehicle ID", domain.ErrInvalid)
	}
	return f.Store.RegisterVehicle(ctx, id)
}

func (f Fleet) CreateDelivery(ctx context.Context, destination, pickup *contracts.Position) (Delivery, error) {
	if destination == nil || !destination.Valid() {
		return Delivery{}, fmt.Errorf("%w: valid destination coordinates required", domain.ErrInvalid)
	}
	if pickup != nil && !pickup.Valid() {
		return Delivery{}, fmt.Errorf("%w: valid pickup coordinates required", domain.ErrInvalid)
	}
	delivery := Delivery{ID: uuid.NewString(), Pickup: pickup, Destination: *destination, State: domain.Pending}
	return delivery, f.Store.CreateDelivery(ctx, delivery)
}

func (f Fleet) GetDelivery(ctx context.Context, id string) (Delivery, error) {
	if !contracts.ValidID(id) {
		return Delivery{}, fmt.Errorf("%w: invalid delivery ID", domain.ErrInvalid)
	}
	return f.Store.GetDelivery(ctx, id)
}

func (f Fleet) Assign(ctx context.Context, deliveryID, vehicleID string) (Assignment, error) {
	if !contracts.ValidID(deliveryID) || !contracts.ValidVehicleID(vehicleID) {
		return Assignment{}, fmt.Errorf("%w: invalid delivery or vehicle ID", domain.ErrInvalid)
	}
	assignment := Assignment{
		ID: uuid.NewString(), VehicleID: vehicleID, CommandID: uuid.NewString(), PublicationStatus: "PENDING",
	}
	err := f.Store.Assign(ctx, deliveryID, vehicleID, func(delivery Delivery) contracts.Command {
		now := time.Now().UTC()
		assignment.CommandExpiresAt = now.Add(f.CommandTTL)
		return contracts.Command{
			ID: assignment.CommandID, Version: contracts.Version, VehicleID: vehicleID,
			Type: contracts.AssignDelivery, IssuedAt: now, ExpiresAt: assignment.CommandExpiresAt,
			CorrelationID: assignment.ID,
			Payload: contracts.AssignmentPayload{
				AssignmentID: assignment.ID, DeliveryID: delivery.ID, Pickup: delivery.Pickup, Destination: &delivery.Destination,
			},
		}
	})
	return assignment, err
}

package engine

import (
	"testing"
	"time"

	"eventstorm/contracts"

	"github.com/google/uuid"
)

func TestMovementCompletionAndReplay(t *testing.T) {
	now := time.Now()
	destination := contracts.Position{Latitude: 0.001}
	vehicle := New("vehicle-01", contracts.Position{}, 36, 2)
	command := assignment(destination, now.Add(time.Minute))
	accepted := vehicle.Handle(command, now)
	if accepted.Status != contracts.Accepted {
		t.Fatalf("initial result: %+v", accepted)
	}

	telemetry, result := vehicle.Tick(now.Add(time.Second))
	if telemetry.Latitude <= 0 || telemetry.Latitude >= destination.Latitude ||
		telemetry.State != enRoute || telemetry.AssignmentID != command.Payload.AssignmentID || result != nil {
		t.Fatalf("unexpected progress: %+v, result %+v", telemetry, result)
	}
	if duplicate := vehicle.Handle(command, now.Add(2*time.Second)); duplicate != accepted {
		t.Fatalf("active duplicate produced a new result: %+v", duplicate)
	}

	telemetry, result = vehicle.Tick(now.Add(6 * time.Second))
	if telemetry.State != delivering || telemetry.Latitude != destination.Latitude || result != nil {
		t.Fatalf("unexpected arrival: %+v, result %+v", telemetry, result)
	}
	telemetry, result = vehicle.Tick(now.Add(7 * time.Second))
	if telemetry.State != idle || result == nil || result.Status != contracts.Completed {
		t.Fatalf("unexpected completion: %+v, result %+v", telemetry, result)
	}
	if duplicate := vehicle.Handle(command, now.Add(2*time.Minute)); duplicate != *result {
		t.Fatalf("completed duplicate produced a new result: %+v", duplicate)
	}
	telemetry, result = vehicle.Tick(now.Add(3 * time.Minute))
	if telemetry.State != idle || result != nil {
		t.Fatalf("duplicate started movement: %+v", telemetry)
	}
}

func TestRejectExpiredAndBusyCommands(t *testing.T) {
	now := time.Now()
	vehicle := New("vehicle-01", contracts.Position{}, 36, 1)
	destination := contracts.Position{Latitude: 1}
	expired := assignment(destination, now)
	first := vehicle.Handle(expired, now)
	if first.Status != contracts.Rejected || first.FailureReason != "command expired" {
		t.Fatalf("expired command: %+v", first)
	}
	future := now.Add(time.Minute)
	vehicle.Handle(assignment(destination, future), now)
	if result := vehicle.Handle(assignment(destination, future), now); result.Status != contracts.Rejected ||
		result.FailureReason != "vehicle already assigned" {
		t.Fatalf("second assignment: %+v", result)
	}
}

func assignment(destination contracts.Position, expires time.Time) contracts.Command {
	return contracts.Command{
		ID: uuid.NewString(), VehicleID: "vehicle-01", ExpiresAt: expires,
		Payload: contracts.AssignmentPayload{AssignmentID: uuid.NewString(), Destination: &destination},
	}
}

func TestDeliveryVisitsPickupBeforeDestination(t *testing.T) {
	now := time.Now()
	pickup := contracts.Position{Latitude: -0.001}
	destination := contracts.Position{Latitude: 0.001}
	vehicle := New("vehicle-01", contracts.Position{}, 90, 1)
	command := assignment(destination, now.Add(time.Minute))
	command.Payload.Pickup = &pickup
	if got := vehicle.Handle(command, now); got.Status != contracts.Accepted {
		t.Fatalf("expected acceptance, got %s", got.Status)
	}
	first, result := vehicle.Tick(now.Add(time.Second))
	if first.RouteTarget != contracts.RoutePickup || first.Latitude >= 0 || result != nil {
		t.Fatalf("expected travel towards pickup, got %+v, result %v", first, result)
	}
	atPickup, result := vehicle.Tick(now.Add(6 * time.Second))
	if atPickup.Latitude != pickup.Latitude || atPickup.RouteTarget != contracts.RouteDestination || result != nil {
		t.Fatalf("expected arrival at pickup and no completion, got %+v, result %v", atPickup, result)
	}
	atDestination, result := vehicle.Tick(now.Add(16 * time.Second))
	if atDestination.Latitude != destination.Latitude || atDestination.State != delivering || result != nil {
		t.Fatalf("expected arrival at destination, got %+v, result %v", atDestination, result)
	}
	_, result = vehicle.Tick(now.Add(17 * time.Second))
	if result == nil || result.Status != contracts.Completed {
		t.Fatalf("expected completion after destination, got %v", result)
	}
}

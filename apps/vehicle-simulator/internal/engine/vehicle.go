// Package engine advances one simulated vehicle and records its command results.
package engine

import (
	"math"
	"time"

	"eventstorm/contracts"

	"github.com/google/uuid"
)

const (
	idle       = "IDLE"
	assigned   = "ASSIGNED"
	enRoute    = "EN_ROUTE"
	delivering = "DELIVERING"
)

type Vehicle struct {
	id          string
	position    contracts.Position
	speed       float64
	timeScale   float64
	heading     float64
	sequence    uint64
	state       string
	active      *contracts.Command
	routeTarget string
	lastUpdate  time.Time
	history     map[string]contracts.Result
}

func New(id string, position contracts.Position, speedKPH, timeScale float64) *Vehicle {
	return &Vehicle{
		id: id, position: position, speed: speedKPH, timeScale: timeScale,
		state: idle, history: make(map[string]contracts.Result),
	}
}

func (v *Vehicle) Handle(command contracts.Command, now time.Time) contracts.Result {
	if result, exists := v.history[command.ID]; exists {
		return result
	}
	switch {
	case command.VehicleID != v.id:
		return v.record(command.ID, contracts.Rejected, "wrong vehicle", now)
	case !now.Before(command.ExpiresAt):
		return v.record(command.ID, contracts.Rejected, "command expired", now)
	case v.active != nil:
		return v.record(command.ID, contracts.Rejected, "vehicle already assigned", now)
	}

	v.active = &command
	v.routeTarget = contracts.RouteDestination
	if command.Payload.Pickup != nil {
		v.routeTarget = contracts.RoutePickup
	}
	v.state = assigned
	v.lastUpdate = now
	return v.record(command.ID, contracts.Accepted, "", now)
}

func (v *Vehicle) Tick(now time.Time) (contracts.Telemetry, *contracts.Result) {
	var result *contracts.Result
	speed := 0.0
	if v.active != nil && !now.Before(v.lastUpdate) {
		switch v.state {
		case delivering:
			completed := v.record(v.active.ID, contracts.Completed, "", now)
			result = &completed
			v.active = nil
			v.state = idle
		case assigned, enRoute:
			v.state = enRoute
			distanceKM := v.speed * now.Sub(v.lastUpdate).Hours() * v.timeScale
			target := v.active.Payload.Destination
			if v.routeTarget == contracts.RoutePickup {
				target = v.active.Payload.Pickup
			}
			switch {
			case !v.advance(*target, distanceKM):
				speed = v.speed
			case v.routeTarget == contracts.RoutePickup:
				// Report the exact pickup position before starting the second leg.
				v.routeTarget = contracts.RouteDestination
			default:
				v.state = delivering
			}
		}
		v.lastUpdate = now
	}

	v.sequence++
	telemetry := contracts.Telemetry{
		EventID: uuid.NewString(), Version: contracts.Version, VehicleID: v.id,
		Sequence: v.sequence, Timestamp: now.UTC(), Latitude: v.position.Latitude, Longitude: v.position.Longitude,
		SpeedKPH: speed, HeadingDegrees: v.heading, BatteryPercent: 100, State: v.state,
	}
	if v.active != nil {
		telemetry.AssignmentID = v.active.Payload.AssignmentID
		telemetry.RouteTarget = v.routeTarget
	}
	return telemetry, result
}

func (v *Vehicle) record(id, status, reason string, now time.Time) contracts.Result {
	result := contracts.Result{
		CommandID: id, Version: contracts.Version, VehicleID: v.id, Status: status,
		Timestamp: now.UTC(), FailureReason: reason,
	}
	v.history[id] = result
	return result
}

// Interpolate along a straight route using a local distance approximation.
func (v *Vehicle) advance(destination contracts.Position, distanceKM float64) bool {
	latitudeDelta := destination.Latitude - v.position.Latitude
	longitudeDelta := math.Remainder(destination.Longitude-v.position.Longitude, 360)
	midLatitude := (destination.Latitude + v.position.Latitude) / 2
	north := latitudeDelta * 111.195
	east := longitudeDelta * 111.195 * math.Cos(midLatitude*math.Pi/180)
	distance := math.Hypot(north, east)
	if distance > 0 {
		v.heading = math.Mod(math.Atan2(east, north)*180/math.Pi+360, 360)
	}
	if distanceKM >= distance {
		v.position = destination
		return true
	}

	fraction := distanceKM / distance
	v.position.Latitude += latitudeDelta * fraction
	v.position.Longitude = math.Remainder(v.position.Longitude+longitudeDelta*fraction, 360)
	return false
}

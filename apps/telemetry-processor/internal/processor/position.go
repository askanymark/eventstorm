package processor

import (
	"eventstorm/contracts"

	"github.com/google/uuid"
)

const lowBatteryPercent = 20

func advances(current, previous contracts.Telemetry) bool {
	return previous.EventID == "" || current.Timestamp.After(previous.Timestamp) ||
		(current.Timestamp.Equal(previous.Timestamp) && current.Sequence > previous.Sequence)
}

func batteryChange(current, previous contracts.Telemetry) *contracts.VehicleEvent {
	low := current.BatteryPercent < lowBatteryPercent
	wasLow := previous.EventID != "" && previous.BatteryPercent < lowBatteryPercent
	if low == wasLow {
		return nil
	}
	kind := contracts.BatteryLow
	if !low {
		kind = contracts.BatteryRecovered
	}
	return &contracts.VehicleEvent{
		EventID: uuid.NewSHA1(uuid.NameSpaceOID, []byte("eventstorm.vehicle-event.v1/"+kind+"/"+current.EventID)).String(),
		Version: contracts.Version, VehicleID: current.VehicleID, Type: kind,
		SourceEventID: current.EventID, Timestamp: current.Timestamp, BatteryPercent: current.BatteryPercent,
	}
}

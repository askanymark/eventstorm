import type { Assignment, Vehicle } from '../api/client';

export function connectivity(vehicle: Vehicle, now: number) {
  if (!vehicle.telemetry) return 'Awaiting telemetry';
  const age = now - Date.parse(vehicle.telemetry.timestamp);
  if (age >= 60_000) return 'Disconnected';
  if (age >= 15_000) return 'Stale';
  return 'Online';
}

export const operationalState = (state?: string) => ({
  IDLE: 'Idle', ASSIGNED: 'Assigned', EN_ROUTE: 'En route', DELIVERING: 'Delivering',
}[state ?? ''] ?? 'Unknown');

export const deliveryState = (state: string) => ({
  PENDING: 'Pending assignment', ASSIGNED: 'Assigned', IN_PROGRESS: 'In progress', COMPLETED: 'Completed',
}[state] ?? state);

export const eventLabels: Record<string, string> = {
  DeliveryCreated: 'Delivery created', DeliveryAssigned: 'Delivery assigned',
  CommandAccepted: 'Command accepted', CommandExecuting: 'Command executing',
  CommandRejected: 'Command rejected', DeliveryFailed: 'Delivery failed',
  DeliveryCompleted: 'Delivery completed', VehicleBatteryLow: 'Battery low', VehicleBatteryRecovered: 'Battery recovered',
};

export function executionLabel(assignment: Assignment, now: number) {
  if (assignment.execution_status) {
    const status = assignment.execution_status.toLowerCase();
    return status.charAt(0).toUpperCase() + status.slice(1);
  }
  if (Date.parse(assignment.command_expires_at) <= now) return 'Expired · execution unconfirmed';
  return 'Awaiting acknowledgement';
}

export function shortID(id: string) { return id.slice(0, 8).toUpperCase(); }

export function timeLabel(timestamp?: string) {
  return timestamp ? new Date(timestamp).toLocaleTimeString([], {hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false}) : '—';
}

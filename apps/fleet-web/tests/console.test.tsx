import { useState } from 'react';
import { QueryClient, QueryClientProvider, useQuery } from '@tanstack/react-query';
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { assignDelivery, snapshotKey, type Assignment, type Vehicle, useRealtime } from '../src/api/client';
import { CommandStatus, VehicleDetails } from '../src/app';
import { blankFields, DeliveryForm } from '../src/features/forms';

afterEach(() => vi.unstubAllGlobals());

describe('fleet indicators', () => {
  it('shows stale and disconnected telemetry instead of leaving the vehicle online', () => {
    const now = new Date('2026-03-01T12:00:30Z').getTime();
    const vehicle: Vehicle = { id: 'vehicle-01', available: false, telemetry: {
      event_id: 'event-1', schema_version: 1, vehicle_id: 'vehicle-01', sequence: 2, timestamp: '2026-03-01T12:00:00Z',
      latitude: 51.5074, longitude: -.1278, speed_kph: 26, heading_degrees: 30, battery_percent: 18, state: 'EN_ROUTE',
    }, anomaly: 'VehicleBatteryLow' };
    const view = render(<VehicleDetails vehicle={vehicle} now={now} />);
    expect(screen.getByText('Stale')).toBeVisible();
    expect(screen.getByText('En route')).toBeVisible();
    expect(screen.getByText('26 km/h')).toBeVisible();
    expect(screen.getByText('Battery low')).toBeVisible();
    view.rerender(<VehicleDetails vehicle={vehicle} now={now + 60_000} />);
    expect(screen.getByText('Disconnected')).toBeVisible();
  });

  it('distinguishes broker publication from vehicle execution', () => {
    const assignment: Assignment = { id: 'a', command_id: 'b', vehicle_id: 'vehicle-01', publication_status: 'PENDING',
      command_expires_at: '2026-12-01T00:00:00Z' };
    const now = new Date('2026-11-01').getTime();
    const view = render(<CommandStatus assignment={assignment} now={now} />);
    expect(screen.getByText('Pending publication')).toBeVisible();
    expect(screen.getByText('Awaiting acknowledgement')).toBeVisible();
    view.rerender(<CommandStatus assignment={{ ...assignment, publication_status: 'PUBLISHED', execution_status: 'REJECTED',
      failure_reason: 'Vehicle busy' }} now={now} />);
    expect(screen.getByText('Published')).toBeVisible();
    expect(screen.getByText('Rejected')).toBeVisible();
    expect(screen.getByText('Vehicle busy')).toBeVisible();
  });
});

it('rejects missing locations and shows backend errors for a valid form', async () => {
  const fetch = vi.fn().mockResolvedValue(new Response(JSON.stringify({ error: 'Destination outside operating area' }),
    { status: 400, headers: { 'Content-Type': 'application/json' } }));
  vi.stubGlobal('fetch', fetch);
  function Form() {
    const [fields, setFields] = useState(blankFields);
    return <DeliveryForm open onClose={vi.fn()} fields={fields} setFields={setFields} onPick={vi.fn()} onCreated={vi.fn()} />;
  }
  render(<QueryClientProvider client={new QueryClient()}><Form /></QueryClientProvider>);
  const dialog = within(screen.getByRole('dialog'));
  fireEvent.click(dialog.getByRole('button', { name: 'Create delivery' }));
  expect(await dialog.findByRole('alert')).toHaveTextContent('Enter valid latitude');
  expect(fetch).not.toHaveBeenCalled();
  for (const point of ['pickup', 'destination']) {
    fireEvent.change(dialog.getByRole('textbox', { name: point + ' latitude' }), { target: { value: '51.5' } });
    fireEvent.change(dialog.getByRole('textbox', { name: point + ' longitude' }), { target: { value: '0' } });
  }
  fireEvent.click(dialog.getByRole('button', { name: 'Create delivery' }));
  expect(await dialog.findByText('Destination outside operating area')).toBeVisible();
});

it('surfaces assignment conflicts reported by the fleet API', async () => {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify({ error: 'vehicle is already assigned' }), { status: 409 })));
  await expect(assignDelivery('delivery-1', 'vehicle-1')).rejects.toThrow('vehicle is already assigned');
});

it('resynchronizes on initial subscription, update, and reconnect', async () => {
  class FakeStream extends EventTarget {
    static current: FakeStream;
    onerror?: () => void;
    close = vi.fn();
    constructor() { super(); FakeStream.current = this; }
  }
  vi.stubGlobal('EventSource', FakeStream);
  const read = vi.fn().mockResolvedValue({});
  const client = new QueryClient();
  function Probe() {
    useQuery({ queryKey: snapshotKey, queryFn: read });
    const { status, positions } = useRealtime();
    return <output>{status}{positions.get("vehicle-1")?.sequence}</output>;
  }
  const view = render(<QueryClientProvider client={client}><Probe /></QueryClientProvider>);
  await waitFor(() => expect(read).toHaveBeenCalledTimes(1));
  act(() => { FakeStream.current.dispatchEvent(new Event('sync')); });
  await waitFor(() => expect(read).toHaveBeenCalledTimes(2));
  act(() => { FakeStream.current.dispatchEvent(new Event('invalidate')); });
  await waitFor(() => expect(read).toHaveBeenCalledTimes(3));
  act(() => FakeStream.current.onerror?.());
  expect(screen.getByText('reconnecting')).toBeVisible();
  act(() => { FakeStream.current.dispatchEvent(new Event('sync')); });
  await waitFor(() => expect(read).toHaveBeenCalledTimes(4));
  expect(screen.getByText('live')).toBeVisible();
  const send = (sequence: number) => FakeStream.current.dispatchEvent(new MessageEvent('positions', {
    data: JSON.stringify([{ vehicle_id: 'vehicle-1', timestamp: '2026-01-01T12:00:00Z', sequence }]),
  }));
  act(() => { send(5); send(4); });
  expect(screen.getByText('live5')).toBeVisible();
  view.unmount();
  expect(FakeStream.current.close).toHaveBeenCalled();
});

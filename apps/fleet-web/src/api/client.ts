import { useEffect, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import type { components, paths } from './schema';

export type Snapshot = components['schemas']['ConsoleSnapshot'];
export type Vehicle = components['schemas']['ConsoleVehicle'];
export type Delivery = components['schemas']['Delivery'];
export type Assignment = components['schemas']['Assignment'];
export type Position = components['schemas']['Position'];
export type Activity = components['schemas']['Activity'];
export type Telemetry = NonNullable<Vehicle['telemetry']>;
type CreateDeliveryBody = paths['/deliveries']['post']['requestBody']['content']['application/json'];

export const snapshotKey = ['console'] as const;

async function request<T>(path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const response = await fetch('/api' + path, {
    method: body === undefined ? 'GET' : 'POST',
    headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
    signal,
  });
  if (!response.ok) {
    const data: unknown = await response.json().catch(() => undefined);
    const message = data && typeof data === 'object' && 'error' in data && typeof data.error === 'string'
      ? data.error : `Request failed (HTTP ${response.status})`;
    throw new Error(message);
  }
  return response.json() as Promise<T>;
}

export const getSnapshot = (signal?: AbortSignal) => request<Snapshot>('/console', undefined, signal);
export const createDelivery = (body: CreateDeliveryBody) => request<Delivery>('/deliveries', body);
export const registerVehicle = (id: string) => request<{ id: string }>('/vehicles', { id });
export const assignDelivery = (id: string, vehicle: string) => request<Assignment>(`/deliveries/${encodeURIComponent(id)}/assignments`, { vehicle_id: vehicle });

export function latestReading(current: Telemetry | undefined, incoming: Telemetry | undefined) {
  if (!incoming) return current;
  if (!current) return incoming;
  const currentTime = Date.parse(current.timestamp), incomingTime = Date.parse(incoming.timestamp);
  if (incomingTime > currentTime || (incomingTime === currentTime && incoming.sequence > current.sequence)) return incoming;
  return current;
}

export function useRealtime() {
  const client = useQueryClient();
  const [status, setStatus] = useState<'connecting' | 'live' | 'reconnecting'>('connecting');
  const [positions, setPositions] = useState<ReadonlyMap<string, Telemetry>>(() => new Map());
  useEffect(() => {
    let stream: EventSource | undefined;
    let active = true;
    let queued = false;
    let refreshing = false;
    const refresh = async () => {
      queued = true;
      if (refreshing) return;
      refreshing = true;
      try {
        while (queued && active) {
          queued = false;
          await client.cancelQueries({ queryKey: snapshotKey });
          if (active) await client.invalidateQueries({ queryKey: snapshotKey });
        }
      } finally {
        refreshing = false;
      }
    };
    const ready = () => { setStatus('live'); void refresh(); };
    const changed = () => { void refresh(); };
    const moved = (message: Event) => {
      let readings: Telemetry[];
      try { readings = JSON.parse((message as MessageEvent<string>).data) as Telemetry[]; }
      catch { void refresh(); return; }
      if (!Array.isArray(readings)) { void refresh(); return; }
      const snapshot = client.getQueryData<Snapshot>(snapshotKey);
      const known = new Set(snapshot?.discovered_vehicle_ids);
      for (const vehicle of snapshot?.vehicles ?? []) known.add(vehicle.id);
      if (readings.some(reading => !known.has(reading.vehicle_id))) void refresh();
      setPositions(previous => {
        const next = new Map(previous);
        for (const reading of readings) {
          if (latestReading(next.get(reading.vehicle_id), reading) !== reading) continue;
          next.delete(reading.vehicle_id);
          next.set(reading.vehicle_id, reading);
          if (next.size > 512) next.delete(next.keys().next().value!);
        }
        return next;
      });
    };
    const connect = () => {
      stream?.close();
      stream = new EventSource('/api/events');
      stream.addEventListener('positions', moved);
      stream.addEventListener('sync', ready);
      stream.addEventListener('invalidate', changed);
      stream.onerror = () => setStatus('reconnecting');
    };
    const disconnect = () => {
      stream?.close();
      stream = undefined;
      setStatus('reconnecting');
    };
    window.addEventListener('offline', disconnect);
    window.addEventListener('online', connect);
    if (navigator.onLine) connect();
    else setStatus('reconnecting');
    return () => {
      active = false;
      stream?.close();
      window.removeEventListener('offline', disconnect);
      window.removeEventListener('online', connect);
    };
  }, [client]);
  return { status, positions };
}

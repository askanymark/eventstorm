import { useEffect, useRef, useState } from 'react';
import maplibregl, { type GeoJSONSource } from 'maplibre-gl';
import { LocateFixed, MapPin } from 'lucide-react';
import type { Delivery, Position, Vehicle } from '../api/client';
import { connectivity, operationalState } from './status';
import { Button } from '../components/ui/button';
import 'maplibre-gl/dist/maplibre-gl.css';

type Config = { mapStyle: string; latitude: number; longitude: number; region: string };
declare global { interface Window { EVENTSTORM_CONFIG?: Config } }
export const config: Config = window.EVENTSTORM_CONFIG ?? {
  mapStyle: 'https://tiles.openfreemap.org/styles/positron', latitude: 51.5074, longitude: -0.1278, region: 'London, UK',
};

type Pick = 'pickup' | 'destination';

function useMap({ onSelect, onPick }: { onSelect: (id: string) => void; onPick: (position: Position) => void }) {
  const container = useRef<HTMLDivElement>(null);
  const map = useRef<maplibregl.Map | null>(null);
  const handlers = useRef({ onSelect, onPick });
  handlers.current = { onSelect, onPick };
  const [ready, setReady] = useState(false);
  const [error, setError] = useState(false);
  useEffect(() => {
    if (!container.current) return;
    let instance: maplibregl.Map;
    try {
      instance = new maplibregl.Map({
        container: container.current, style: config.mapStyle, center: [config.longitude, config.latitude],
        zoom: 13, maxPitch: 0, dragRotate: false, attributionControl: { compact: true },
      });
    } catch {
      setError(true);
      return;
    }
    map.current = instance;
    instance.addControl(new maplibregl.NavigationControl({ showCompass: false }), 'bottom-right');
    instance.on('click', ({ lngLat }) => handlers.current.onPick({ latitude: lngLat.lat, longitude: lngLat.wrap().lng }));
    instance.on('load', () => {
      instance.addSource('route', { type: 'geojson', data: { type: 'FeatureCollection', features: [] } });
      instance.addLayer({
        id: 'remaining-route', source: 'route', type: 'line',
        layout: { 'line-cap': 'round' },
        paint: { 'line-color': '#087d72', 'line-width': 4, 'line-dasharray': [2, 1], 'line-opacity': .85 },
      });
      setReady(true);
    });
    const observer = new ResizeObserver(() => instance.resize());
    observer.observe(container.current);
    return () => {
      observer.disconnect();
      instance.remove();
      map.current = null;
    };
  }, []);
  return { container, map, handlers, ready, error };
}

export function FleetMap({ vehicles, selected, delivery, now, choosing, onSelect, onPick, onCancelPick }:
  {
    vehicles: Vehicle[]; selected?: Vehicle; delivery?: Delivery; now: number; choosing?: Pick;
    onSelect: (id: string) => void; onPick: (position: Position) => void; onCancelPick: () => void;
  }) {
  const { container, map, handlers, ready, error } = useMap({ onSelect, onPick });
  const markers = useRef(new Map<string, maplibregl.Marker>());
  const fitted = useRef(false);
  const [mapMounted, setMapMounted] = useState(false);
  useEffect(() => {
    if (map.current) setMapMounted(true);
    const current = markers.current;
    return () => { for (const marker of current.values()) marker.remove(); current.clear(); };
  }, [map]);

  const fit = () => {
    const points = vehicles.flatMap(vehicle => vehicle.telemetry ? [[vehicle.telemetry.longitude, vehicle.telemetry.latitude] as [number, number]] : []);
    if (!map.current || !points.length) return;
    const bounds = new maplibregl.LngLatBounds(points[0], points[0]);
    for (const point of points) bounds.extend(point);
    map.current.fitBounds(bounds, { padding: 78, maxZoom: 14, duration: 450 });
  };
  useEffect(() => {
    if (!fitted.current && mapMounted && vehicles.some(vehicle => vehicle.telemetry)) {
      fitted.current = true;
      fit();
    }
  });
  useEffect(() => {
    if (!map.current) return;
    map.current.getCanvas().style.cursor = choosing ? 'crosshair' : '';
  }, [choosing, map]);

  useEffect(() => {
    if (!map.current || !mapMounted) return;
    const occupied = new Map<string, number>();
    const active = new Set<string>();
    for (const vehicle of vehicles) {
      const telemetry = vehicle.telemetry;
      if (!telemetry) continue;
      active.add(vehicle.id);
      let marker = markers.current.get(vehicle.id);
      if (!marker) {
        const node = document.createElement('button');
        node.type = 'button';
        node.className = 'vehicle-marker';
        const indicator = document.createElement('span');
        indicator.className = 'marker-direction';
        const center = document.createElement('span');
        center.className = 'marker-center';
        center.textContent = vehicle.id.split('-').at(-1)?.slice(-2) ?? 'V';
        node.append(indicator, center);
        node.addEventListener('click', event => { event.stopPropagation(); handlers.current.onSelect(vehicle.id); });
        marker = new maplibregl.Marker({ element: node }).setLngLat([telemetry.longitude, telemetry.latitude]).addTo(map.current);
        markers.current.set(vehicle.id, marker);
      }
      const node = marker.getElement();
      const status = connectivity(vehicle, now);
      node.dataset.selected = String(selected?.id === vehicle.id);
      node.dataset.connection = status.toLowerCase();
      node.dataset.state = telemetry.state;
      node.style.setProperty('--heading', `${telemetry.heading_degrees}deg`);
      node.setAttribute('aria-label', `Map vehicle ${vehicle.id}, ${operationalState(telemetry.state)}, ${status}${vehicle.assignment_id ? ', assigned' : ''}`);
      node.title = vehicle.id;
      const key = `${telemetry.longitude}:${telemetry.latitude}`;
      const count = occupied.get(key) ?? 0;
      occupied.set(key, count + 1);
      // Separate overlapping glyphs in screen pixels without changing geographic positions.
      marker.setOffset([count === 0 ? 0 : (count % 2 ? 1 : -1) * Math.ceil(count / 2) * 33, 0]);
      marker.setLngLat([telemetry.longitude, telemetry.latitude]);
    }
    for (const [id, marker] of markers.current) {
      if (!active.has(id)) { marker.remove(); markers.current.delete(id); }
    }
  }, [map, mapMounted, vehicles, selected?.id, now, handlers]);

  useEffect(() => {
    const instance = map.current;
    if (!instance || !ready) return;
    const source = instance.getSource<GeoJSONSource>('route');
    const destination = delivery?.destination;
    const position = selected?.telemetry;
    const route = !!position && !!destination && selected?.delivery_id === delivery?.id;
    const waypoints = position && destination
      ? [position, ...(position.route_target === 'PICKUP' && delivery?.pickup ? [delivery.pickup] : []), destination]
      : [];
    const coordinates: [number, number][] = [];
    for (const point of waypoints) {
      const previous = coordinates.at(-1)?.[0] ?? point.longitude;
      coordinates.push([point.longitude + 360 * Math.round((previous - point.longitude) / 360), point.latitude]);
    }
    source?.setData(route ? {
      type: 'Feature', properties: {}, geometry: { type: 'LineString',
        coordinates },
    } : { type: 'FeatureCollection', features: [] });
  }, [map, ready, selected, delivery]);

  useEffect(() => {
    const instance = map.current;
    if (!instance || !mapMounted || !delivery) return;
    const pins = ([['Pickup', delivery.pickup], ['Destination', delivery.destination]] as const).flatMap(([label, point]) => {
      if (!point) return [];
      const element = document.createElement('div');
      element.className = `route-pin ${label.toLowerCase()}`;
      element.textContent = label === 'Pickup' ? 'P' : 'D';
      element.title = label;
      element.setAttribute('aria-label', label);
      return [new maplibregl.Marker({ element }).setLngLat([point.longitude, point.latitude]).addTo(instance)];
    });
    return () => pins.forEach(pin => pin.remove());
  }, [map, mapMounted, delivery?.id, delivery?.pickup?.latitude, delivery?.pickup?.longitude, delivery?.destination.latitude, delivery?.destination.longitude]);

  return <section className="panel map-panel" aria-label="Live fleet map">
    <div className="panel-heading"><div><h2>Fleet map</h2><p><MapPin size={13} /> {config.region}</p></div>
      <Button variant="outline" onClick={fit}><LocateFixed size={16} /> Fit fleet</Button></div>
    <div className="map-area">
      <div ref={container} className="map-canvas" aria-label="Interactive geographic map" />
      {error && <div className="map-note">The map needs WebGL. Vehicle positions remain available in the fleet list.</div>}
      {choosing && <div className="map-note"><MapPin size={16} /> Select the {choosing} on the map <Button variant="outline" onClick={onCancelPick}>Cancel</Button></div>}
      <div className="map-legend"><span><i /> Online</span><span><i className="legend-stale" /> Stale or disconnected</span>{delivery && <span>P Pickup · D Destination</span>}</div>
    </div>
  </section>;
}

import { MapPin, Plus } from 'lucide-react';
import { useMutation } from '@tanstack/react-query';
import { useState, type FormEvent } from 'react';
import { createDelivery, registerVehicle, type Delivery, type Position } from '../api/client';
import { Button } from '../components/ui/button';
import { Dialog } from '../components/ui/dialog';

export type Point = 'pickup' | 'destination';
export type Fields = Record<Point, { latitude: string; longitude: string }>;
export const blankFields = (): Fields => ({ pickup: { latitude: '', longitude: '' }, destination: { latitude: '', longitude: '' } });
export function parsePosition(values: Fields[Point]): Position | undefined {
  if (!values.latitude.trim() || !values.longitude.trim()) return;
  const latitude = Number(values.latitude), longitude = Number(values.longitude);
  if (Number.isFinite(latitude) && Number.isFinite(longitude) && Math.abs(latitude) <= 90 && Math.abs(longitude) <= 180) {
    return { latitude, longitude };
  }
}

export function DeliveryForm({ open, onClose, fields, setFields, onPick, onCreated }:
  { open: boolean; onClose: () => void; fields: Fields; setFields: (fields: Fields) => void;
    onPick: (point: Point) => void; onCreated: (delivery: Delivery) => void }) {
  const [validation, setValidation] = useState('');
  const create = useMutation({ mutationFn: createDelivery, onSuccess: onCreated });
  const close = () => { setValidation(''); create.reset(); onClose(); };
  function submit(event: FormEvent) {
    event.preventDefault();
    setValidation('');
    const pickup = parsePosition(fields.pickup);
    const destination = parsePosition(fields.destination);
    if (!pickup || !destination) {
      setValidation('Enter valid latitude and longitude for both locations.');
      return;
    }
    create.mutate({ pickup, destination });
  }
  return <Dialog open={open} onOpenChange={next => { if (!next) close(); }}
    title="New delivery" description="Set the pickup and destination coordinates.">
    <form onSubmit={submit} noValidate className="form-stack">
      {(['pickup', 'destination'] as const).map(point =>
        <fieldset key={point} className="location-fields">
          <legend>{point === 'pickup' ? 'Pickup' : 'Destination'}</legend>
          <Button type="button" variant="outline" onClick={() => onPick(point)}><MapPin size={15}/> Pick {point} on map</Button>
          <div className="field-row">
            {(['latitude', 'longitude'] as const).map(axis => <label key={axis}>{axis === 'latitude' ? 'Latitude' : 'Longitude'}
              <input aria-label={`${point} ${axis}`} inputMode="decimal" value={fields[point][axis]} placeholder="0.000000"
                onChange={event => setFields({ ...fields, [point]: { ...fields[point], [axis]: event.target.value } })}/>
            </label>)}
          </div>
        </fieldset>
      )}
      {(validation || create.error) && <p role="alert" className="form-error">{validation || create.error?.message}</p>}
      <div className="dialog-actions"><Button type="button" variant="outline" onClick={close}>Cancel</Button>
        <Button type="submit" disabled={create.isPending}><Plus size={16}/> {create.isPending ? 'Creating…' : 'Create delivery'}</Button></div>
    </form>
  </Dialog>;
}

export function RegisterForm({ open, onClose, discovered, onRegistered }:
  { open: boolean; onClose: () => void; discovered: string[]; onRegistered: (id: string) => void }) {
  const [id, setID] = useState('');
  const register = useMutation({ mutationFn: registerVehicle, onSuccess: vehicle => { setID(''); onRegistered(vehicle.id); } });
  return <Dialog open={open} onOpenChange={next => { if (!next) { register.reset(); onClose(); } }}
    title="Register vehicle" description="Use the ID reported by the simulator.">
    <form className="form-stack" onSubmit={event => { event.preventDefault(); register.mutate(id.trim()); }}>
      <label>Vehicle ID<input value={id} onChange={event => setID(event.target.value)} list="discovered-vehicles" required autoComplete="off" /></label>
      <datalist id="discovered-vehicles">{discovered.map(vehicle => <option key={vehicle} value={vehicle} />)}</datalist>
      {discovered.length > 0 && <div className="discovered">{discovered.map(vehicle =>
        <Button key={vehicle} type="button" variant="outline" onClick={() => setID(vehicle)}>{vehicle}</Button>)}</div>}
      {register.error && <p role="alert" className="form-error">{register.error.message}</p>}
      <div className="dialog-actions"><Button type="submit" disabled={register.isPending || !id.trim()}>Register vehicle</Button></div>
    </form>
  </Dialog>;
}

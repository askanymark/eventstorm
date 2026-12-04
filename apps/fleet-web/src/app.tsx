import { useEffect, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Activity as ActivityIcon, BatteryMedium, CheckCircle2, CircleAlert, ClipboardList, Clock3,
  Crosshair, Gauge, Layers3, MapPin, Plus, Radio, Search, Truck, Wifi, Zap } from 'lucide-react';
import { assignDelivery, getSnapshot, snapshotKey, useRealtime, latestReading, type Activity, type Delivery, type Position, type Vehicle } from './api/client';
import { Button } from './components/ui/button';
import { blankFields, DeliveryForm, RegisterForm, type Point } from './features/forms';
import { FleetMap } from './features/map';
import { connectivity, deliveryState, eventLabels, executionLabel, operationalState, shortID, timeLabel } from './features/status';

const empty = { vehicles: [], deliveries: [], events: [], discovered_vehicle_ids: [], delivery_counts: { active: 0, completed: 0 } };

function useClock() {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(id);
  }, []);
  return now;
}

export function App() {
  const client = useQueryClient();
  const query = useQuery({ queryKey: snapshotKey, queryFn: ({ signal }) => getSnapshot(signal), refetchInterval: 20_000 });
  const { status: live, positions } = useRealtime();
  const now = useClock();
  const snapshot = query.data ?? empty;
  const data = { ...snapshot, vehicles: snapshot.vehicles.map(vehicle => ({
    ...vehicle, telemetry: latestReading(vehicle.telemetry, positions.get(vehicle.id)),
  })) };
  const [vehicleID, setVehicleID] = useState('');
  const [deliveryID, setDeliveryID] = useState('');
  const [search, setSearch] = useState('');
  const [state, setState] = useState('');
  const [deliveryFilter, setDeliveryFilter] = useState('All');
  const [registration, setRegistration] = useState(false);
  const [creating, setCreating] = useState(false);
  const [fields, setFields] = useState(blankFields);
  const [choosing, setChoosing] = useState<Point>();
  const [assignmentVehicle, setAssignmentVehicle] = useState('');
  const selected = data.vehicles.find(vehicle => vehicle.id === vehicleID);
  const delivery = data.deliveries.find(item => item.id === deliveryID);
  const mappedDelivery = delivery ?? data.deliveries.find(item => item.id === selected?.delivery_id);
  const visible = data.vehicles.filter(vehicle => vehicle.id.toLowerCase().includes(search.toLowerCase()) &&
    (!state || vehicle.telemetry?.state === state || (state === 'UNKNOWN' && !vehicle.telemetry)));
  const online = data.vehicles.filter(vehicle => connectivity(vehicle, now) === 'Online').length;
  const active = snapshot.delivery_counts?.active ?? 0;
  const delivered = snapshot.delivery_counts?.completed ?? 0;

  const refresh = () => client.invalidateQueries({ queryKey: snapshotKey });
  const assign = useMutation({
    mutationFn: ({ id, vehicle }: { id: string; vehicle: string }) => assignDelivery(id, vehicle),
    onSuccess: async (_assignment, { vehicle }) => {
      setVehicleID(vehicle);
      await refresh();
    },
  });
  const selectVehicle = (id: string) => {
    setVehicleID(id);
    setDeliveryID(data.vehicles.find(vehicle => vehicle.id === id)?.delivery_id ?? '');
    setAssignmentVehicle(id);
    assign.reset();
  };
  const selectDelivery = (item: Delivery) => {
    setDeliveryID(item.id);
    if (item.assignment?.vehicle_id) {
      setVehicleID(item.assignment.vehicle_id);
      setAssignmentVehicle(item.assignment.vehicle_id);
    }
    assign.reset();
  };
  const pick = (position: Position) => {
    if (!choosing) return;
    setFields({ ...fields, [choosing]: { latitude: position.latitude.toFixed(6), longitude: position.longitude.toFixed(6) } });
    setChoosing(undefined);
    setCreating(true);
  };

  return <>
    <header className="topbar">
      <div className="bar-inner">
        <a href="#overview" className="brand"><span className="brand-mark"><Zap size={21} fill="currentColor"/></span><span>EventStorm</span></a>
        <nav aria-label="Operations navigation"><a className="nav-active" href="#overview"><Layers3 size={16}/> Overview</a><a href="#deliveries"><ClipboardList size={16}/> Deliveries</a><a href="#activity"><ActivityIcon size={16}/> Activity</a></nav>
        <div className={`stream-state ${live}`} role="status"><i/>{live === 'live' ? 'Live updates' : live === 'reconnecting' ? 'Reconnecting' : 'Connecting'}</div>
      </div>
    </header>
    <main id="overview">
      <div className="page-heading">
        <div><h1>Fleet operations</h1><p>Track your fleet and manage deliveries in real time.</p></div>
        <Button onClick={() => { setFields(blankFields()); setCreating(true); }}><Plus size={19}/> New delivery</Button>
      </div>
      {query.error && <p role="alert" className="form-error">Fleet data unavailable. {query.error.message}</p>}
      <div className="stats-grid">
        <Metric icon={<Truck size={20}/>} label="Registered vehicles" value={data.vehicles.length} tone="navy"/>
        <Metric icon={<Wifi size={20}/>} label="Vehicles online" value={online} tone="teal"/>
        <Metric icon={<ClipboardList size={20}/>} label="Active deliveries" value={active} tone="blue"/>
        <Metric icon={<CheckCircle2 size={20}/>} label="Completed deliveries" value={delivered} tone="green"/>
      </div>
      <div className="workspace">
        <aside className="panel fleet-panel">
          <div className="panel-heading"><div><h2>Vehicles</h2><p>{data.vehicles.length} registered</p></div>
            <Button variant="outline" className="icon-button" onClick={() => setRegistration(true)} aria-label="Register a vehicle"><Plus size={18}/></Button></div>
          <div className="fleet-filters">
            <div className="search-field"><Search size={16}/><input aria-label="Search vehicles" placeholder="Search vehicles" value={search} onChange={event => setSearch(event.target.value)}/></div>
            <select aria-label="Vehicle operational state" value={state} onChange={event => setState(event.target.value)}>
              <option value="">All vehicle states</option>
              {['IDLE', 'ASSIGNED', 'EN_ROUTE', 'DELIVERING', 'UNKNOWN'].map(s => <option key={s} value={s}>{operationalState(s)}</option>)}
            </select>
          </div>
          <div className="fleet-list">
            {visible.map(vehicle => <VehicleRow key={vehicle.id} vehicle={vehicle} selected={vehicleID === vehicle.id} now={now} onClick={() => selectVehicle(vehicle.id)} />)}
            {visible.length === 0 && <div className="empty-state">{query.isLoading ? 'Loading fleet…' : data.vehicles.length ? 'No matching vehicles.' : 'Register a simulator to show it on the map.'}
              {!data.vehicles.length && <Button variant="outline" onClick={() => setRegistration(true)}><Plus size={15}/> Register vehicle</Button>}</div>}
          </div>
          {data.discovered_vehicle_ids.length > 0 && <button className="discover-action" type="button" onClick={() => setRegistration(true)}><Radio size={15}/>{data.discovered_vehicle_ids.length} unregistered simulator{data.discovered_vehicle_ids.length === 1 ? '' : 's'} detected</button>}
        </aside>
        <FleetMap vehicles={visible} selected={selected} delivery={mappedDelivery} now={now} choosing={choosing}
          onSelect={selectVehicle} onPick={pick} onCancelPick={() => { setChoosing(undefined); setCreating(true); }} />
        <div className="context-column">
          <VehicleDetails vehicle={selected} now={now}/>
          <EventFeed events={data.events} vehicles={data.vehicles} />
        </div>
      </div>
      <section id="deliveries" className="panel deliveries-panel">
        <div className="panel-heading"><div><h2>Deliveries</h2><p>Recent assignments and outcomes</p></div>
          <select aria-label="Filter deliveries" value={deliveryFilter} onChange={event => setDeliveryFilter(event.target.value)}>
            {['All', 'Pending', 'Active', 'Completed', 'Failed'].map(filter => <option key={filter}>{filter}</option>)}
          </select>
        </div>
        <div className="delivery-content">
          <div className="delivery-table-wrap">
            <table><thead><tr><th>Delivery</th><th>Status</th><th>Vehicle</th><th>Destination</th></tr></thead>
              <tbody>{data.deliveries.filter(item => matchesDelivery(item, deliveryFilter)).map(item =>
                <tr key={item.id} data-selected={deliveryID === item.id}>
                  <td><button type="button" className="table-link" aria-label={`Inspect delivery ${shortID(item.id)}`} onClick={() => selectDelivery(item)}>{shortID(item.id)}</button></td>
                  <td><Status tone={item.state === 'COMPLETED' ? 'good' : 'neutral'}>{deliveryState(item.state)}</Status></td>
                  <td>{item.assignment?.vehicle_id ?? 'Unassigned'}</td>
                  <td className="coordinate">{coordinates(item.destination)}</td>
                </tr>)}</tbody>
            </table>
            {data.deliveries.filter(item => matchesDelivery(item, deliveryFilter)).length === 0 && <div className="empty-state">No deliveries in this view.</div>}
          </div>
          {delivery && <div role="region" className="delivery-detail" aria-label="Delivery details">
            <div className="detail-title"><h3>Delivery {shortID(delivery.id)}</h3><Status tone={delivery.state === 'COMPLETED' ? 'good' : 'neutral'}>{deliveryState(delivery.state)}</Status></div>
            <p className="detail-position"><MapPin size={14}/> {coordinates(delivery.destination)}</p>
            {delivery.assignment && <CommandStatus assignment={delivery.assignment} now={now}/>}
            {delivery.state === 'PENDING' && <form className="assign-form" onSubmit={event => { event.preventDefault(); assign.mutate({ id: delivery.id, vehicle: assignmentVehicle }); }}>
              <label>Available vehicles
                <select aria-label="Available vehicles" value={assignmentVehicle} onChange={event => setAssignmentVehicle(event.target.value)} required>
                  <option value="">Choose a vehicle</option>
                  {data.vehicles.filter(vehicle => vehicle.available).map(vehicle => <option key={vehicle.id} value={vehicle.id}>{vehicle.id}</option>)}
                </select>
              </label>
              <Button disabled={assign.isPending}>Assign delivery</Button>
              {assign.error && <p className="form-error" role="alert">{assign.error.message}</p>}
            </form>}
          </div>}
        </div>
      </section>
    </main>
    <DeliveryForm open={creating} onClose={() => setCreating(false)} fields={fields} setFields={setFields}
      onPick={point => { setChoosing(point); setCreating(false); window.location.hash = 'overview'; }}
      onCreated={item => {
        setCreating(false); setDeliveryID(item.id); setDeliveryFilter('All'); setAssignmentVehicle(vehicleID);
        assign.reset(); void refresh(); window.location.hash = 'deliveries';
      }} />
    <RegisterForm open={registration} onClose={() => setRegistration(false)} discovered={data.discovered_vehicle_ids}
      onRegistered={id => { setRegistration(false); selectVehicle(id); void refresh(); }} />
  </>;
}

function Metric({ icon, label, value, tone }: { icon: React.ReactNode; label: string; value: number; tone: string }) {
  return <div className="metric"><span className={`metric-icon ${tone}`}>{icon}</span><div><p>{label}</p><strong>{value}</strong></div></div>;
}

function Status({ children, tone = 'neutral' }: { children: React.ReactNode; tone?: string }) {
  return <span className={`status-pill ${tone}`}>{children}</span>;
}

function VehicleRow({ vehicle, selected, now, onClick }: { vehicle: Vehicle; selected: boolean; now: number; onClick: () => void }) {
  const connection = connectivity(vehicle, now);
  return <button type="button" className="vehicle-row" aria-pressed={selected} onClick={onClick}>
    <span className="truck-tile"><Truck size={19}/></span>
    <span className="vehicle-row-text"><strong>{vehicle.id}</strong><span>{operationalState(vehicle.telemetry?.state)} <b>·</b> {vehicle.telemetry ? `${Math.round(vehicle.telemetry.speed_kph)} km/h` : 'No reading'}</span></span>
    <span className={`connection-dot ${connection === 'Online' ? 'online' : ''}`} aria-label={connection} title={connection} />
  </button>;
}

function coordinates(position: Position) { return `${position.latitude.toFixed(5)}, ${position.longitude.toFixed(5)}`; }

export function VehicleDetails({ vehicle, now }: { vehicle?: Vehicle; now: number }) {
  const telemetry = vehicle?.telemetry;
  return <section className="panel vehicle-details" aria-label="Vehicle details">
    <div className="panel-heading"><h2>Vehicle details</h2><Crosshair size={17}/></div>
    {!vehicle ? <div className="empty-state">Select a vehicle to view its latest telemetry.</div> : <div className="vehicle-detail-body">
      <div className="detail-title"><h3>{vehicle.id}</h3><Status tone={connectivity(vehicle, now) === 'Online' ? 'good' : 'warning'}>{connectivity(vehicle, now)}</Status></div>
      <dl className="vehicle-readings">
        <div><dt><Gauge size={14}/>Speed</dt><dd>{telemetry ? `${Math.round(telemetry.speed_kph)} km/h` : '—'}</dd></div>
        <div><dt><BatteryMedium size={15}/>Battery</dt><dd>{telemetry ? `${Math.round(telemetry.battery_percent)}%` : '—'}</dd></div>
        <div><dt>State</dt><dd>{operationalState(telemetry?.state)}</dd></div>
        <div><dt>Last reported</dt><dd>{timeLabel(telemetry?.timestamp)}</dd></div>
        <div><dt>Position</dt><dd data-testid="vehicle-position" className="coordinate">{telemetry ? coordinates(telemetry) : '—'}</dd></div>
        {telemetry?.route_target && <div><dt>Next stop</dt><dd>{telemetry.route_target === 'PICKUP' ? 'Pickup' : 'Destination'}</dd></div>}
        <div><dt>Assignment</dt><dd>{vehicle.delivery_id ? shortID(vehicle.delivery_id) : 'None'}</dd></div>
      </dl>
      {vehicle.anomaly && <p className="anomaly"><CircleAlert size={15}/> {eventLabels[vehicle.anomaly]}</p>}
    </div>}
  </section>;
}

export function CommandStatus({ assignment, now }: { assignment: NonNullable<Delivery['assignment']>; now: number }) {
  const failed = assignment.execution_status === 'FAILED' || assignment.execution_status === 'REJECTED';
  const publication = { PENDING: 'Pending publication', PUBLISHED: 'Published', EXPIRED: 'Expired' }[assignment.publication_status];
  return <div role="group" className="command-status" aria-label="Command lifecycle">
    <div><span>Broker publication</span><Status>{publication}</Status></div>
    <div><span>Vehicle execution</span><Status tone={failed ? 'warning' : assignment.execution_status === 'COMPLETED' ? 'good' : 'neutral'}>{executionLabel(assignment, now)}</Status></div>
    {assignment.failure_reason && <p className="form-error">{assignment.failure_reason}</p>}
  </div>;
}

function matchesDelivery(item: Delivery, filter: string) {
  switch (filter) {
    case 'Pending': return item.state === 'PENDING';
    case 'Active': return item.state === 'ASSIGNED' || item.state === 'IN_PROGRESS';
    case 'Completed': return item.state === 'COMPLETED';
    case 'Failed': return ['FAILED', 'REJECTED'].includes(item.assignment?.execution_status ?? '');
    default: return true;
  }
}

function EventFeed({ events, vehicles }: { events: Activity[]; vehicles: Vehicle[] }) {
  const [kind, setKind] = useState('');
  const [vehicle, setVehicle] = useState('');
  const filtered = events.filter(event => (!kind || event.event_type === kind) && (!vehicle || event.vehicle_id === vehicle));
  return <section className="panel event-panel" id="activity">
    <div className="panel-heading"><div><h2>Activity</h2><p>Operational events</p></div><ActivityIcon size={17}/></div>
    <div className="event-filters">
      <select aria-label="Event type" value={kind} onChange={event => setKind(event.target.value)}>
        <option value="">All events</option>{Object.entries(eventLabels).map(([key, title]) => <option key={key} value={key}>{title}</option>)}
      </select>
      <select aria-label="Event vehicle" value={vehicle} onChange={event => setVehicle(event.target.value)}>
        <option value="">All vehicles</option>{vehicles.map(v => <option key={v.id} value={v.id}>{v.id}</option>)}
      </select>
    </div>
    <ol className="event-list" aria-label="Recent operational events">
      {filtered.map(event => <li key={event.id}>
        <span className={`event-icon ${event.event_type.includes('Completed') ? 'good' : ''}`}>
          {event.event_type.includes('Completed') ? <CheckCircle2 size={16}/> : event.event_type.includes('Battery') ? <BatteryMedium size={16}/> : <Radio size={16}/>}
        </span>
        <div><strong>{eventLabels[event.event_type] ?? event.event_type}</strong>
          <span>{[event.vehicle_id, event.delivery_id && shortID(event.delivery_id)].filter(Boolean).join(' · ')}</span></div>
        <time dateTime={event.observed_at} title={event.observed_at}><Clock3 size={12}/>{timeLabel(event.observed_at)}</time>
      </li>)}
    </ol>
    {!filtered.length && <div className="empty-state">No matching events yet.</div>}
  </section>;
}

import { expect, test } from '@playwright/test';
import type { Snapshot } from '../src/api/client';

test('register, dispatch, track movement, complete, and recover after browser reconnect', async ({ page, request, context }) => {
  const id = process.env.E2E_VEHICLE_ID ?? 'vehicle-01';
  let registered = false;
  await expect.poll(async () => {
    const response = await request.get('/api/console');
    if (!response.ok()) return false;
    const initial: Snapshot = await response.json();
    const vehicle = initial.vehicles.find(vehicle => vehicle.id === id);
    registered = vehicle !== undefined;
    return registered ? !!vehicle?.telemetry : initial.discovered_vehicle_ids.includes(id);
  }, { timeout: 20_000 }).toBe(true);

  await page.goto('/');
  await expect(page.getByRole('heading', { name: 'Fleet operations' })).toBeVisible();
  await expect(page.getByText('Live updates', { exact: true })).toBeVisible();
  const row = page.locator('.vehicle-row').filter({ has: page.getByText(id, { exact: true }) });
  if (!registered) {
    await page.getByRole('button', { name: 'Register a vehicle' }).click();
    const registration = page.getByRole('dialog', { name: 'Register vehicle' });
    await expect(registration).toBeVisible();
    await registration.getByRole('combobox', { name: 'Vehicle ID', exact: true }).fill(id);
    await registration.getByRole('button', { name: 'Register vehicle', exact: true }).click();
  }

  await expect(row).toBeVisible();
  await expect(page.getByRole('button', { name: new RegExp(`^Map vehicle ${id}`) })).toBeVisible();
  await row.click();
  const position = page.getByTestId('vehicle-position');
  await expect(position).toHaveText(/-?\d+\.\d+, -?\d+\.\d+/);
  const start = await position.innerText();
  const [latitude, longitude] = start.split(',').map(Number);

  await page.getByRole('button', { name: 'New delivery', exact: true }).click();
  const editor = page.getByRole('dialog');
  await editor.getByRole('textbox', { name: 'pickup latitude' }).fill(String(latitude - .001));
  await editor.getByRole('textbox', { name: 'pickup longitude' }).fill(String(longitude));
  await editor.getByRole('textbox', { name: 'destination latitude' }).fill(String(Math.min(latitude + .001, 89.99)));
  await editor.getByRole('textbox', { name: 'destination longitude' }).fill(String(longitude));
  await editor.getByRole('button', { name: 'Create delivery' }).click();
  const details = page.getByRole('region', { name: 'Delivery details' });
  await expect(details.getByRole('combobox', { name: 'Available vehicles' })).toHaveValue(id);
  await details.getByRole('button', { name: 'Assign delivery' }).click();

  await expect(page.getByRole('list', { name: 'Recent operational events' }).getByText('Command accepted', { exact: true }).first()).toBeVisible();
  const vehicleDetails = page.getByRole('region', { name: 'Vehicle details' });
  await expect(vehicleDetails.getByText('Pickup', { exact: true })).toBeVisible();
  await expect(position).not.toHaveText(start);
  await expect(vehicleDetails.getByText('Destination', { exact: true })).toBeVisible();
  const lifecycle = details.getByRole('group', { name: 'Command lifecycle' });
  await expect(lifecycle.getByText('Published', { exact: true })).toBeVisible();
  await expect(lifecycle.getByText('Completed', { exact: true })).toBeVisible({ timeout: 25_000 });

  await context.setOffline(true);
  await expect(page.getByText('Reconnecting', { exact: true })).toBeVisible();
  const created = await request.post('/api/deliveries', { data: { destination: { latitude, longitude } } });
  expect(created.ok()).toBeTruthy();
  const newID = (await created.json()).id.slice(0, 8).toUpperCase();
  await context.setOffline(false);
  await expect(page.getByText('Live updates', { exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: `Inspect delivery ${newID}` })).toBeVisible();
});

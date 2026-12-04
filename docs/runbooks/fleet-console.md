# Fleet Operations Console

## Docker Compose

Run `make up`, then open `http://127.0.0.1:18084`. Use **Register a vehicle** to register a detected simulator, then select it on the list or map. Create a delivery by entering coordinates or picking both locations on the map. Select a vehicle and use **Assign delivery** in the delivery details. The broker publication and execution fields update independently.

The default map is centred on London because the existing simulator starts there. The MapLibre style uses OpenFreeMap and displays the provider attribution. For a different region, change the simulator start coordinates and supply the corresponding style and centre in `runtime-config.js`. The local static default is available in `apps/fleet-web/public/runtime-config.js`. Choose an appropriate tile service before operating publicly. [OpenFreeMap quick start](https://openfreemap.org/quick_start/)

## kind

```sh
make kind-up
kubectl --kubeconfig .kind/kubeconfig -n eventstorm-fleet port-forward svc/fleet-web 28084:8080
```

Open `http://127.0.0.1:28084`. Set the public map style and region via the chart's `fleetWeb` values. Nginx serves the app and routes `/api/*` to Fleet API, including the SSE endpoint with buffering disabled. Database and broker endpoints stay internal. The fleet API's `/metrics` endpoint is available through its own Kubernetes Service for operators.

## Develop and test

Use Node 22.12 or newer with npm. For development, run the backend with `make up`, then:

```sh
cd apps/fleet-web
npm ci
npm run dev
```

Vite proxies `/api` to the Compose fleet API by default. Override `FLEET_API_URL` to use another local target. Run `npm run types` after editing the OpenAPI contract and keep the generated types with the corresponding code changes.

```sh
make web-test
cd apps/fleet-web && npx playwright install chromium
cd ../..
make web-e2e
```

The browser workflow uses the live default Compose endpoint. To point it at the kind port-forward, run `FLEET_WEB_URL=http://127.0.0.1:28084 E2E_VEHICLE_ID=vehicle-simulator-0 make web-e2e`. The selected simulator should be idle. The test registers it if necessary, runs a real assignment, checks acknowledgement and movement, and creates a delivery while the browser is offline to verify resynchronisation. These test deliveries remain in the chosen local stack.

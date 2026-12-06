.DEFAULT_GOAL := test

SQLC_VERSION := v1.31.1
MIGRATE_VERSION := v4.20.1
COMPOSE := docker compose --project-directory . --env-file .env -f deploy/compose/compose.yaml

.PHONY: test integration vet build generate generate-check tools dev-env up down logs demo migrate-up images kind-up kind-smoke kind-lint kind-down web-test web-e2e

test:
	go test ./...

integration:
	go test -tags=integration -count=1 -timeout=10m ./tests/integration

vet:
	go vet ./...

build:
	go build ./...

tools:
	go install github.com/sqlc-dev/sqlc/cmd/sqlc@$(SQLC_VERSION)
	go install -tags postgres github.com/golang-migrate/migrate/v4/cmd/migrate@$(MIGRATE_VERSION)
	# go install sigs.k8s.io/kind@v0.33.0
	# get helm: https://helm.sh/docs/intro/install

generate:
	sqlc generate

generate-check:
	sqlc diff

dev-env:
	sh scripts/dev-env.sh

up: dev-env
	$(COMPOSE) up --detach --build --wait --wait-timeout 60

down: dev-env
	$(COMPOSE) down

logs: dev-env
	$(COMPOSE) logs -f fleet-api vehicle-simulator mqtt-ingestor telemetry-processor fleet-web

demo: dev-env
	sh scripts/demo.sh

migrate-up: dev-env
	$(COMPOSE) run --rm migrate

images: dev-env
	$(COMPOSE) build fleet-api vehicle-simulator mqtt-ingestor telemetry-processor fleet-web

kind-up:
	sh scripts/kind-up.sh $(HELM_ARGS)

kind-smoke:
	sh scripts/kind-smoke.sh

kind-lint:
	helm lint deploy/helm/eventstorm
	helm template eventstorm deploy/helm/eventstorm --set networkPolicies.enabled=false >/dev/null

kind-down:
	kind delete cluster --name eventstorm --kubeconfig .kind/kubeconfig

web-test:
	cd apps/fleet-web && npm test && npm run build

web-e2e:
	cd apps/fleet-web && npm run e2e

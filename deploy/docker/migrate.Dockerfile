FROM migrate/migrate:v4.20.1
COPY apps/fleet-api/migrations/ /migrations/
COPY deploy/docker/migrate-entrypoint.sh /usr/local/bin/eventstorm-migrate
USER 65532:65532
ENTRYPOINT ["sh", "/usr/local/bin/eventstorm-migrate"]

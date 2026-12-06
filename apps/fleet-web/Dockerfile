FROM node:22.22.3-alpine AS build
WORKDIR /app
COPY apps/fleet-web/package.json apps/fleet-web/package-lock.json ./
RUN npm ci
COPY apps/fleet-web/ ./
RUN npm run build

FROM nginx:1.30.1-alpine
COPY --from=build /app/dist/ /usr/share/nginx/html/
COPY apps/fleet-web/nginx.conf /etc/nginx/eventstorm.conf.template
COPY apps/fleet-web/nginx-auth.conf /etc/nginx/eventstorm-auth.conf
COPY apps/fleet-web/nginx-identity.conf /etc/nginx/eventstorm-identity.conf
COPY apps/fleet-web/nginx-login.conf /etc/nginx/eventstorm-login.conf
COPY apps/fleet-web/nginx-entrypoint.sh /usr/local/bin/eventstorm-web
USER 101:101
EXPOSE 8080
STOPSIGNAL SIGQUIT
ENTRYPOINT ["sh", "/usr/local/bin/eventstorm-web"]

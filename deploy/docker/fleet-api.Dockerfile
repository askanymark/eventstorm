FROM golang:1.27.1-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY apps/ apps/
COPY contracts/ contracts/
COPY internal/ internal/
RUN CGO_ENABLED=0 go build -trimpath -o /out/fleet-api ./apps/fleet-api/cmd

FROM alpine:3.23.3
COPY --from=build /out/fleet-api /usr/local/bin/fleet-api
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/fleet-api"]

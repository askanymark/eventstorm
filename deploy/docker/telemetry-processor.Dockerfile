FROM golang:1.27.1-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY apps/ apps/
COPY contracts/ contracts/
COPY internal/ internal/
RUN CGO_ENABLED=0 go build -trimpath -o /out/telemetry-processor ./apps/telemetry-processor/cmd

FROM alpine:3.23.3
COPY --from=build /out/telemetry-processor /usr/local/bin/telemetry-processor
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/telemetry-processor"]

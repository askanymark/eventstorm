FROM golang:1.27.1-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY apps/ apps/
COPY contracts/ contracts/
COPY internal/ internal/
RUN CGO_ENABLED=0 go build -trimpath -o /out/mqtt-ingestor ./apps/mqtt-ingestor/cmd

FROM alpine:3.23.3
COPY --from=build /out/mqtt-ingestor /usr/local/bin/mqtt-ingestor
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/mqtt-ingestor"]

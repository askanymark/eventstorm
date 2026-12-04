FROM golang:1.27.1-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY apps/ apps/
COPY contracts/ contracts/
COPY internal/ internal/
RUN CGO_ENABLED=0 go build -trimpath -o /out/vehicle-simulator ./apps/vehicle-simulator/cmd

FROM alpine:3.23.3
COPY --from=build /out/vehicle-simulator /usr/local/bin/vehicle-simulator
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/vehicle-simulator"]

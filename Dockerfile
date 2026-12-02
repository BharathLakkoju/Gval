# syntax=docker/dockerfile:1
FROM golang:1.22-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/gval ./cmd/gval

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /
COPY --from=build /out/gval /gval
COPY testdata /testdata
USER nonroot:nonroot
EXPOSE 9090
ENTRYPOINT ["/gval"]
CMD ["serve", "-backend", "postgres", "-addr", ":9090", "-pprof", ""]

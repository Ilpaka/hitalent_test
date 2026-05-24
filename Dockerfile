FROM golang:1.26-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags="-s -w" \
    -o /out/api \
    ./cmd/api/

RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags="-s -w" \
    -o /out/migrate \
    ./cmd/migrate/

FROM gcr.io/distroless/static-debian12:nonroot AS final

COPY --from=builder /out/api /app/api
COPY --from=builder /out/migrate /app/migrate

USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/app/api"]

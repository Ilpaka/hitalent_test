FROM golang:1.26-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags="-s -w" \
    -o /out/api \
    ./cmd/api/

FROM gcr.io/distroless/static-debian12:nonroot AS final

COPY --from=builder /out/api /app/api

USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/app/api"]

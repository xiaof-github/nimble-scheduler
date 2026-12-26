FROM golang:1.24-bookworm AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /nimble-scheduler .

FROM scratch
COPY --from=builder /nimble-scheduler /nimble-scheduler
ENTRYPOINT ["/nimble-scheduler"]

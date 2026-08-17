# Stormbridge

Stormbridge is a pure Go emergency logistics coordination service inspired by
multi-agency flood response. It persists incidents, shelters, inventory,
reservations, convoy assignments, route observations, and audit events in an
atomically replaced JSON snapshot.

The repository contains an HTTP service and a command-line administration
client in the same binary.

```sh
go build -o stormbridge ./cmd/stormbridge
./stormbridge seed --db ./data/stormbridge.json
./stormbridge serve --db ./data/stormbridge.json --addr :8080
```

The service intentionally has no external network dependency and uses only the
Go standard library. `GOTOOLCHAIN=local` is supported for all commands.

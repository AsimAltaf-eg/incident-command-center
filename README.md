# Incident Command Center

A real-time Go service for coordinating operational incidents. It combines a
small REST API with resumable Server-Sent Events, bounded in-memory timelines,
slow-consumer protection, role-based access and an embedded browser dashboard.

## Run

Requirements: Go 1.24 or newer.

```bash
make check
make run
```

Open <http://localhost:8081>. The UI uses the local-only responder token.

Create an incident from the terminal:

```bash
curl -s -X POST http://localhost:8081/api/incidents \
  -H 'Authorization: Bearer demo-responder-token' \
  -H 'Content-Type: application/json' \
  -d '{"title":"Checkout latency","severity":"sev2"}'
```

Append an event using the returned incident ID:

```bash
curl -s -X POST http://localhost:8081/api/incidents/INCIDENT_ID/events \
  -H 'Authorization: Bearer demo-responder-token' \
  -H 'Content-Type: application/json' \
  -d '{"kind":"decision","author":"on-call","message":"Fail traffic over to region B"}'
```

An SSE client may reconnect with `Last-Event-ID`; retained events after that ID
are replayed before live delivery. Slow consumers are disconnected instead of
blocking incident writers.

## Production extensions

The domain and transport layers are separated so PostgreSQL or NATS can replace
the in-memory event store. Before internet exposure, use an identity provider,
TLS termination, durable persistence and per-user authorization.


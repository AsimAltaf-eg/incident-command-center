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


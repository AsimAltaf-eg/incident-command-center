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


# ShipGuard — deploy-freeze & release-window manager

Domain: DevOps / Platform | Stack: Go, chi, SQLite

Small service that enforces deploy freezes for teams: freeze windows, per-team overrides, CI hook that returns 403/200 for "can I deploy now?", audit log. One binary, one SQLite file.

## Progress

- [x] M1: scaffold (Go modules, chi), config + SQLite schema (freeze windows, teams, audit)
- [ ] M2: core API — create/list/end freeze windows, team overrides (store layer done: freeze window + override CRUD)
- [ ] M3: CI hook endpoint (`GET /check?team=` → 200/403 + reason), audit every call
- [ ] M4: recurrence rules (weekly freeze every Thu, holidays import CSV)
- [ ] M5: admin auth (single-token + API key per team)
- [ ] M6: CLI client (`shipguard check`, `shipguard freeze add`)
- [ ] M7: test suite green (httptest API tests, recurrence edge cases)
- [ ] M8: single-binary release script, README, LICENSE, tag v1.0.0

## Project description

ShipGuard is a single-binary service backed by one SQLite file. It manages deploy-freeze windows, lets teams request overrides, exposes a CI-friendly `GET /check?team=` gate (200 = clear, 403 = frozen + reason), and audits every call.

## Install

```bash
go build -o shipguard ./cmd/shipguard
```

## Usage

_TBD as milestones land._

## Dev

```bash
go test ./...
```

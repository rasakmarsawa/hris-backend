# API: Division

Base path: `/api/v1/divisions`

Table design: `docs/database/desain_tabel_division_v2.md` (append-only / immutable effective-dated).
View: `docs/database/dokumentasi_view_division_current.md` (`v_division_current`).

## POST /api/v1/divisions
Create division (append-only `INSERT`).

Request body:
```json
{
  "division_cd": "FIN01",
  "division_name": "Finance",
  "parent_division_id": 1,
  "valid_from": "2027-01-01T00:00:00Z",
  "created_by": "admin.user"
}
```
- `division_cd`: required, 1–5 uppercase alphanumeric chars (`^[A-Z0-9]{1,5}$`).
- `division_name`: required.
- `parent_division_id`: optional FK to an existing `division.division_id` (null for top-level).
- `valid_from`: optional ISO-8601 UTC timestamp; defaults to `NOW()`. Supports future-dated planning.
- `created_by`: required.
- Returns `409 Conflict` if an active version already exists.

## GET /api/v1/divisions
List active divisions (time-travel). Query: `as_of` (ISO-8601 UTC, default `NOW()`), `include_inactive` (boolean, default `false`), `search`, `page`, `limit`.

## GET /api/v1/divisions/{division_cd}
Get active division (latest `valid_from <= NOW()` via `v_division_current`).

## GET /api/v1/divisions/{division_cd}/history
Get division history (all versions, ordered `valid_from DESC`).

## PUT /api/v1/divisions/{division_cd}
Update division (append-only: insert new active version). `division_cd` comes from the URL path, not the body.

Request body:
```json
{
  "division_name": "Finance & Treasury",
  "parent_division_id": 2,
  "valid_from": "2027-02-01T00:00:00Z",
  "created_by": "admin.user"
}
```

## DELETE /api/v1/divisions/{division_cd}
Deactivate division (append-only: insert new inactive version via `v_division_current` lookup).

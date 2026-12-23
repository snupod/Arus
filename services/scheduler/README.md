# arus-scheduler

`arus-scheduler` is a small Go CLI that replaces the Node `ScheduleBeat` for
`AGENTFLOW` schedules. Every poll it reads due schedules from the shared Arus
SQLite database, calls the Arus HTTP prediction API, and writes the result back
to the database (`schedule_record` + `schedule_trigger_log`).

It is a pure-Go binary: SQLite is accessed through `modernc.org/sqlite` (no
cgo).

## Build

Requires Go 1.27+.

```powershell
cd services/scheduler
go build -o arus-scheduler.exe .
```

## Usage

```text
arus-scheduler [flags]
```

| Flag | Environment variable | Default | Description |
| --- | --- | --- | --- |
| `--db` | `ARUS_DATABASE_PATH` | `%USERPROFILE%\.arus\database.sqlite` | Path to the shared Arus SQLite database. |
| `--api-url` | `ARUS_API_URL` | `http://127.0.0.1:3000` | Base URL of the Arus API. |
| `--api-key` | `ARUS_API_KEY` | *(empty)* | Token sent as `Authorization: Bearer <key>`. Omitted when empty. |
| `--interval` | `ARUS_SCHEDULER_INTERVAL` | `30s` | Poll interval (Go duration, e.g. `30s`, `1m`). |
| `--once` | – | `false` | Run a single scan and exit (useful for cron and tests). |
| `--dry-run` | – | `false` | Log due schedules without triggering them or updating anything. |
| `--source` | – | `sqlite` | Schedule source: `sqlite` or `json`. |
| `--file` | – | `schedules.json` | JSON schedule file when `--source json`. |
| `--concurrency` | – | `4` | Maximum number of concurrent triggers. |

Flag values take precedence over environment variables.

Examples:

```powershell
# Run continuously against the default database and API
.\arus-scheduler.exe --api-key $env:ARUS_API_KEY

# One scan in dry-run mode, printing what would fire
.\arus-scheduler.exe --once --dry-run

# Use the JSON source instead of SQLite
.\arus-scheduler.exe --source json --file .\schedules.json --once
```

## Behavior

Each scan:

1. Selects enabled `schedule_record` rows with `triggerType = 'AGENTFLOW'`.
2. Skips rows whose `endDate` is in the past, and rows whose `nextRunAt` is in
   the future.
3. If `nextRunAt` is `NULL`, computes it from `lastRunAt` (or now, when there is
   no `lastRunAt`) in the schedule's timezone. If the computed time is still in
   the future it is persisted and the row is skipped; otherwise the row is due.
4. Triggers every due row with bounded concurrency (default 4).
5. Persists the outcome.

Invalid cron expressions or unknown timezones are logged once and skipped;
they never trigger and never spin.

### Trigger request

```http
POST {api-url}/api/v1/prediction/{targetId}
Authorization: Bearer {api-key}
X-Request-From: internal
Content-Type: application/json

{"question": "{defaultInput, or a single space when empty}"}
```

Each request has a 120 second timeout.

### Result handling

* **Success (HTTP 2xx):** `schedule_record.lastRunAt = fire time`,
  `schedule_record.nextRunAt = next cron occurrence`, and a
  `schedule_trigger_log` row with `status = 'SUCCEEDED'` is inserted.
* **Failure (network error or non-2xx):** a `schedule_trigger_log` row with
  `status = 'FAILED'` and the error text is inserted, and `nextRunAt` is still
  advanced to the next occurrence (so a broken target cannot cause a hot loop).
  `lastRunAt` is left unchanged.
* The schedule update and the log insert happen in one SQLite transaction.

## Schema expectations

The database must already exist (the scheduler never creates it). Only these
two tables are read/written:

`schedule_record` (used columns): `id`, `triggerType`, `targetId`, `nodeId`,
`cronExpression`, `timezone`, `enabled`, `scheduleInputMode`, `defaultInput`,
`defaultForm`, `lastRunAt`, `nextRunAt`, `endDate`, `workspaceId`,
`createdDate`, `updatedDate`.

`schedule_trigger_log` (inserted columns): `id`, `scheduleRecordId`,
`triggerType`, `targetId`, `executionId` (NULL), `status`, `error`,
`elapsedTimeMs`, `scheduledAt`, `workspaceId`, `createdDate`.

Datetime values are written as `YYYY-MM-DD HH:mm:ss.SSS` in UTC, the format
TypeORM's SQLite driver uses. On read, that format, RFC 3339, `YYYY-MM-DD
HH:mm:ss`, date-only strings, and epoch seconds/milliseconds are accepted.

## Cron support

Both classic 5-field and extended 6-field expressions are supported:

```text
5 fields:  minute hour day-of-month month day-of-week
6 fields:  second minute hour day-of-month month day-of-week
```

Per field: `*`, single values (`5`), ranges (`1-5`), lists (`1,3,5`) and steps
(`*/15`, `0/10`, `10-30/5`). Day-of-week accepts `0-7`, where both `0` and `7`
mean Sunday. Names (`MON`, `JAN`) and `L`/`W`/`#` tokens are not supported.

Semantics notes:

* Day-of-month **and** day-of-week must both match when both are restricted,
  mirroring the existing Arus server `computeNextRunAt`.
* Occurrences are evaluated on the wall clock of the schedule's IANA timezone
  (`time.LoadLocation`; IANA data is embedded in the binary).
* During DST transitions, nonexistent times are skipped and a repeated hour is
  fired at most once.
* The search horizon for a next occurrence is 5 years (covers leap day).

## JSON source (fallback)

`--source json --file schedules.json` reads schedules from a JSON array
instead of SQLite. It is intended for tests, dry runs, and environments where
the SQLite driver cannot be fetched from the module proxy.

```json
[
  {
    "id": "sched-1",
    "triggerType": "AGENTFLOW",
    "targetId": "flow-id",
    "cronExpression": "*/5 * * * *",
    "timezone": "America/New_York",
    "enabled": true,
    "scheduleInputMode": "text",
    "defaultInput": "hello",
    "lastRunAt": null,
    "nextRunAt": "2026-06-01T12:00:00Z",
    "workspaceId": "workspace-1"
  }
]
```

`enabled` defaults to `true` when omitted; `timezone` defaults to `UTC`.
Timestamp fields accept RFC 3339 strings or epoch seconds/milliseconds.

Limitations versus SQLite mode: updates are written back to the JSON file
(unknown fields are dropped), trigger logs are appended to
`schedules.json.trigger-log.jsonl` instead of `schedule_trigger_log`, and the
Arus server cannot see these schedules. Use SQLite mode in production.

## Logging and shutdown

Logs are single-line JSON (`slog`). On `SIGINT`/`SIGTERM` the polling loop
stops, no new triggers start, and in-flight triggers are allowed to finish
(each is bounded by the 120 second HTTP timeout).

## Tests

```powershell
gofmt -w .
go build ./...
go vet ./...
go test -count=1 ./...
```

The test suite covers cron parsing and next-occurrence computation (including
timezones and DST), timestamp parsing, due selection, bounded concurrency,
successful and failed triggers against an `httptest` server using a temporary
SQLite database created by the driver, dry-run behavior, and the JSON source.

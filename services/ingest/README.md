# arus-ingest (Go)

`arus-ingest` is a small CLI worker that watches a local folder and ingests
documents into a running Arus server through its HTTP API. It is stdlib-only,
so it builds offline.

It scans the folder recursively on an interval, uploads every regular file it
has not seen before, and records successful uploads in a local state file so
files are never uploaded twice. Failed uploads are retried on later scans with a
bounded attempt count.

```bash
go build -o arus-ingest .
```

## Usage

Required settings can come from flags or environment variables:

```bash
export ARUS_INGEST_DIR=/data/documents
export ARUS_API_KEY=your_api_key
export ARUS_DOCUMENT_STORE_ID=0f3c...

./arus-ingest
# or, with flags
./arus-ingest --dir /data/documents --api-key your_api_key --store-id 0f3c...
```

Flags override environment variables when set.

| Flag | Env | Default | Meaning |
| --- | --- | --- | --- |
| `-dir` | `ARUS_INGEST_DIR` | – (required) | Folder scanned recursively for documents |
| `-api-url` | `ARUS_API_URL` | `http://127.0.0.1:3000` | Arus server base URL |
| `-api-key` | `ARUS_API_KEY` | – (required) | API key, sent as `Authorization: Bearer <key>` |
| `-store-id` | `ARUS_DOCUMENT_STORE_ID` | – (required) | Target document store id |
| `-interval` | `ARUS_INGEST_INTERVAL` | `10s` | Scan interval (`10s`, `1m`, ...) |
| `-state` | `ARUS_INGEST_STATE` | `.arus-ingest-state.json` | State file path |
| `-metrics-addr` | `ARUS_INGEST_METRICS_ADDR` | – (disabled) | Address for the Prometheus `/metrics` endpoint, e.g. `:9091` |
| `-doc-id` | `ARUS_INGEST_DOC_ID` | – | Existing loader id whose configuration is reused |
| `-loader` | `ARUS_INGEST_LOADER` | `textFile` | Loader component name for stores without loaders |
| `-loader-config` | `ARUS_INGEST_LOADER_CONFIG` | `{}` | JSON object merged into the loader configuration |
| `-splitter` | `ARUS_INGEST_SPLITTER` | `recursiveCharacterTextSplitter` with `chunkSize` 1000 / `chunkOverlap` 200 | JSON text splitter configuration |
| `-vector-store` | `ARUS_INGEST_VECTOR_STORE` | store's config | JSON vector store configuration |
| `-embedding` | `ARUS_INGEST_EMBEDDING` | store's config | JSON embedding configuration |
| `-record-manager` | `ARUS_INGEST_RECORD_MANAGER` | store's config | JSON record manager configuration |
| `-loader-name` | `ARUS_INGEST_LOADER_NAME` | – | Optional display name for created loaders |
| `-metadata` | `ARUS_INGEST_METADATA` | `{}` | JSON metadata added to every chunk |
| `-replace-existing` | `ARUS_INGEST_REPLACE_EXISTING` | `false` | Replace the document referenced by `-doc-id` |
| `-max-attempts` | `ARUS_INGEST_MAX_ATTEMPTS` | `5` | Upload attempts before a file is given up |
| `-timeout` | `ARUS_INGEST_TIMEOUT` | `5m` | HTTP timeout for a single upload |
| `-once` | `ARUS_INGEST_ONCE` | `false` | Scan once and exit |
| `-verbose` | `ARUS_INGEST_VERBOSE` | `false` | Debug logging |
| `-version` | – | – | Print the version and exit |

Logs are structured one-line records on stderr, for example:

```
time=2026-01-02T03:04:05.000Z level=INFO msg=uploaded file=D:\docs\a.pdf size=8123 doc_id=... attempts=1
```

## Which loader configuration is used?

The worker decides once per run (and retries if the server is not reachable
yet):

1. If `-doc-id` is set, that loader's configuration is reused.
2. Otherwise the document store is fetched with
   `GET /api/v1/document-store/store/:id`. If it already has a loader, the first
   one's configuration is reused.
3. If the store has no loaders, a configuration is assembled from `-loader`,
   `-loader-config`, `-splitter` and the store's vector store, embedding and
   record manager settings (overridable with `-vector-store`, `-embedding` and
   `-record-manager`).

Reusing a configuration sends its `docId` without `replaceExisting`, so the
server creates a new loader for the uploaded file with the same settings
instead of overwriting the existing document.

## Endpoint used

Every upload is a single multipart request:

```
POST {ARUS_API_URL}/api/v1/document-store/upsert/{storeId}
Authorization: Bearer <api key>
```

This is the document store upsert route from
`packages/server/src/routes/documentstore/index.ts`
(`getMulterStorage().array('files')`).

Multipart fields sent:

| Field | Sent when | Value |
| --- | --- | --- |
| `files` | always | The document, one file part named `files` |
| `docId` | reusing a loader | Existing loader id |
| `loaderName` | `-loader-name` set | Display name |
| `loader` | building a new config | JSON `{"name":"<loader>","config":{...}}` |
| `splitter` | building a new config | JSON splitter configuration |
| `vectorStore` | building a new config | JSON vector store configuration |
| `embedding` | building a new config | JSON embedding configuration |
| `recordManager` | available | JSON record manager configuration |
| `metadata` | always | JSON metadata (`{}` by default) |
| `replaceExisting` | always | `true` or `false` |
| `createNewDocStore` | always | `false` |

The file part's `Content-Type` is derived from the file extension using the
same MIME/extension pairs the server validates against (for example `.pdf` →
`application/pdf`, `.txt` → `text/plain`, `.docx` → the Word MIME type). Files
with an extension the server does not accept are rejected locally and never
uploaded. See `mimeByExt` in `uploader.go` for the full list.

## Metrics

Set `-metrics-addr` (or `ARUS_INGEST_METRICS_ADDR`) to expose a Prometheus
endpoint, for example:

```bash
./arus-ingest --metrics-addr :9091 --dir /data/documents ...
curl http://127.0.0.1:9091/metrics
```

The endpoint is disabled when the address is empty (the default). It serves
`GET /metrics` in the Prometheus text exposition format and is shut down
gracefully together with the worker.

| Metric | Type | Meaning |
| --- | --- | --- |
| `arus_ingest_files_seen_total` | counter | Files processed by the scan loop |
| `arus_ingest_files_uploaded_total` | counter | Files uploaded successfully |
| `arus_ingest_files_failed_total` | counter | Upload attempts that failed |
| `arus_ingest_files_skipped_total` | counter | Files skipped because they were already done or out of attempts |
| `arus_ingest_upload_duration_seconds_sum` | summary | Total duration of successful uploads, in seconds |
| `arus_ingest_upload_duration_seconds_count` | summary | Number of successful uploads measured |

## State file

The state file is JSON and maps a file version (absolute path + size + mtime)
to its upload record:

```json
{
  "version": 1,
  "files": {
    "D:\\docs\\a.pdf|8123|1735800000000000000": {
      "path": "D:\\docs\\a.pdf",
      "size": 8123,
      "mtime_nanos": 1735800000000000000,
      "done": true,
      "attempts": 1,
      "doc_id": "6f1c...",
      "uploaded_at": "2026-01-02T03:04:05Z"
    }
  }
}
```

- Writes are atomic: a temp file in the same directory is written, synced and
  renamed over the state file.
- Editing a file changes its size/mtime, so it becomes a new entry and is
  ingested again; the superseded entry is pruned on the next scan.
- A record with `"done": false` is a pending retry (`attempts` counts failed
  attempts). Once `attempts` reaches `-max-attempts` the file is skipped.
  Delete its entry (or the file) to retry.
- Run one worker per state file. Deleting the state file makes the worker
  re-upload everything in the folder.

## Retry policy

- Network errors, `429`, `5xx` and most other responses are retried on later
  scans until `-max-attempts` is reached.
- `400`, `404`, `413`, `415`, `422` and local validation errors (unsupported
  extension) are treated as permanent and stop immediately.
- An upload interrupted by `SIGINT`/`SIGTERM` does not consume an attempt; the
  file is retried on the next run.

## Shutdown

`SIGINT` / `SIGTERM` cancel the current upload and stop the loop. The
interrupted file is not marked done, so it is retried on the next start. The
metrics server, when enabled, is shut down gracefully together with the worker.

## Limitations

- Symlinks and other non-regular files are ignored.
- Files are expected to match the loader type of the configuration being
  reused (for example PDFs when the store's loader is `pdfFile`).
- Uploads are processed one at a time.

## Tests

```bash
gofmt -w .
go build ./...
go vet ./...
go test -count=1 ./...
```

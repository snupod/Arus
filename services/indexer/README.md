# arus-index (Rust)

Flat vector index with brute-force cosine search, an optional text corpus,
BM25 text search and hybrid Reciprocal Rank Fusion (RRF) retrieval for the
Arus retrieval core. No external crates: builds offline.

```bash
cargo build --release
```

## Input formats

Vector records, one per line, comma separated: `<id>,<v1>,<v2>,...`

```text
doc-1,0.12,0.98,0.31
doc-2,0.77,0.10,0.55
```

Optional text corpus (TSV), one text per line: `<id>` TAB `<text>`

```text
doc-1	rust ownership and borrowing
doc-2	cooking pasta with tomato sauce
```

Only texts whose id appears in the vector records are stored, one text per id.

## Build index

```bash
arus-index build --input records.csv --output index.arus
arus-index build --input records.csv --texts texts.tsv --output index.arus
```

## Vector query (cosine)

```bash
arus-index query --index index.arus --vector "0.1,0.9,0.3" --top 5
```

Output: `<cosine score>\t<id>` per line, sorted descending.

## Text search (BM25)

```bash
arus-index search --index index.arus --text "rust memory safety" --top 5
```

BM25 with `k1 = 1.5`, `b = 0.75` over the stored texts, using simple
lowercase whitespace/punctuation tokenization. Output: `<bm25 score>\t<id>`,
sorted descending. The command fails with a clear error when the index has no
text corpus (build it with `--texts`).

## Hybrid search (RRF)

```bash
arus-index hybrid --index index.arus --vector "0.1,0.9,0.3" --text "rust memory safety" --top 5 --rrf-k 60
```

Ranks by cosine and by BM25, then fuses both rankings with Reciprocal Rank
Fusion: `score = sum(1 / (k + rank))` over the lists a document appears in
(rank starts at 1, `k` defaults to 60). Output: `<rrf score>\t<id>`, top-k.

## HTTP server

`serve` loads an existing index once and keeps it in memory, then answers JSON
requests over HTTP/1.1. This lets the Node server call the indexer as a
service instead of spawning the CLI for every query.

```bash
arus-index serve --index index.arus
arus-index serve --index index.arus --addr 127.0.0.1:7700
```

`--addr` defaults to `127.0.0.1:7700`. Requests and responses use
`Content-Type: application/json`.

### Endpoints

| Method | Path       | Request body                                                    | Response                          |
| ------ | ---------- | --------------------------------------------------------------- | --------------------------------- |
| GET    | `/healthz` | -                                                               | `{"status":"ok"}`                 |
| POST   | `/query`   | `{"vector":[0.1,0.2],"top":5}`                                   | `[{"id":"doc-1","score":0.9},...]` |
| POST   | `/search`  | `{"text":"rust memory","top":5}`                                 | `[{"id":"doc-1","score":1.2},...]` |
| POST   | `/hybrid`  | `{"vector":[0.1,0.2],"text":"rust memory","top":5,"rrf_k":60}`   | `[{"id":"doc-1","score":0.03},...]` |

`top` defaults to 5 and `rrf_k` defaults to 60. `/search` and `/hybrid` return
`400` with `{"error": "..."}` when the index has no text corpus (rebuild it
with `--texts`).

```bash
curl http://127.0.0.1:7700/healthz
curl -X POST http://127.0.0.1:7700/query -d '{"vector":[0.1,0.2],"top":5}'
curl -X POST http://127.0.0.1:7700/search -d '{"text":"rust memory","top":5}'
curl -X POST http://127.0.0.1:7700/hybrid -d '{"vector":[0.1,0.2],"text":"rust memory","top":5,"rrf_k":60}'
```

Errors: unknown path -> `404`, wrong method -> `405`, malformed JSON or invalid
fields -> `400`, request body over 1 MiB -> `413`. Every error response body is
`{"error": "..."}`.

### Limitations

- No TLS and no authentication: bind to localhost (`127.0.0.1`). Put a reverse
  proxy in front if the service must be reachable from other machines.
- Thread-per-connection, no async runtime: each connection handles exactly one
  request and is then closed (`Connection: close`).
- Request bodies are capped at 1 MiB and chunked transfer encoding is not
  supported; send `Content-Length`.
- Graceful shutdown on Ctrl-C is not implemented: stop the process to stop the
  server.

## Chunking (markdown-aware)

```bash
arus-index chunk --input guide.md --max-tokens 400 --overlap-tokens 40
```

Splits a document recursively on semantic boundaries (headings, blank lines,
lines, sentences, words), keeps fenced code blocks intact, and carries
`overlap-tokens` of context from the previous chunk. Output:
`chunk-NNNN` TAB `<text>` per line, with newlines escaped as `\n`.

## MMR diversification

```bash
arus-index mmr --index index.arus --vector "0.1,0.9,0.3" --top 5 --lambda 0.5 --candidates 20
```

Re-ranks the top `candidates` by cosine and selects `top` results with Maximal
Marginal Relevance: `lambda * relevance - (1 - lambda) * max_similarity_to_selected`.
`lambda` = 1 is pure relevance; lower values favor diversity. Output:
`<cosine score>` TAB `<id>` in MMR-selected order.

## Token counting

```bash
arus-index tokens --input notes.txt
arus-index tokens --input notes.txt --vocab vocab.json --merges merges.txt
```

With a GPT-2 style `vocab.json` + `merges.txt` pair it runs real BPE
tokenization; without them it falls back to a fast character/word estimate.

## Index file format

All integers are little-endian.

### ARUSIDX1

`ARUSIDX1` (8-byte magic) | `dim` u32 | `count` u32 | per record:
`id_len` u32, id UTF-8, `dim` x f32.

### ARUSIDX2

Same header and vector records as ARUSIDX1, followed by the text corpus:
`text_count` u32 | per text: `id_len` u32, id UTF-8, `text_len` u32, text UTF-8.

ARUSIDX1 files keep loading fine; they simply have an empty text corpus.

## Tests

```bash
cargo test
```

## Next steps

See `docs/ROADMAP.md`: tokenizer, reranker, then integration into the
Node server via napi-rs, gRPC or the HTTP `serve` mode.

# services

Layanan native Arus yang ditulis di luar TypeScript. Lihat [../docs/ROADMAP.md](../docs/ROADMAP.md)
untuk pembagian peran tiap bahasa.

- `gateway/` - Go. Reverse proxy di depan server Node, dengan rate limiting per-IP,
  metrik Prometheus (`/metrics`) dan graceful shutdown.
- `ingest/` - Go. Worker ingestion: memantau folder dokumen dan mengunggah file baru
  ke document store Arus lewat HTTP API (state file, retry, graceful shutdown).
- `scheduler/` - Go. Scheduler workflow: membaca `schedule_record` dari SQLite,
  menghitung cron (5/6 field, timezone), men-trigger API prediction, mencatat
  `schedule_trigger_log`.
- `indexer/` - Rust. Inti retrieval: index vektor flat + cosine top-k, korpus teks,
  BM25, fusi hybrid RRF, chunker teks markdown-aware, dan tokenizer BPE.

Semuanya sengaja ditulis dengan stdlib saja (tanpa dependency eksternal) agar bisa
di-build offline dan mudah diaudit. Jalankan `go build` / `cargo build` di folder
masing-masing untuk memverifikasi.

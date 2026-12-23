# Roadmap Arus

## Arah produk (2026)

Arus diposisikan sebagai **mesin di balik layanan micro-SaaS "Admin WhatsApp / CS AI"**
untuk UMKM (Rp100 ribu - Rp1 juta per bulan), bukan sekadar builder generik.
Klien akhir tidak melihat antarmuka Arus; mereka memakai dashboard sederhana
(scan QR WhatsApp, upload dokumen toko, riwayat chat, kuota).

| Paket | Isi inti |
| --- | --- |
| Starter (~Rp149k/bln) | FAQ & info produk otomatis dari PDF/teks, kuota pesan |
| Pro (~Rp399k/bln) | Cek stok/katalog, rekap pesanan ke Google Sheets, handover admin manusia |
| Bisnis (~Rp750k-990k/bln) | Multi-nomor WhatsApp, analitik, webhook, top-up add-on |

Arsitektur hemat biaya: satu instance Arus per klaster, isolasi tenant lewat
namespace/metadata filter di vector store (Qdrant/pgvector), model AI kelas
cepat/hemat (Flash/Lite/Mini), kontrol margin lewat kuota balasan + top-up.

## Prinsip

1. **Strangler pattern** - aplikasi Node/React tetap berjalan; bagian yang mahal
   diganti satu per satu di belakang kontrak API yang sama. Tidak ada "rewrite
   total" yang menghentikan produk selama berbulan-bulan.
2. **Ukur dulu, pindah bahasa kemudian** - migrasi ke Go/Rust hanya untuk jalur
   yang terbukti lambat lewat profiling. Menulis ulang kode yang bukan bottleneck
   hanya menambah risiko, bukan kecepatan.
3. **UI tetap React** - nilai utama ada di eksekusi pipeline, retrieval, dan
   orkestrasi; UI tidak perlu ditulis ulang.
4. **Atribusi tetap** - Apache 2.0 + notice Flowise di `LICENSE.md` dipertahankan.

## Pembagian bahasa

| Lapisan | Bahasa | Alasan |
| --- | --- | --- |
| UI | TypeScript/React | ekosistem canvas, iterasi cepat |
| API server & kompatibilitas node | Node/TypeScript | sudah ada, ribuan integrasi LangChain |
| Gateway, worker, scheduler, ingestion | **Go** | konkurensi, deploy mudah, memori rendah |
| Retrieval, chunking, tokenizer, reranker | **Rust** | CPU-bound, butuh latensi & memori minimal |

## Fase 0 - Rebranding (selesai 2026-12-23)

- Identitas paket, import, env var (`ARUS_*`), path data (`~/.arus`), bin `arus`,
  docker, string UI, aset gambar diganti ke Arus.
- `LICENSE.md` dan lockfile tidak disentuh (lisensi wajib; lockfile diregenerasi).

## Fase 1 - Baseline & audit

- [x] Pasang `pnpm`, jalankan `pnpm install` dan `pnpm build` sampai hijau (6/6 paket, 2026-12-23).
- [x] Jalankan test suite (`pnpm test`) dan catat coverage.
      Hasil 2026-12-23: 5/5 paket hijau (arus-ui 65 test, arus-components 910,
      @arus/agentflow 1255, arus & @arus/observe lolos). Ditemukan & diperbaiki bug
      cross-platform di `components/src/validator.ts`: path absolut Windows ditolak
      di semua platform, termasuk path sah di dalam `~/.arus` milik Windows itu sendiri.
      Persentase coverage numerik belum diukur (`pnpm test:coverage`).
- [ ] Profiling endpoint berat: document store, prediction/chatflow, vector upsert.
- [ ] Inventaris fitur: tandai halaman/node/integrasi yang tidak terpakai atau
      tidak terawat -> daftar kandidat penghapusan (keputusan di pemilik produk).
- [x] **P0 legal - hapus kode enterprise komersial**: seluruh direktori
      `packages/server/src/enterprise` dihapus, auth diganti implementasi
      clean-room (`core/auth.ts`, `core/access.ts`, `core/identity.ts`,
      `core/tenant.ts`), UI enterprise dipangkas. Terverifikasi: 0 error tsc,
      server start + migrasi DB + login/JWT/logout berjalan (2026-12-23).
      Atribusi Apache 2.0 tetap di `LICENSE.md`.
- [x] Kompatibilitas Node 26: patch `pnpm` untuk `buffer-equal-constant-time`
      (`SlowBuffer` dihapus di Node baru) di `patches/`.

## Fase 2 - Go untuk API & orkestrasi

- [x] `services/gateway` - reverse proxy + health check (scaffold awal).
- [x] Rate limiting per-IP token bucket di gateway (env `ARUS_RATE_LIMIT_RPS`/`ARUS_RATE_LIMIT_BURST`, 429 + `Retry-After`).
- [x] Metrik Prometheus dari gateway (`/metrics`) + graceful shutdown + test Go (terverifikasi).
- [ ] Worker antrean untuk ingestion dokumen (menggantikan worker Node bertahap).
      Awal: `services/ingest` (Go, watcher folder -> API document store, terverifikasi).
- [ ] Scheduler trigger workflow (cron/webhook/queue) untuk menyaingi n8n.
      Awal: `services/scheduler` (Go) - poll `schedule_record` SQLite, trigger prediction API,
      parser cron 5/6-field + timezone, update `nextRunAt` + log trigger. Terverifikasi
      build/vet/test. Webhook/queue trigger belum.
- [x] Metrik Prometheus dari gateway dan ingest worker (worker antrean Node belum diganti).

## Fase 3 - Rust untuk inti RAG

- [x] `services/indexer` - index vektor in-memory + cosine top-k (scaffold awal).
- [x] BM25 text search + hybrid RRF fusion di `services/indexer` (unit test Rust, terverifikasi).
- [x] Chunker teks markdown-aware dengan overlap di `services/indexer` (unit test Rust, terverifikasi).
- [x] Tokenizer BPE di `services/indexer` (vocab/merges GPT-2 style, parser JSON stdlib, unit test Rust, terverifikasi).
- [ ] Reranker (glue ke cross-encoder ONNX).
- [ ] Ekspos ke server Node via napi-rs (FFI) atau gRPC, terintegrasi ke
      `documentstore`. Awal: klien `services/native-index` di server (spawn binary,
      parsing output, fallback aman) + 8 unit test; mode HTTP `arus-index serve`
      (/healthz, /query, /search, /hybrid, 23 test Rust) sudah ada. Klien Node ke
      endpoint serve belum tersambung.
- [ ] Benchmark sebelum/sesudah (latensi query, memori, waktu ingest).
      Awal: `arus-index bench` (Rust) - micro-benchmark cosine top-k, contoh 20k vektor x 128 dim: avg 4.3 ms, p95 5.5 ms.
      Benchmark end-to-end server (sebelum/sesudah integrasi) belum.

## Fase 4 - Fitur kompetitif

Setara n8n (otomasi workflow):

- [ ] Trigger: cron, webhook, queue/event, polling.
- [ ] Retry policy, error workflow, human-in-the-loop approval.
- [ ] Versioning workflow + rollback.
- [ ] Credential terpusat + audit log.

Setara ekosistem RAG Hermes Agent (Nous Research) dan platform RAG modern:

- [ ] Hybrid search: BM25 + dense + sparse, digabung Reciprocal Rank Fusion.
      Sebagian selesai: BM25 + dense + RRF + MMR diversification di `services/indexer`
      (24 test Rust). Sparse retrieval & integrasi ke jalur chatflow belum.
- [ ] Parent-document retrieval (embed chunk kecil, kembalikan parent section/page).
- [ ] Cross-encoder reranking (lokal ONNX atau API).
- [ ] Query expansion (parafrase + HyDE) dengan RRF lintas varian.
- [ ] Contextual retrieval saat indexing (ringkasan konteks per chunk).
- [ ] CRAG-lite: kritik hasil retrieval + retry otomatis.
- [ ] Embedding lokal (mis. EmbeddingGemma ONNX) selain provider API.
- [ ] Penyimpanan lokal SQLite FTS5 + sqlite-vec sebagai backend default.
- [ ] Sitasi/grounding jawaban per sumber.
- [ ] Pencarian multimodal (gambar/audio) bertahap.
- [ ] Evaluasi otomatis (faithfulness, relevancy).
- [ ] Guardrails & redaksi PII.
- [ ] Observability per query (trace, token, biaya).
- [ ] Multi-tenant workspace.

Platform SaaS (Admin WhatsApp / CS AI):

- [ ] Channel WhatsApp: QR scan, session manager, webhook inbound/outbound.
      Awal: `whatsapp` service + route di server (verifikasi webhook Meta + signature,
      terima pesan teks/media, kirim via Graph API, routing ke chatflow per kontak
      `wa-<nomor>`, auto-reply opsional, log status pengiriman) + 27 unit test.
      Dashboard & QR scan belum.
- [ ] Isolasi tenant via namespace/metadata filter di vector store.
      Awal: tenant WhatsApp (`whatsapp_tenant`: nomor WA -> chatflow + kuota sendiri,
      CRUD di `/api/v1/whatsapp/tenants`, routing webhook per tenant, terverifikasi
      runtime + 21 unit test). Isolasi namespace vector store per tenant belum.
- [ ] Dashboard klien: upload dokumen toko, riwayat chat, status kuota.
      Awal: halaman admin WhatsApp di UI Arus (`/whatsapp`: CRUD tenant, log pesan,
      kartu kuota) + build UI terverifikasi. Dashboard klien terpisah belum.
- [ ] Kuota pesan bulanan, top-up add-on, dan paket harga (Starter/Pro/Bisnis).
      Awal: enforcement kuota (`ARUS_WHATSAPP_MONTHLY_QUOTA`) + log pesan
      (`whatsapp_message_log`, migrasi 4 database) + endpoint top-up
      (`POST /tenants/:id/topup`) + 28 unit test + E2E API (`scripts/e2e-whatsapp.ps1`,
      semua langkah lolos). Payment gateway & billing paket belum.
- [ ] Handover otomatis ke admin manusia.
      Awal: state kontak per chatflow (`whatsapp_contact_state`, migrasi 4 DB,
      API GET/PUT `/api/v1/whatsapp/contacts/:contact/state`, bot berhenti membalas
      saat mode `human`, pesan masuk ikut tercatat, terverifikasi runtime + 25 test),
      toggle handover di UI WhatsApp (build terverifikasi).
      Deteksi balasan admin dari WhatsApp belum.
- [ ] Rekap pesanan ke Google Sheets.

## Fase 5 - Pembersihan

- [ ] Hapus integrasi mati, node duplikat, dan flag eksperimen yang sudah usang.
- [ ] Konsolidasi dependensi yang bertumpuk (lihat `overrides` di package.json).

## Metrik keberhasilan

- p95 latensi retrieval dan waktu ingest dokumen.
- Memori RSS proses server dan worker.
- Waktu `pnpm build` dan ukuran bundle UI.
- Jumlah node/integrasi aktif vs yang dihapus.

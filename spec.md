# Video Upload & HLS Streaming Service — Technical Specification

## Overview

A distributed video processing and streaming platform built in Go. Users upload raw video files which are asynchronously transcoded into adaptive bitrate HLS streams and served back via a dedicated streaming endpoint.

---

## Architecture

```
┌─────────────────┐     ┌──────────────────────┐     ┌─────────────────────┐
│  Upload Service  │────▶│  RabbitMQ (MQ)        │────▶│   Worker Service     │
│  :8080           │     │  transcode_queue      │     │   (N instances)      │
│                  │     └──────────────────────┘     │   FFmpeg transcode   │
│  - Accept video  │                                   │   Store segments     │
│  - Save raw file │                                   │   Update status      │
│  - Publish job   │                                   └──────────┬──────────┘
│  - Return {id}   │                                              │
└─────────────────┘                                              │
                                                                  ▼
┌─────────────────┐     ┌──────────────────────┐     ┌─────────────────────┐
│  Stream Service  │────▶│  Redis               │     │  Shared Storage     │
│  :8081           │     │  job status store    │     │  Mounted at /storage│
│                  │     └──────────────────────┘     │  master.m3u8        │
│  - Serve .m3u8   │                                   │  360p/ 720p/ 1080p/ │
│  - Serve .ts     │◀────────────────────────────────▶│  index.m3u8 + *.ts  │
└─────────────────┘                                   └─────────────────────┘
```

---

## Tech Stack

| Component        | Technology               | Purpose                                 |
|------------------|--------------------------|-----------------------------------------|
| Language         | Go 1.22+                 | All services                            |
| HTTP Framework   | `gin-gonic/gin`          | REST API routing                        |
| Transcoding      | FFmpeg + `u2takey/ffmpeg-go` | Video processing & HLS segment generation |
| Message Queue    | RabbitMQ + `amqp091-go`  | Async job queue for transcoding         |
| Status Store     | Redis + `go-redis/redis` | Job status tracking                     |
| Storage          | Strategy-pattern adapter layer with local filesystem and S3 implementations | Segment and raw video storage  |
| ID Generation    | `google/uuid`            | Unique video identifiers                |
| Config           | `spf13/viper`            | Environment-based configuration         |
| Logging          | `uber-go/zap`            | Structured logging                      |
| Containerization | Docker + Docker Compose  | Local dev and deployment                |

---

## Services

### 1. Upload Service (`:8080`)

**Responsibility:** Accept raw video, persist it through the active storage adapter on the shared `/storage` volume, enqueue a transcode job, and return a video ID immediately.

**Endpoints:**

| Method | Path            | Description                              |
|--------|-----------------|------------------------------------------|
| POST   | `/upload`       | Multipart video upload. Returns `{id, status}` |
| GET    | `/status/:id`   | Poll transcode status for a given video  |

**Request — POST `/upload`:**
```
Content-Type: multipart/form-data
Field: video (file)
```

**Response — POST `/upload`:**
```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "status": "processing"
}
```

**Response — GET `/status/:id`:**
```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "status": "ready"   // processing | ready | failed
}
```

---

### 2. Worker Service

**Responsibility:** Pull transcode jobs from RabbitMQ, run FFmpeg to generate HLS renditions through the active storage adapter inside the shared `/storage` volume, and update Redis status.

**Bitrate Ladder:**

| Rendition | Resolution | Video Bitrate | Audio Bitrate | Segment Duration |
|-----------|------------|---------------|---------------|------------------|
| 360p      | 640×360    | 800k          | 96k           | 6s               |
| 720p      | 1280×720   | 2800k         | 128k          | 6s               |
| 1080p     | 1920×1080  | 5000k         | 192k          | 6s               |

**Output Structure per video:**
```
/storage/{uuid}/
  master.m3u8
  360p/
    index.m3u8
    seg000.ts
    seg001.ts
    ...
  720p/
    index.m3u8
    seg000.ts
    ...
  1080p/
    index.m3u8
    seg000.ts
    ...
```

**Master Playlist (`master.m3u8`):**
```m3u8
#EXTM3U
#EXT-X-VERSION:3
#EXT-X-STREAM-INF:BANDWIDTH=800000,RESOLUTION=640x360
360p/index.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=2800000,RESOLUTION=1280x720
720p/index.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=5000000,RESOLUTION=1920x1080
1080p/index.m3u8
```

---

### 3. Stream Service (`:8081`)

**Responsibility:** Serve pre-generated HLS playlists and `.ts` segments from the storage adapter’s resolved path on the shared `/storage` volume with correct MIME types and CORS headers.

**Endpoints:**

| Method | Path                            | MIME Type                          |
|--------|---------------------------------|------------------------------------|
| GET    | `/:id/master.m3u8`              | `application/vnd.apple.mpegurl`    |
| GET    | `/:id/:quality/index.m3u8`      | `application/vnd.apple.mpegurl`    |
| GET    | `/:id/:quality/:segment.ts`     | `video/MP2T`                       |

**Behaviour:**
- Returns `404` if video ID does not exist
- Returns `202 Accepted` if video exists but status is still `processing`
- Returns `500` if status is `failed`
- Sets `Access-Control-Allow-Origin: *` on all responses

---

## Message Queue Design

**Queue name:** `transcode_queue`  
**Type:** Single durable queue, single point of consumption  
**Topology:** Direct exchange, no fanout needed

**Job Payload (JSON):**
```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "rawPath": "/storage/raw/550e8400.mp4"
}
```

**Key MQ Settings:**
- `DeliveryMode: Persistent` — jobs survive broker restart
- `autoAck: false` — manual ack only after transcode completes
- `Qos(prefetch=1)` — one job per worker at a time (FFmpeg is CPU-bound)
- On worker crash: message is requeued automatically by RabbitMQ

---

## Redis Schema

```
Key:   video:{id}:status
Value: "processing" | "ready" | "failed"
TTL:   7 days
```

The raw upload and all generated HLS artifacts are stored on the same mounted `/storage` volume in local development, so upload, worker, and stream containers can all access the same files. The storage package exposes a strategy-pattern adapter interface, allowing implementations such as local filesystem and S3 to be swapped without changing service code.

---

## Storage Layout

```
/storage/
  raw/
    {uuid}.mp4       ← original uploaded file
  {uuid}/
    master.m3u8
    360p/
      index.m3u8
      seg000.ts ...
    720p/
      index.m3u8
      seg000.ts ...
    1080p/
      index.m3u8
      seg000.ts ...
```

---

## Project Structure

```
/
├── cmd/
│   ├── upload/        main.go   ← Upload service entrypoint
│   ├── worker/        main.go   ← Worker service entrypoint
│   └── stream/        main.go   ← Stream service entrypoint
├── internal/
│   ├── mq/            ← RabbitMQ publish/consume helpers
│   ├── storage/       ← Strategy-pattern storage abstraction and adapters
│   ├── transcoder/    ← FFmpeg transcoding logic
│   ├── status/        ← Redis status read/write
│   └── config/        ← Viper config loading
├── docker-compose.yml
├── Dockerfile.upload
├── Dockerfile.worker
├── Dockerfile.stream
└── spec.md
```

---

## Configuration

All services configured via environment variables (`.env` / Docker):

```env
# Storage
STORAGE_ROOT=/storage
RAW_STORAGE_ROOT=/storage/raw

# RabbitMQ
RABBITMQ_URL=amqp://guest:guest@localhost:5672/

# Redis
REDIS_URL=redis://localhost:6379

# Ports
UPLOAD_PORT=8080
STREAM_PORT=8081

# Worker
WORKER_CONCURRENCY=2   # Number of simultaneous worker goroutines
```

---

## Phases & Tasks

---

### Phase 1 — Foundation & Infrastructure

**Goal:** Get all services running locally with Docker.

- [x] **1.1** Initialise Go monorepo with Go modules (`go.work`)
- [x] **1.2** Set up `docker-compose.yml` with RabbitMQ, Redis, and a shared `/storage` volume mounted into upload, worker, and stream services
- [x] **1.3** Implement `internal/config` — Viper-based config loader shared across services
- [x] **1.4** Implement `internal/mq` — RabbitMQ connection, publisher, and consumer wrappers with reconnect logic
- [x] **1.5** Implement `internal/status` — Redis client with `Set`, `Get` helpers for job status
- [x] **1.6** Implement `internal/storage` — local disk storage abstraction with interface defined for future S3 swap
- [x] **1.7** Verify all three services boot and connect to their dependencies

---

### Phase 2 — Upload Service

**Goal:** Accept video uploads, persist raw files, enqueue transcode jobs.

- [x] **2.1** Scaffold `cmd/upload` with Gin server
- [x] **2.2** Implement `POST /upload` — multipart parsing, file validation (MIME check), save to `/storage/raw/`
- [x] **2.3** Generate UUID, publish job `{id, rawPath}` to `transcode_queue`
- [x] **2.4** Set initial Redis status to `processing` on upload
- [x] **2.5** Implement `GET /status/:id` — read Redis and return JSON status
- [x] **2.6** Add request size limit middleware (configurable max upload size)
- [x] **2.7** Write Dockerfile for upload service

---

### Phase 3 — Worker & Transcoding

**Goal:** Pull jobs from queue, transcode video into HLS renditions, update status.

- [x] **3.1** Scaffold `cmd/worker` with graceful shutdown (SIGINT/SIGTERM handling)
- [x] **3.2** Implement `internal/transcoder` — FFmpeg pipeline using `os/exec`
- [x] **3.3** Implement full transcoding pipeline — run all three renditions (360p, 720p, 1080p) sequentially per job
- [x] **3.4** Implement master playlist generator — write `master.m3u8` after all renditions complete
- [x] **3.5** On success: update Redis status to `ready`, ack MQ message
- [x] **3.6** On failure: update Redis status to `failed`, nack MQ message (requeue: false to avoid infinite retry loop)
- [x] **3.7** Set `Qos(prefetch=1)` so each worker processes one video at a time
- [x] **3.8** Write Dockerfile for worker service

---

### Phase 4 — Stream Service

**Goal:** Serve HLS playlists and segments with correct headers for browser and native players.

- [x] **4.1** Scaffold `cmd/stream` with Gin server
- [x] **4.2** Implement `GET /:id/master.m3u8` — resolve path, check Redis status, serve file or return appropriate HTTP status
- [x] **4.3** Implement `GET /:id/:quality/index.m3u8` — serve rendition playlist
- [x] **4.4** Implement `GET /:id/:quality/:segment` — serve `.ts` segments
- [x] **4.5** Add CORS middleware (`Access-Control-Allow-Origin: *`)
- [x] **4.6** Add correct `Content-Type` headers per file type
- [x] **4.7** Write Dockerfile for stream service

---

### Phase 5 — Hardening & Observability

**Goal:** Make the system production-safe.

- [ ] **5.1** Add structured logging with `zap` across all services (request ID, video ID, duration)
- [ ] **5.2** Add RabbitMQ reconnect loop — services should recover from broker restarts
- [ ] **5.3** Add dead letter queue (DLQ) for permanently failed transcode jobs
- [ ] **5.4** Add upload file type validation — reject non-video MIME types before saving
- [ ] **5.5** Clean up raw files after successful transcode to reclaim disk
- [ ] **5.6** Add worker concurrency config — `WORKER_CONCURRENCY` spins up N goroutines per worker instance
- [ ] **5.7** Add health check endpoints `GET /healthz` on all services

---

### Phase 6 — Storage Migration (S3)

**Goal:** Replace local disk with S3-compatible object storage.

- [ ] **6.1** Implement S3 adapter in `internal/storage` satisfying the existing storage strategy interface
- [ ] **6.2** Update upload service to stream raw file directly to S3
- [ ] **6.3** Update worker to download raw file from S3, transcode locally, upload segments to S3
- [ ] **6.4** Update stream service to proxy or redirect to S3 pre-signed URLs
- [ ] **6.5** Toggle between local and S3 backend via `STORAGE_BACKEND=local|s3` env var

---

## Client Integration

Any HLS-compatible player pointed at `/:id/master.m3u8` will handle adaptive bitrate switching automatically.

**hls.js (browser):**
```html
<video id="video" controls></video>
<script src="https://cdn.jsdelivr.net/npm/hls.js@latest"></script>
<script>
  const hls = new Hls();
  hls.loadSource('http://localhost:8081/{id}/master.m3u8');
  hls.attachMedia(document.getElementById('video'));
</script>
```

**Native Safari / iOS:** Supported natively — no library needed.

---

## Key Design Decisions

| Decision | Rationale |
|----------|-----------|
| Single RabbitMQ queue | Simple, fair distribution across workers; scale by adding worker instances |
| `Qos(prefetch=1)` | FFmpeg is CPU-bound — one job per worker prevents resource exhaustion |
| Manual MQ ack | Ensures job is not lost if worker crashes mid-transcode |
| Redis for status | Fast reads for status polling; decoupled from MQ |
| Pre-generated segments | Zero transcoding at stream time — streaming service is a pure static file server |
| Storage abstraction interface | Allows local disk in Phase 1, S3 swap in Phase 2 with no service changes |
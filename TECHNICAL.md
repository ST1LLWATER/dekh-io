# dekh-io: Technical Reference

A distributed video processing and streaming platform written in Go. Users upload raw
video files which are asynchronously transcoded into adaptive-bitrate HLS streams and
served back through a dedicated streaming service.

Module: `github.com/ST1LLWATER/dekh-io` · Go **1.26**

> User-facing feature overview lives in [README.md](./README.md). This document covers
> architecture, running the stack, the HTTP API, and configuration.

---

## Architecture

```
┌──────────────────┐     ┌───────────────────────┐     ┌──────────────────────┐
│  Upload Service  │────▶│  RabbitMQ              │────▶│   Worker Service     │
│  :8080           │     │  queue: transcode_queue│     │   (1..N instances)   │
│  - accept video  │     └───────────────────────┘     │   FFmpeg transcode   │
│  - save raw file │                                    │   write HLS segments │
│  - publish job   │                                    │   update status      │
│  - return {id}   │                                    └──────────┬───────────┘
└────────┬─────────┘                                               │
         │ status: processing                          status: ready / failed
         ▼                                                         ▼
┌──────────────────┐     ┌───────────────────────┐     ┌──────────────────────┐
│  Stream Service  │────▶│  Redis                 │     │  Shared Storage      │
│  :8081           │     │  <prefix><id>:status   │     │  mounted at /storage │
│  - serve .m3u8   │◀───▶│                        │     │  {id}/master.m3u8    │
│  - serve .ts     │     └───────────────────────┘     │  {id}/360p|720p|1080p│
└──────────────────┘                                   └──────────────────────┘
```

The three Go services share nothing directly. They coordinate only through RabbitMQ
(jobs), Redis (status), and a shared storage volume (the actual media files).

### Components

| Concern | Technology | Notes |
|---------|-----------|-------|
| Language | Go 1.26 | three binaries under `cmd/` |
| HTTP | `gin-gonic/gin` | upload + stream routers |
| Queue | RabbitMQ (`amqp091-go`) | durable queue `transcode_queue`, persistent messages, manual ack |
| Status | Redis (`go-redis/v9`) | key `video:<id>:status`, TTL ~7 days |
| Transcoding | FFmpeg (shelled out) | `ffmpeg` must be on the worker's PATH |
| Storage | adapter interface | `local` (default) and `s3` backends |
| IDs | `google/uuid` | one UUID per uploaded video |
| Config | `spf13/viper` | environment variables, see below |

---

## Repository layout

```
cmd/
  upload/    main.go : upload HTTP service
  worker/    main.go : queue consumer + transcoder
  stream/    main.go : HLS HTTP service
internal/
  config/      Load(): env-based config with explicit BindEnv mappings
  mq/          RabbitMQ client (connect/retry, channel pool, publish, consume)
  status/      Redis status store (Set/Get, TTL, key prefix)
  storage/     adapter interface + local + s3 implementations
  transcoder/  FFmpeg rendition ladder + master playlist writer
  upload/      upload server, handler, service
  stream/      stream server, handler
Dockerfile.upload / Dockerfile.worker / Dockerfile.stream
docker-compose.yml
spec.md
```

---

## Running the stack

### With Docker Compose (recommended)

```bash
docker compose up --build
```

This starts RabbitMQ (`5672`, management UI `15672`), Redis (`6379`), and the three Go
services. Upload is on `:8080`, stream on `:8081`. All services share a `storage_data`
volume mounted at `/storage`.

The app services depend on RabbitMQ and Redis being healthy before they start.

> **Note on rebuilds:** `docker compose up --build` rebuilds images but does not always
> recreate a running container if Compose thinks it is unchanged. If a code change does not
> seem to take effect in a service, force it:
> ```bash
> docker compose up -d --build --force-recreate <service>
> ```

### Running services on the host

RabbitMQ and Redis ports are published to the host, so you can run any service directly:

```bash
# infra only
docker compose up -d rabbitmq redis

# then, in separate shells, with host-facing URLs:
RABBITMQ_URL=amqp://guest:guest@localhost:5672/ REDIS_URL=redis://localhost:6379 go run ./cmd/upload
RABBITMQ_URL=amqp://guest:guest@localhost:5672/ REDIS_URL=redis://localhost:6379 go run ./cmd/worker
REDIS_URL=redis://localhost:6379 go run ./cmd/stream
```

The worker requires **FFmpeg** installed locally when run on the host.

> Tip: if `localhost` resolves to IPv6 (`::1`) and the connection is refused, use
> `127.0.0.1` in the URLs to force IPv4.

---

## HTTP API

### Upload service on `:8080`

#### `POST /upload`
Multipart form upload. Field name **`video`**; the part's `Content-Type` must be `video/*`.

```bash
curl -F "video=@movie.mp4;type=video/mp4" http://localhost:8080/upload
```

| Status | Body | When |
|--------|------|------|
| `200` | `{"id":"<uuid>","status":"processing"}` | accepted and enqueued |
| `400` | `{"error":"missing or invalid video field"}` | no `video` field |
| `400` | `{"error":"invalid file type: ..."}` | non-`video/*` content type |
| `413` | `{"error":"file too large"}` | exceeds `MAX_UPLOAD_SIZE` |
| `500` | `{"error":"..."}` | storage / queue failure |

#### `GET /status/:id`
```bash
curl http://localhost:8080/status/<id>
```

| Status | Body |
|--------|------|
| `200` | `{"id":"<id>","status":"processing|ready|failed"}` |
| `404` | `{"error":"video not found"}` (unknown id or status expired) |
| `500` | `{"error":"failed to get status"}` |

### Stream service on `:8081`

Read-only HLS. CORS is open (`Access-Control-Allow-Origin: *`) so browser players work
cross-origin. `:quality` is one of `360p`, `720p`, `1080p`.

| Method & path | Purpose |
|---------------|---------|
| `GET /:id/master.m3u8` | master playlist (entry point) |
| `GET /:id/:quality/index.m3u8` | per-rendition media playlist |
| `GET /:id/:quality/:segment` | a `.ts` media segment |

`master.m3u8` is status-aware:

| Video status | Response |
|--------------|----------|
| `ready` | `200` + playlist (`application/vnd.apple.mpegurl`) |
| `processing` | `202 Accepted` (retry later) |
| `failed` | `500 {"error":"transcode failed"}` |
| unknown | `404 {"error":"video not found"}` |

The quality and segment routes return `404` until the video is `ready` (they do not return `202`).

#### Playback example (hls.js)
```html
<video id="v" controls></video>
<script src="https://cdn.jsdelivr.net/npm/hls.js@latest"></script>
<script>
  const src = "http://localhost:8081/<id>/master.m3u8";
  const v = document.getElementById("v");
  if (Hls.isSupported()) { const h = new Hls(); h.loadSource(src); h.attachMedia(v); }
  else { v.src = src; } // native HLS (Safari)
</script>
```

---

## Processing pipeline

1. **Upload** saves the raw file via the storage adapter (`SaveRaw`), sets Redis status to
   `processing`, and publishes a `{id, rawPath}` job to `transcode_queue`.
2. **Worker** consumes a job (manual ack, prefetch-limited), ensures the output dir exists,
   and runs FFmpeg per rendition.
3. On success it sets status `ready` and `ack`s; on failure it sets `failed` and `nack`s
   with `requeue=false` (bad inputs are not retried forever).
4. **Stream** reads Redis status to gate playback and serves files from the shared volume.

### Rendition ladder (`internal/transcoder/transcoder.go`)

| Name | Resolution | Video bitrate | Audio bitrate |
|------|-----------|---------------|---------------|
| `360p` | 640×360 | 800k | 96k |
| `720p` | 1280×720 | 2800k | 128k |
| `1080p` | 1920×1080 | 5000k | 192k |

- Scaling uses `force_original_aspect_ratio=decrease` (aspect ratio preserved).
- HLS: `-hls_time 6` (~6s segments), `-hls_playlist_type vod`.
- Output layout per video:
  ```
  {id}/master.m3u8
  {id}/360p/index.m3u8  + seg000.ts, seg001.ts, ...
  {id}/720p/index.m3u8  + ...
  {id}/1080p/index.m3u8 + ...
  ```
- The ladder is hardcoded. To add/remove a quality, edit `DefaultRenditions` and rebuild
  the worker. The master playlist and stream routes follow whatever names are in that slice.

---

## Configuration

All config is environment-driven (`internal/config/config.go`). Keys are bound explicitly
to these variable names:

| Env var | Default | Used by |
|---------|---------|---------|
| `STORAGE_ROOT` | `./storage` | all (processed output root) |
| `RAW_STORAGE_ROOT` | `./storage/raw` | upload/worker (raw uploads) |
| `STORAGE_BACKEND` | `local` | all (`local` or `s3`) |
| `RABBITMQ_URL` | `amqp://guest:guest@localhost:5672/` | upload/worker |
| `RABBITMQ_QUEUE` | `transcode_queue` | upload/worker |
| `RABBITMQ_PREFETCH` | `1` | worker (in-flight messages per channel) |
| `REDIS_URL` | `redis://localhost:6379` | all |
| `REDIS_KEY_PREFIX` | `video:` | all (status key prefix) |
| `REDIS_TTL` | `168h` (7 days) | all (status expiry) |
| `UPLOAD_PORT` | `8080` | upload |
| `STREAM_PORT` | `8081` | stream |
| `MAX_UPLOAD_SIZE` | `524288000` (500 MiB) | upload |
| `WORKER_CONCURRENCY` | `2` | worker config (present in config) |

> **Why explicit binding?** Viper's `AutomaticEnv` would derive names from the dotted keys
> (e.g. `mq.url` becomes `MQ_URL`), which do not match deployment names like `RABBITMQ_URL`.
> The config calls `v.BindEnv(key, ENV_NAME)` for each setting so the deployment variable
> names are authoritative.

---

## Storage backends

`storage.NewAdapter(backend, opts)` selects an implementation:

- **`local`** (also `""`, `filesystem`, `file`): writes under `STORAGE_ROOT`. Default; used by Docker Compose with a shared volume.
- **`s3`**: S3-backed adapter (`internal/storage/s3.go`), selected with `STORAGE_BACKEND=s3`.

In Compose, all services mount the same `storage_data` volume at `/storage` so the worker's
output is visible to the stream service.

---

## Scaling notes

- The transcode queue is durable and messages are persistent with manual ack, so jobs
  survive worker restarts and are redelivered if a worker dies mid-job.
- Throughput scales by running more worker containers against the same queue
  (e.g. `docker compose up -d --scale worker=3`); RabbitMQ load-balances deliveries and
  `RABBITMQ_PREFETCH` bounds how many messages each consumer holds at once.
- FFmpeg is CPU-bound; renditions for a single video are transcoded sequentially within a worker.

---

## Local development

```bash
go build ./...     # compile all three services
go test ./...      # run tests
go vet ./...
```

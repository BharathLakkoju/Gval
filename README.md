# Gval

Hybrid retrieval engine in Go: dense search and BM25 run in parallel, then merge with Reciprocal Rank Fusion. An eval harness reports recall@k, MRR, nDCG, and latency. Numbers below come from `gval eval` on the in-repo fixture corpus (hash embedder, memory backend). Re-run before citing them.

## Why it exists

Most Go AI repos wrap a vendor API and stop. Gval measures retrieval. The public API is gRPC (`api/gval/v1/gval.proto`). Eval is a CLI, not an RPC, so batch scoring never sits on the request path.

Complibot (or any other app) can call `Search` / `GetChunks` later. This repo does not import that app.

## Layout

```
cmd/gval/                 ingest | eval | serve | bench | chunks
api/gval/v1/              gRPC contract
internal/
  types/                  IDs, Chunk, Query, Hit, interfaces
  chunker/                heading/clause split, stable spans
  embed/                  hash, OpenAI, Voyage, Gemini, Ollama, OpenAI-compatible HTTP
  store/{memory,postgres} chunk source of truth
  lexical/                handwritten BM25 inverted index
  dense/{memory,pgvector}
  retrieve/               errgroup fan-out + RRF
  ingest/                 bounded worker pool
  eval/                   gold JSONL, metrics, gates
  server/                 gRPC adapters
  client/                 Dial TLS or plain h2c
deploy/k8s/               ClusterIP backend, prod Ingress at gval.prod.internal
examples/client/          GVAL_ADDR required, TLS unless GVAL_INSECURE=1
testdata/                 public/synthetic policies, no client data
```

Chunk IDs are `chk_` plus a hash of `(tenant, doc, start, end)`. Re-ingest keeps gold labels valid. Tenant filters run **inside** each index, not after fusion.

## Quick start

```bash
go test -race ./...
go run ./cmd/gval eval \
  -backend memory \
  -corpus testdata/corpus \
  -gold testdata/eval/gold.jsonl \
  -gates eval/gates.yaml \
  -out report.json
```

```bash
go run ./cmd/gval serve -backend memory -addr :9090
# pprof: http://127.0.0.1:6060/debug/pprof/
```

Postgres (optional):

```bash
docker compose -f deploy/docker-compose.yml up -d
DATABASE_URL=postgres://gval:gval@127.0.0.1:5432/gval?sslmode=disable \
  go run ./cmd/gval serve -backend postgres
```

Dense embeddings are pluggable. BM25 does not use them. `GVAL_EMBEDDER` selects the provider:

- `hash` (default) — in-process bag-of-words so CI needs no network
- `openai` — `text-embedding-3-small` at `https://api.openai.com/v1/embeddings` (`OPENAI_API_KEY`)
- `voyage` — `voyage-3.5` (`VOYAGE_API_KEY`); queries and documents get distinct `input_type`s
- `gemini` — `gemini-embedding-001` (`GEMINI_API_KEY` or `GOOGLE_API_KEY`); documents use `RETRIEVAL_DOCUMENT`, queries use `RETRIEVAL_QUERY` (768-d by default)
- `ollama` — local `nomic-embed-text` at `http://127.0.0.1:11434/v1/embeddings` (no key)
- `compat` — any OpenAI-compatible `/v1/embeddings` server (vLLM, Azure OpenAI, LM Studio, Together, …)

Overrides: `GVAL_EMBED_URL`, `GVAL_EMBED_MODEL`, `GVAL_EMBED_DIM`, `GVAL_EMBED_API_KEY`. If `GVAL_EMBEDDER` is unset, a present `OPENAI_API_KEY`, `VOYAGE_API_KEY`, or `GEMINI_API_KEY`/`GOOGLE_API_KEY` selects that provider.

```bash
# Voyage
GVAL_EMBEDDER=voyage VOYAGE_API_KEY=... go run ./cmd/gval eval -backend memory

# Gemini (AI Studio). Use gemini-embedding-2 via GVAL_EMBED_MODEL if you want the newer model.
GVAL_EMBEDDER=gemini GEMINI_API_KEY=... go run ./cmd/gval eval -backend memory
GVAL_EMBEDDER=gemini GVAL_EMBED_MODEL=gemini-embedding-2 GEMINI_API_KEY=... go run ./cmd/gval ingest -dir testdata/corpus

# Local Ollama (pull nomic-embed-text first)
GVAL_EMBEDDER=ollama go run ./cmd/gval serve -backend memory

# vLLM / Azure / anything OpenAI-compatible
GVAL_EMBEDDER=compat \
  GVAL_EMBED_URL=http://127.0.0.1:8000/v1/embeddings \
  GVAL_EMBED_MODEL=bge-m3 \
  GVAL_EMBED_DIM=1024 \
  go run ./cmd/gval ingest -dir testdata/corpus
```

Changing dimension after Postgres migrate requires a fresh `chunks` table. Re-ingest after switching providers; mixed vector spaces are not comparable.

## Fixture eval (hash embedder, memory backend)

Measured 2026-12-01 (Asia/Calcutta) with `go run ./cmd/gval eval` on the five labeled queries in `testdata/eval/gold.jsonl` (eight chunks). Perfect scores are expected at this size; they are a CI gate, not a published IR result.

- dense: recall@5 1.00, MRR 1.00, nDCG@5 1.00, p50 0.030ms, p99 0.056ms
- lexical: recall@5 1.00, MRR 1.00, nDCG@5 1.00, p50 0.015ms, p99 0.021ms
- hybrid (RRF): recall@5 1.00, MRR 1.00, nDCG@5 1.00, p50 0.034ms, p99 0.041ms
- bench (`gval bench -repeat 30`): 150 hybrid queries, p50 0.017ms, p99 0.090ms

Ablations are first-class: `-mode dense`, `-mode lexical`, `-mode hybrid`, or `-mode all`. Gates in `eval/gates.yaml` fail CI if hybrid recall/MRR/nDCG drop below 0.6 / 0.5 / 0.5.

## Contract

```protobuf
service Engine {
  rpc Ingest(IngestRequest) returns (IngestResponse);
  rpc Search(SearchRequest)  returns (SearchResponse);
  rpc GetChunks(GetChunksRequest) returns (GetChunksResponse);
}
```

`SearchRequest.mode` is `HYBRID` (default), `DENSE`, or `LEXICAL`. Hits include chunk id, source offsets, and heading path so a caller can do exact-evidence matching.

## Run Gval on Kubernetes

Callers set `GVAL_ADDR`. The binary does not default a hostname. TLS is the default. Set `GVAL_INSECURE=1` only for plaintext ClusterIP.

Keep `replicas: 1`. BM25 lives in the serve process. Ingest through that process.

| Caller | `GVAL_ADDR` | TLS |
| --- | --- | --- |
| Pod in the same cluster | `gval.gval.svc.cluster.local:9090` | `GVAL_INSECURE=1` |
| Any other project | `gval.prod.internal:443` | TLS |
| Laptop against Kind | `127.0.0.1:9090` after port-forward | `GVAL_INSECURE=1` |

Same-cluster pods may dial ClusterIP. Every other service dials the Ingress hostname. Edit `gval.prod.internal` in [deploy/k8s/overlays/prod/ingress.yaml](deploy/k8s/overlays/prod/ingress.yaml) to your internal DNS name.

### Kind or minikube

```bash
docker build -t gval:local .
kind load docker-image gval:local
kubectl apply -k deploy/k8s/overlays/local
kubectl -n gval rollout status deploy/gval
kubectl -n gval wait --for=condition=complete job/gval-ingest --timeout=180s
```

To call Gval from your laptop, port-forward the Service.

```bash
kubectl -n gval port-forward svc/gval 9090:9090
GVAL_ADDR=127.0.0.1:9090 GVAL_INSECURE=1 go run ./examples/client
```

### Cloud cluster (GKE, EKS, AKS)

1. Push the image to your registry and set `images` in [deploy/k8s/overlays/prod/kustomization.yaml](deploy/k8s/overlays/prod/kustomization.yaml).
2. Point `DATABASE_URL` in [deploy/k8s/overlays/prod/secret.yaml](deploy/k8s/overlays/prod/secret.yaml) at RDS, Cloud SQL, or Aurora with the `vector` extension.
3. Set `GVAL_EMBEDDER` and the matching API key in the ConfigMap and Secret.
4. Set the Ingress host in [deploy/k8s/overlays/prod/ingress.yaml](deploy/k8s/overlays/prod/ingress.yaml).
5. Put a certificate in Secret `gval-tls` in namespace `gval`.
6. Point the Ingress controller at an internal load balancer. Do not give it a public IP.
7. Apply.

```bash
kubectl -n gval create secret tls gval-tls --cert=tls.crt --key=tls.key
kubectl apply -k deploy/k8s/overlays/prod
```

From a pod in the same cluster:

```bash
GVAL_ADDR=gval.gval.svc.cluster.local:9090 GVAL_INSECURE=1 go run ./examples/client
gval ingest -addr gval.gval.svc.cluster.local:9090 -insecure -dir /docs
```

From any other project that can route to the internal hostname:

```bash
GVAL_ADDR=gval.prod.internal:443 go run ./examples/client
gval ingest -addr gval.prod.internal:443 -dir /docs
```

[examples/client/main.go](examples/client/main.go) exits 2 when `GVAL_ADDR` is unset. A NetworkPolicy allows TCP 9090 from any pod in the cluster, including the Ingress controller.

## What this is not

No custom HNSW, no embedding-model training, no frontend, no service mesh, no Kubernetes operator, no LLM gateway, no eval-over-gRPC.

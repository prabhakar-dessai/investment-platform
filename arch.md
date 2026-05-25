# Investment Underwriting Platform — Architecture & Design Document

## 1. Overview

This system is a distributed investment underwriting platform that models financial entities (Portfolio Companies, Funds, Deals) with:

* Git-like version control
* Dependency tracking across entities
* Reproducible computations
* Event-driven recomputation workflows

The system is designed to scale to:

* 10,000+ concurrent users
* <200ms p95 API latency
* Large-scale financial datasets

---

## 2. High-Level Architecture

```
React Frontend
      |
      v
API Gateway (Go, net/http)
      |
---------------------------------------------------
|        |            |            |
Simulation   Version     Compute    (Future)
Service      Service     Service   Notification
      |
---------------------------------------------------
               |
         Redis (Queue + Cache)
               |
           Worker Pool
               |
           PostgreSQL
               |
         (Future: Kafka)
```

---

## 3. Core Design Principles

### 3.1 Microservice Architecture

* Each domain is an independent service
* Services own their data
* Communication via REST + events

### 3.2 Immutability

* Published versions are immutable
* Changes create new versions
* Ensures reproducibility

### 3.3 Event-Driven Design

* State changes emit events
* Downstream services react asynchronously

### 3.4 Separation of Concerns

* API (sync)
* Compute (async)
* Storage (Postgres)
* Cache (Redis)

---

## 4. Services

### 4.1 API Gateway

**Responsibilities:**

* Request routing
* Request ID injection
* Rate limiting (future)
* Auth (future)

**Tech:**

* Go (net/http)

---

### 4.2 Simulation Service

**Responsibilities:**

* Manage Entities
* Manage Simulations
* Lifecycle (create, update, publish)

**Database Schema:** `simulation`

Tables:

* entities
* simulations
* audit_logs

---

### 4.3 Version Service

**Responsibilities:**

* Versioning (semantic versioning)
* Snapshot + delta storage
* Dataset reconstruction
* Diffing

**Database Schema:** `version`

Tables:

* versions
* entity_data
* datasets

---

### 4.4 Compute Service

**Responsibilities:**

* Job orchestration
* Financial model execution
* Worker management

**Database Schema:** `compute`

Tables:

* jobs

---

## 5. Data Storage

### 5.1 PostgreSQL

Single instance, multiple schemas:

| Service    | Schema     |
| ---------- | ---------- |
| Simulation | simulation |
| Version    | version    |
| Dependency | dependency |
| Compute    | compute    |

---

### 5.2 Key Table Example

```
simulation.entities
- id (UUID)
- name
- entity_type
- created_at

simulation.simulations
- id
- entity_id
- name
- version
- status
- created_at
```

---

### 5.3 Columnar Data Storage (Version Service)

```
entity_data
- entity_id
- simulation_id
- version
- key
- value (JSONB)
- change_type
- base_version
- hash
```

Supports:

* hierarchical data
* delta storage
* version reconstruction

---

## 6. Messaging Architecture

### 6.1 Current (Phase 1)

**Redis**

* Job queue (compute)
* Cache layer

---

### 6.2 Future (Phase 2)

**Kafka**

* Event streaming
* Audit log
* Replay capability

---

## 7. Event Contracts

### 7.1 Simulation Published

```
event_type: simulation_published

{
  simulation_id,
  entity_id,
  version
}
```

Consumers:

* dependency-service
* compute-service

---

### 7.2 Computation Completed

```
event_type: computation_completed

{
  simulation_id,
  version,
  dataset_hash
}
```

---

## 8. Job Queue Design

**Queue:** Redis (Streams or Lists)

Job structure:

```
{
  job_id,
  simulation_id,
  entity_type,
  priority,
  status,
  created_at
}
```

States:

```
PENDING → RUNNING → COMPLETED
             ↓
           FAILED → RETRY
```

---

## 9. Compute Worker Design

Worker flow:

```
1 Fetch job
2 Resolve dependencies
3 Verify dataset hashes
4 Execute financial model
5 Store dataset (version-service)
6 Emit completion event
```

Parallel execution via multiple workers.

---

## 10. API Design (Examples)

### Create Entity

```
POST /entities
```

### Create Simulation

```
POST /simulations
```

### Publish Simulation

```
POST /simulations/{id}/publish
```

### Trigger Compute

```
POST /compute
```

### Job Status

```
GET /jobs/{id}
```

---

## 11. Performance Strategy

### 11.1 Caching (Redis)

Cache:

* datasets (by hash)
* dependency graph
* simulation metadata

---

### 11.2 Async Processing

Heavy operations:

* computations
* impact analysis

Handled via queue.

---

### 11.3 Horizontal Scaling

Stateless services:

```
simulation-service → N instances
compute workers → M instances
```

---

### 11.4 Expected Latency

| Operation         | Latency  |
| ----------------- | -------- |
| GET APIs          | 20–80ms  |
| Write APIs        | 50–120ms |
| Compute trigger   | ~50ms    |
| Compute execution | async    |

---

## 12. Repository Structure

```
investment-platform/

services/
  api-gateway/
  simulation-service/
  version-service/
  compute-service/

libs/
  database/
  messaging/
  logger/
  config/

infra/
  docker/
  kubernetes/

frontend/
```

---

## 13. Go Service Structure

```
cmd/
  main.go

internal/
  handlers/
  services/
  repositories/
  models/
  database/
  router/
```

Flow:

```
HTTP → Handler → Service → Repository → DB
```

---

## 14. Deployment Strategy

### Phase 1

* Local development (no Docker) — direct `go run` / `python service.py`

### Phase 2 (current)

* Docker Compose with three layers:
  * `docker-compose.yml` — base stack (Postgres, RabbitMQ, migrations, all 7 services).
  * `docker-compose.override.yml` — dev defaults (debug logs, exposes every port).
  * `docker-compose.prod.yml` — production overrides (restart policies, memory limits, JSON log rotation).

### Phase 3

* Kubernetes (kind)

### Running locally

```
cp .env.example .env
docker compose up --build      # dev (override.yml is auto-applied)
```

Production-shaped run:

```
docker compose -f docker-compose.yml -f docker-compose.prod.yml up -d
```

Schemas are managed by [`golang-migrate`](https://github.com/golang-migrate/migrate) — one one-shot container per service (`migrate-simulation`, `migrate-version`, `migrate-compute`) runs the SQL in `services/<svc>/migrations/` before the service starts. Add new migrations as `00000N_*.up.sql` / `.down.sql` pairs.

Health endpoints:
* `GET /health`, `GET /ready` on the API gateway (8080)
* Standard `grpc.health.v1.Health/Check` on every gRPC service

---

## 15. Future Enhancements

* Kafka event backbone
* WebSocket notifications
* Auth service (JWT)
* Rate limiting
* Observability (Prometheus + Grafana)
* Distributed tracing

---

## 16. Key Engineering Decisions

| Decision          | Reason                    |
| ----------------- | ------------------------- |
| Go (no framework) | full control, performance |
| Microservices     | domain separation         |
| Redis queue       | simplicity                |
| Kafka (future)    | event sourcing            |
| Postgres          | strong consistency        |
| Delta storage     | efficiency                |

---

## 17. Summary

This system combines:

* Git-like versioning
* DAG-based dependency resolution
* Event-driven computation
* Scalable microservices architecture

It is designed to be:

* reproducible
* auditable
* scalable
* high-performance

---


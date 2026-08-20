# TalentCert

TalentCert is a Go and React platform for joint verification of candidate evidence in high-volume technical recruitment campaigns. Candidates, employers, assessment organizations, industry reviewers, and operations staff work against frozen competency-model versions while every decision remains recoverable and auditable.

## Business workflow

A candidate dossier moves through draft, submission, pre-review, independent assessment, joint review, conclusion, appeal, and archive states. The service prevents concurrent ownership of the same review seat, persists retry leases, preserves historical competency versions, and records permanent notification failures for manual recovery.

Core records include campaigns, competency models, dossiers, evidence profiles, assessors, review assignments, assessment results, summaries, appeals, callbacks, SLA breaches, quota reservations, dead letters, and audit entries.

Roles are passed through the `X-Actor-Id` and `X-Actor-Role` headers. Supported roles are `candidate`, `employer`, `assessor`, `industry_reviewer`, `auditor`, and `admin`.

## Architecture

- `cmd/talentgateway`: HTTP service and background scheduler.
- `cmd/assessorsim`: assessment-provider simulator for timeout and failover testing.
- `cmd/talentadmin`: operational inspection client.
- `internal/dossier`: dossier lifecycle and idempotent submission.
- `internal/review`: assessor selection, leases, failover, and assessment collection.
- `internal/appeal`: evidence requests, industry decisions, retest links, and optimistic versions.
- `internal/ruleengine` and `internal/rulemgmt`: versioned competency rules and trial evaluation.
- `internal/persistence`: write-ahead log, atomic transactions, indexes, snapshots, and restart recovery.
- `internal/callback`, `internal/sla`, `internal/quota`, and `internal/scheduler`: background recovery and deadlines.
- `web`: React 18, TypeScript, Ant Design, Vite, and React Router.

## Run locally

Prerequisites are Go 1.26 and Node.js 20 or newer.

```bash
go mod download
go run ./cmd/talentgateway -config configs/config.yaml
```

In a second terminal:

```bash
go run ./cmd/assessorsim -addr :52662 -name "Independent Assessment Center"
```

Frontend development:

```bash
cd web
npm ci
npm run type-check
npm run dev
```

The API listens on `http://localhost:52661` by default. The production frontend build is served from `web/dist`.

## API surface

Dossiers and reviews:

- `POST /api/v1/dossiers`, `GET /api/v1/dossiers`, `GET /api/v1/dossiers/{id}`
- `PUT /api/v1/dossiers/{id}`, `DELETE /api/v1/dossiers/{id}/cancel`
- `POST /api/v1/dossiers/{id}/review`, `POST /api/v1/dossiers/batch-review`
- `GET /api/v1/reviews`, `GET /api/v1/reviews/{id}`, `POST /api/v1/reviews/{id}/retry`
- `POST /api/v1/results`, `GET /api/v1/summaries/{dossierID}`

Appeals:

- `POST /api/v1/appeals`, `GET /api/v1/appeals`, `GET /api/v1/appeals/{id}`
- `POST /api/v1/appeals/{id}/request-evidence`
- `POST /api/v1/appeals/{id}/decide`
- `POST /api/v1/appeals/{id}/withdraw`

Competencies and operations:

- `POST /api/v1/competencies`, `GET /api/v1/competencies`
- `POST /api/v1/rules`, `POST /api/v1/rules/{id}/trial`
- `GET /api/v1/audit`, `GET /api/v1/backlog`
- `GET /healthz`, `GET /readyz`

Example appeal:

```bash
curl -X POST http://localhost:52661/api/v1/appeals \
  -H 'Content-Type: application/json' \
  -H 'X-Actor-Id: candidate-001' \
  -H 'X-Actor-Role: candidate' \
  -d '{"dossier_id":"dossier-001","competency_code":"agent-design","reason":"independent evidence was omitted","idempotency_key":"appeal-001"}'
```

## Verification

```bash
gofmt -w .
go mod tidy
go mod verify
go vet ./...
go build ./...
go test -timeout=300s -count=1 ./...
go test -race -timeout=420s -count=1 ./...
cd web && npm run type-check && npm run build
```

For reproducible `linux/amd64` and `linux/arm64` evaluation builds, see [eval_README.md](eval_README.md).


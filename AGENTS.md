# Memos — Agent Guide

## Architecture

**Backend** — Go 1.21, Echo v4 (REST), gRPC v1.60.1.
Entry point: `bin/memos/main.go`. The server exposes three API surfaces on a single port (default 8081):

| Path prefix | Layer | Source |
|---|---|---|
| `/api/v1/*` | REST v1 — Echo handlers | `api/v1/` |
| `/api/v2/*` | gRPC-Gateway HTTP↔gRPC transcoding | `api/v2/`, `proto/gen/api/v2/` |
| `/memos.api.v2.*` | gRPC-Web (browser clients) | `api/v2/` |

The gRPC server itself listens on `port + 1` (default 8082).

**Database** — SQLite by default; MySQL and PostgreSQL supported via `--driver` / `MEMOS_DRIVER`. Migrations live in `store/db/{sqlite,mysql,postgres}/migration/`. The store facade in `store/*.go` wraps the driver interface in `store/driver.go`.

**Frontend** — React 18, TypeScript 5.3.3, Vite 5, pnpm 8.7.0. Dev server on port 3001, proxied to backend on 8081. gRPC-web calls use **nice-grpc-web** via singleton clients in `web/src/grpcweb.ts`. Legacy REST calls (auth, file upload, system settings) use Axios via `web/src/helpers/api.ts`. State: Redux Toolkit for UI globals, Zustand for entity data (`web/src/store/v1/`).

## Where New Features Belong

**New API v2 method** (preferred for new functionality):
1. Add/update the method in `proto/api/v2/<entity>.proto`
2. `cd proto && buf generate`
3. Implement in `api/v2/<entity>_service.go`
4. Every gRPC method **must** have an HTTP annotation for gRPC-gateway transcoding.

**New REST v1 endpoint**: add to `api/v1/` only — no proto involved.

**Database changes**: add a migration in `store/db/`, add the query method in `store/<entity>.go`.

## Generated Files — Never Edit Directly

| Directory | What | Regenerate with |
|---|---|---|
| `proto/gen/` | Go protobuf structs, gRPC stubs, gRPC-Gateway handlers, Markdown docs | `cd proto && buf generate` |
| `web/src/types/proto/` | TypeScript types and gRPC-web service definitions | `cd proto && buf generate` (or `cd web && pnpm type-gen`) |

Both directories are committed to the repo (not gitignored). The five buf plugins and their outputs:

| Plugin | Output |
|---|---|
| `protocolbuffers/go` | Go message structs → `proto/gen/` |
| `grpc/go` | Go gRPC service stubs → `proto/gen/` |
| `grpc-ecosystem/gateway` | HTTP↔gRPC transcoding → `proto/gen/` |
| `stephenh-ts-proto` | TypeScript types + clients → `web/src/types/proto/` |
| `pseudomuto-doc` | Markdown API docs → `proto/gen/` |

## Development

```bash
# Backend (live reload via Air)
air -c scripts/.air.toml          # rebuilds on .go changes, runs with --mode dev

# Frontend
cd web && pnpm install
cd web && pnpm type-gen            # generate TS types after any .proto change
cd web && pnpm dev                 # Vite dev server on :3001, proxied to :8081
```

## Verification

Run these before pushing. They match exactly what CI checks.

```bash
# Backend
go mod tidy -go=1.21              # must leave no diff (CI enforces with git diff --exit-code)
golangci-lint run --verbose --timeout=3m
go test ./...                     # TestGetLatestVersion makes a live HTTP call; expected failure offline

# Frontend
cd web && pnpm lint
cd web && pnpm build              # tsc + vite build

# Proto
buf lint --input proto
buf format -d                     # non-empty output means formatting is needed; fix with buf format -w
```

## Linter Rules That Will Fail CI

**Go** (config: `.golangci.yaml`):
- `fmt.Errorf` is **forbidden** — use `github.com/pkg/errors` (`Wrap`, `Wrapf`, or `Errorf`) instead.
- `ioutil.ReadDir` is **forbidden** — use `os.ReadDir` instead.
- `goimports` local prefix is `github.com/usememos/memos`. Imports must be grouped: stdlib → third-party → local. Wrong grouping fails the linter.

**TypeScript** (config: `web/.eslintrc.json`, `web/.prettierrc.js`):
- Do **not** destructure `t` from `useTranslation()`. Use `useTranslate()` from `@/utils/i18n` instead (custom ESLint rule enforced via `no-restricted-syntax`).
- Print width is **140** characters, not the Prettier default of 80.
- `any` is **allowed** (`@typescript-eslint/no-explicit-any` is explicitly turned off).

**Proto** (config: `proto/buf.yaml`):
- Run `buf lint --input proto` before committing any `.proto` change.
- Run `buf format -d` to check formatting; `buf format -w` to fix.

## Proto Conventions

- API package: `memos.api.v2`; store package: `memos.store`.
- Method names follow Google API style: `Create`, `List`, `Get`, `Update`, `Delete`, `Set`.
- Every gRPC method **must** have a `google.api.http` annotation or it will not be reachable over REST.
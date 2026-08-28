# Memos — Agent Guide

## 1. Generated code — never edit directly

`proto/gen/` and `web/src/types/proto/` are build outputs. Always regenerate after changing any `.proto` file:

```bash
cd proto && buf generate
# or from the frontend directory:
cd web && pnpm type-gen
```

The five buf plugins and what each produces:

| Plugin | Output |
|---|---|
| `protocolbuffers/go` | Go message structs → `proto/gen/` |
| `grpc/go` | Go gRPC service stubs → `proto/gen/` |
| `grpc-ecosystem/gateway` | HTTP↔gRPC transcoding → `proto/gen/` |
| `stephenh-ts-proto` | TypeScript types + clients → `web/src/types/proto/` |
| `pseudomuto-doc` | Markdown API docs → `proto/gen/` |

## 2. Where new features belong

**New API v2 method** (preferred path for new functionality):
1. Add/update the method in `proto/api/v2/<entity>.proto`
2. Run `buf generate`
3. Implement in `api/v2/<entity>_service.go`

**New REST v1 endpoint**: add to `api/v1/` only — no proto involved.

**Database changes**: add a migration in `store/db/`, add the query method in `store/<entity>.go`.

## 3. Linter rules that will fail CI

These are non-obvious and enforced; violations block merge.

**Go** (config: `.golangci.yaml`):
- `fmt.Errorf` is **forbidden** — use `github.com/pkg/errors` `Wrap`, `Wrapf`, or `Errorf` instead (enforced by `forbidigo`).
- `goimports` local prefix is `github.com/usememos/memos`. Imports must be grouped: stdlib → third-party → local. Wrong grouping fails the linter.

**TypeScript** (config: `web/.eslintrc.json`, `web/.prettierrc.js`):
- Do **not** destructure `t` from `useTranslation()`. Use `useTranslate()` from `@/utils/i18n` instead (custom ESLint rule).
- Print width is **140** characters, not the Prettier default of 80.
- `any` is **allowed** (`@typescript-eslint/no-explicit-any` is explicitly turned off in `.eslintrc.json`), but avoid it where types are knowable.

**Proto** (config: `proto/buf.yaml`):
- Run `buf lint` before committing any `.proto` change.

## 4. Proto conventions

- API package: `memos.api.v2`; store package: `memos.store`.
- Method names follow Google API style: `Create`, `List`, `Get`, `Update`, `Delete`, `Set`.
- Every gRPC method **must** have an HTTP annotation for gRPC-gateway transcoding or it will not be reachable over REST.

## 5. Verifying changes

```bash
# Backend
go mod tidy -go=1.21 # must leave no diff (CI checks this with the -go=1.21 flag)
golangci-lint run
go test ./...        # TestGetLatestVersion in server/service/version_checker makes a live HTTP call and will fail without network access — expected in offline environments

# Frontend
cd web && pnpm lint
cd web && pnpm build

# Proto
cd proto && buf lint
```

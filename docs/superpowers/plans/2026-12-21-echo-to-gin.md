# Echo to Gin Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace Echo v4 with Gin while preserving the backend's routes, response contracts, middleware behavior, and clean architecture.

**Architecture:** Port framework-facing packages in dependency order: validation, middleware, then handlers and routing. Keep infrastructure and business logic unchanged; rename imports and documentation after the Gin API is in place.

**Tech Stack:** Go 1.26, Gin, gin-contrib/cors, New Relic nrgin, go-playground/validator, zerolog, Clerk, x/time/rate, `httptest`.

**Spec:** `docs/superpowers/specs/2026-12-21-echo-to-gin-design.md`

## Global Constraints

- Run backend commands from `apps/backend`.
- Preserve existing endpoint paths, JSON success/error shapes, status codes, and auth claims keys (`user_id`, `user_role`, `permissions`).
- Do not change services, repositories, database migrations, jobs, frontend contracts, or environment-variable names.
- Rename module imports to `github.com/gulistaneraza01/go-boilerplate-gin` and remove Echo/nrecho after all call sites are ported.
- Keep changes surgical; do not add endpoints, configuration abstractions, or unrelated refactors.
- Do not commit or push; git mutations were not requested.

## Review Focus

- Malformed JSON and query/path binding failures must return a 400 envelope, never panic or expose parser internals.
- Unknown errors and panics must return a generic 500 envelope without leaking internal details.
- Forwarded IP headers from untrusted clients must not select the rate-limit identity.
- Rate limiting must remain per IP, allow bursts up to 20, return 429 above the limit, and be race-safe.
- Errors after a committed response must be logged but must not append a second JSON response.

---

### Task 1: Gin Binding and Validation

**Files:**
- Modify: `apps/backend/go.mod`, `apps/backend/go.sum`
- Modify: all Go files containing the old module import prefix
- Modify: `apps/backend/internal/validation/utils.go`
- Test: `apps/backend/internal/validation/utils_test.go`

**Interfaces:**
- Produces: `BindAndValidate(c *gin.Context, payload Validatable) error` returning `*errs.HTTPError` on binding or validation failure.
- Preserves: `Validatable`, `CustomValidationErrors`, field-level error formatting, and `IsValidUUID`.

- [ ] **Step 1: Establish the baseline and add dependencies**

Run `go test ./...`; expect the existing suite to pass. Rename the module/import prefix to `github.com/gulistaneraza01/go-boilerplate-gin`, then add Gin, `gin-contrib/cors`, and `nrgin`. Keep Echo temporarily so untouched packages still compile.

- [ ] **Step 2: Write failing validation tests**

Create table-driven `TestBindAndValidate` cases using a small validatable payload and `httptest`: valid JSON succeeds; malformed JSON returns 400; validator errors return 400 with field errors; custom validation errors return their messages. Include query/path binding coverage if supported by the existing request types.

- [ ] **Step 3: Run tests and verify the failure is framework-specific**

Run `go test ./internal/validation`; expect compile failure because `BindAndValidate` still accepts Echo context.

- [ ] **Step 4: Port binding to Gin**

Use `c.ShouldBind(payload)` so Gin selects JSON/query binding from the request. Return `errs.NewBadRequestError` with a stable, non-sensitive message on bind errors; do not split error strings by position or assert unknown validation errors. Keep existing validator/custom-error formatting.

- [ ] **Step 5: Run focused tests**

Run `go test -race ./internal/validation`; expect PASS.

### Task 2: Gin Middleware

**Files:**
- Modify: `apps/backend/internal/middleware/{global,context,tracing,request_id,auth,rate_limit}.go`
- Test: `apps/backend/internal/middleware/{global,request_id,rate_limit}_test.go`

**Interfaces:**
- Produces Gin middleware for request IDs, context logging, tracing, recovery, CORS, security headers, centralized errors, rate limiting, and Clerk auth.
- Produces: `GlobalErrorHandler(err error, c *gin.Context)` and `ErrorHandler() gin.HandlerFunc`.
- Produces: `(*RateLimitMiddleware).Limit(limit rate.Limit) gin.HandlerFunc` using per-IP limiters with idle-entry cleanup.
- Preserves: `GetRequestID`, `GetLogger`, `GetUserID`, and `RequireAuth` behavior adapted to Gin.

- [ ] **Step 1: Write failing middleware tests**

Add `TestRequestID` for generated/preserved IDs, `TestGlobalErrorHandler` for application/unknown errors and committed responses, `TestRecovery` for a generic 500 envelope, `TestCORS` for allowed-origin preflight, and `TestRateLimit` for independent IPs, burst limit, 429 envelope, and concurrent requests.

- [ ] **Step 2: Run tests and verify compile failure**

Run `go test ./internal/middleware`; expect failures because the new Gin interfaces/tests are not implemented.

- [ ] **Step 3: Port middleware with minimal behavior changes**

Replace Echo context access with Gin keys, request replacement with `c.Request = c.Request.WithContext(...)`, and downstream execution with `c.Next()`. Use `nrgin.Middleware`. Render collected errors after `c.Next`; map SQL errors through `sqlerr.HandleError`, keep internal messages generic, and check `c.Writer.Written()` before JSON. Implement recovery through the same error renderer. Use configured CORS origins and preserve current secure-header behavior.

- [ ] **Step 4: Implement the per-IP limiter**

Use `x/time/rate` with a mutex-protected map keyed by `c.ClientIP()`, burst 20, and periodic idle-entry cleanup. On denial, record existing metrics/logs and attach a 429 `HTTPError`; do not introduce a distributed-limit abstraction.

- [ ] **Step 5: Run focused tests**

Run `go test -race ./internal/middleware`; expect PASS.

### Task 3: Typed Handlers and Router

**Files:**
- Modify: `apps/backend/internal/handler/{base,health,openapi}.go`
- Modify: `apps/backend/internal/validation/utils.go` only if Task 1 needs a binding adjustment discovered here
- Modify: `apps/backend/internal/router/{router,system}.go`
- Test: `apps/backend/internal/handler/base_test.go`, `apps/backend/internal/router/router_test.go`

**Interfaces:**
- Produces: typed `HandlerFunc`/`HandlerFuncNoContent` using `*gin.Context`; `Handle`, `HandleFile`, and `HandleNoContent` return `gin.HandlerFunc`.
- Produces: `NewRouter(...) *gin.Engine` using existing constructor inputs.
- Preserves: response-handler operations and New Relic attributes; `/status`, `/docs`, `/static/*filepath`, and `/api/v1`.

- [ ] **Step 1: Write failing handler/router tests**

Test typed JSON success, validation failure, no-content, file headers/body, and application-error rendering. Test unmatched routes return the existing 404 envelope and that direct client IPs ignore spoofed `X-Forwarded-For`; avoid live database/Redis dependencies.

- [ ] **Step 2: Run tests and verify compile failure**

Run `go test ./internal/handler ./internal/router`; expect failures against the remaining Echo signatures.

- [ ] **Step 3: Port typed handlers**

Adapt JSON, no-content, HTML, binary/file, path (`c.FullPath()`), request, and response APIs. Wrapper handlers attach returned errors with `c.Error` and abort; successful responses retain their existing status codes and bodies. Health checks use `c.Request.Context()` for timeouts rather than detached backgrounds.

- [ ] **Step 4: Port router setup**

Use `gin.New()` with explicit middleware, register centralized errors and `NoRoute`, preserve system/versioned routes, and call `SetTrustedProxies` with loopback/private CIDRs while handling its startup error. Order logging outside the error renderer so it observes final response status.

- [ ] **Step 5: Run focused tests**

Run `go test -race ./internal/handler ./internal/router`; expect PASS.

### Task 4: Remove Echo and Verify the Boilerplate

**Files:**
- Modify: `apps/backend/go.mod`, `apps/backend/go.sum`
- Modify: `README.md`, `CLAUDE.md`, `apps/backend/README.md`, `.serena/project.yml`, `.serena/memories/{core,tech_stack}.md`

- [ ] **Step 1: Update names and remove old dependencies**

Change user-facing Echo/module references to Gin/`go-boilerplate-gin`. Run `go mod tidy`; confirm no source, module, or documentation references to Echo/nrecho remain except historical plan/spec text.

- [ ] **Step 2: Format and run the complete verification suite**

Run `gofmt`/`go fmt ./...`, `go test -race ./...`, `go test -cover ./...`, `go vet ./...`, and `go build ./...`; expect all to pass. Run `golangci-lint run ./...` if the v2-compatible binary is installed; otherwise report it as not run.

- [ ] **Step 3: Review the final diff**

Check that every changed line supports the Gin port, no secrets were added, old dependencies are gone, and the diff contains no unrelated frontend or infrastructure changes. Report test results and any checks that could not run.

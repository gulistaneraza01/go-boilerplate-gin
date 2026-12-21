# Echo to Gin Design

**Intent:** Convert the existing Echo v4 backend to Gin without changing its API behavior or application architecture.

**Goals:**
- Replace Echo in routing, typed handlers, request validation, and middleware.
- Preserve `/status`, `/docs`, `/static`, `/api/v1`, JSON error responses, Clerk auth, New Relic tracing, CORS, security headers, request IDs, logging, and the 20 req/s per-IP rate limit.
- Rename the Go module and user-facing documentation from `go-boilerplate-echo` to `go-boilerplate-gin`.
- Add focused HTTP tests and verify formatting, tests with race detection, vet, and build.

**Non-goals:** No changes to services, repositories, models, jobs, database behavior, frontend contracts, or deployment topology. No architectural rewrite or new endpoints.

**Approaches considered:**
1. **Focused port (approved):** Replace only framework-specific code and dependencies. Lowest churn and preserves the existing clean architecture.
2. **Full Gin-template rewrite:** Rejected because it would reorganize working infrastructure without improving the requested conversion.

**Implementation decisions:**
- Use `gin.Engine`, `gin.Context`, and `gin.HandlerFunc`; use `gin.New()` so logging and recovery remain explicitly configured.
- Use Gin binding plus the existing `Validatable` contract and error envelope.
- Collect handler errors through `c.Error`, render them centrally, and avoid writing twice after a response is committed.
- Use New Relic's `nrgin` integration, `gin-contrib/cors`, and the existing `x/time/rate` dependency for an in-memory per-IP limiter.
- Trust forwarded IP headers only from loopback and private-network proxies.
- Keep the rate limiter per instance, matching the current Echo behavior; use Redis-backed limiting only if a shared multi-replica limit is needed later.

**Verification:** Focused `httptest` tests for binding, errors, recovery, request IDs, CORS, rate limiting, and unmatched routes; then `go test -race ./...`, `go vet ./...`, and `go build ./...` from `apps/backend`.

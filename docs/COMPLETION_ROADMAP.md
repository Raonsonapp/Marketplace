# YouShop / TajikShop — Completion Roadmap

This roadmap is based on the repository state inspected on 2026-12-27.
It is deliberately additive: existing mobile, API, database, deployment, and
branding files remain the source of truth and must not be replaced wholesale.

## Baseline audit

- Repository: `Raonsonapp/Marketplace`, default branch: `main`.
- Current tree: 723 entries.
- Mobile: Flutter application exists under `apps/mobile`.
- Backend: Go 1.25 / Gin API exists under `services/api`.
- Database: PostgreSQL migrations 0001–0008 exist in both the infrastructure
  migration directory and the API migration directory.
- Existing completed work documented in `PROJECT_STATE.md`: mobile foundation,
  core commerce flows, promotions, reviews, notifications REST endpoints,
  support chat, cargo forwarding, and Android build CI.
- There is currently no `apps/admin` directory.
- The live router in `services/api/internal/httpserver/router.go` currently
  exposes only these admin/operator routes:
  - `GET /api/v1/admin/cargo`
  - `PATCH /api/v1/admin/cargo/:id`
  - `PUT /api/v1/admin/cargo/tariffs/:destination`
  guarded by `admin` or `store_manager`.
- The architecture/API documentation describes a broader admin surface
  (products, categories, stores, inventory, orders, users, promotions,
  reviews, support, dashboard statistics), but those routes are not wired
  into the current router. Do not build a dashboard that assumes they exist.
- Notifications currently have REST list/preferences/device-registration
  endpoints, but mobile FCM token registration and actual push delivery are
  not wired end-to-end.
- The payment abstraction currently has cash-on-delivery only; no online
  provider has been selected or integrated.

## Delivery principles

1. Work on `feature/full-marketplace-completion`; do not commit directly to
   `main`.
2. Preserve existing files and behavior. Prefer small additive changes and
   focused edits.
3. Never trust client-submitted price, stock, discount, bonus balance, role,
   or payment status. Recompute financial values on the server inside
   transactions.
4. Every admin endpoint must use authentication, explicit RBAC, ownership or
   store scoping where applicable, input validation, pagination, and audit
   logging for mutations.
5. No real credentials, signing keys, OTPs, or customer data in Git.
6. Run the relevant Go, Flutter, and CI checks after each implementation stage.
   Do not claim device, production, or payment-provider verification unless it
   was actually performed.

## Phased implementation plan

### Stage 1 — Admin API foundation and contract alignment
- Reconcile `docs/API_SPEC.md`, `packages/shared/openapi.yaml`, and the
  actual Gin router.
- Implement and test the missing admin API surface in vertical slices:
  dashboard statistics; product/category/store/inventory management; order
  operations; user administration; promotion management; review moderation;
  support operations.
- Apply `admin` / `store_manager` RBAC with store-level scope for managers.
- Write audit-log records for sensitive admin mutations.
- Add API integration tests for forbidden roles, ownership/scope boundaries,
  validation failures, pagination, and successful mutations.

**Acceptance:** every documented admin endpoint is either implemented and
covered by tests or explicitly marked unsupported in the API contract.

### Stage 2 — Admin web application
- Create `apps/admin` as a separately buildable web client.
- Implement secure sign-in using the existing supported auth flow; do not
  invent an admin bypass or expose service credentials in the browser.
- Add dashboard, catalog, stores/inventory, orders, customers, promotions,
  reviews, support, and cargo screens, each backed only by implemented API
  endpoints.
- Include loading, empty, error, permission-denied, and confirmation states.
- Add responsive layout, Tajik and Russian localization, and accessible forms.

**Acceptance:** production build succeeds; role-based navigation and API
authorization agree; no screen uses mock data as if it were live data.

### Stage 3 — Mobile/backend end-to-end validation
- Run the existing app against a real staging backend and managed test
  database.
- Verify sign-in/session refresh, catalog, search, cart, checkout, order
  lifecycle, favorites, loyalty, promotions, reviews, support, cargo, uploads,
  and account deletion.
- Record device/OS, environment, test account role, and results without
  including personal data or secrets.

**Acceptance:** reproducible staging checklist with pass/fail evidence.
This stage requires an Android device or emulator and staging credentials.

### Stage 4 — Push notifications
- Add an FCM sender behind the existing notifier abstraction.
- Wire Flutter `firebase_messaging`, permission handling, token refresh,
  device registration, logout/token removal, and notification deep links.
- Keep REST notifications usable when push is unavailable.
- Add tests for invalid tokens, retries, and user/device ownership.

**Acceptance:** a test push reaches a registered staging device and does not
leak one user's notification to another.

### Stage 5 — Payments and financial operations
- First choose a payment provider that is legally and operationally available
  in Tajikistan and document its settlement, fees, refunds, webhook signing,
  and sandbox support.
- Implement the provider behind `payment.Provider`; never store card data.
- Verify webhook signatures, idempotency, order/payment state transitions,
  refunds, reconciliation, and failure recovery.
- Keep cash-on-delivery available.

**Acceptance:** sandbox payment, duplicate webhook, failed payment, refund,
and reconciliation tests pass. Live payments require the user's provider
account and secrets, which must be configured outside Git.

### Stage 6 — Quality, security, and release readiness
- Expand backend unit/integration tests and Flutter unit/widget tests.
- Add admin web lint/typecheck/build tests and CI workflow.
- Verify migrations from an empty database and safe rollback strategy.
- Review rate limits, CORS, headers, secrets, upload validation, logs, RBAC,
  dependency vulnerabilities, backup/restore, and operational monitoring.
- Configure real Android upload signing and Play listing assets only after
  the owner supplies and securely configures the signing material.
- Run release builds and staging smoke tests.

**Acceptance:** all CI jobs green, release artifact generated, security checklist
reviewed, and external setup items clearly identified.

## Current execution status

- [x] Repository and default branch access verified.
- [x] Existing tree and project-state documentation reviewed.
- [x] Actual admin routes compared with documented admin API surface.
- [x] Isolated working branch created: `feature/full-marketplace-completion`.
- [ ] Admin API foundation and contract reconciliation.
- [ ] Admin web application.
- [ ] Mobile/backend staging validation.
- [ ] Push delivery.
- [ ] Online payment provider integration.
- [ ] Full quality and release-readiness gate.

## External prerequisites (must not be guessed)

- Staging API/database and test accounts for each role.
- Firebase project configuration and FCM service credentials for push.
- A selected, supported payment provider and its sandbox credentials.
- Android upload keystore and Play Console access for final publication.
- A reachable public domain/origin for the admin web application.

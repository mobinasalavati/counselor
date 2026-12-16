# Repository Guidelines

## Project Structure & Module Organization

- `backend/cmd/server/` contains the Go entry point; `backend/internal/` holds API, authentication, planning, analytics, and AI packages.
- `backend/db/migrations/` contains sequential Goose migrations; `backend/db/queries/` feeds sqlc, which generates `backend/internal/store/`.
- `frontend/src/` contains the React/TypeScript app: counselor features in `features/`, student screens in `student/`, shared UI in `components/`, API clients in `api/`, and styles in `styles.css`. Tests sit beside source files; shared helpers live in `src/test/`.
- `nginx/`, `backup/`, and `scripts/` contain deployment configuration and operational checks. Design specifications and delivery plans live in `docs/superpowers/`.

## Build, Test, and Development Commands

Run from the repository root unless noted. Docker Compose v2 avoids host Go/Node dependencies.

```sh
cp .env.example .env
docker compose -f docker-compose.dev.yml up --build
```

This starts PostgreSQL, the hot-reloading backend (`:8080`), and Vite (`:5173`); migrations run automatically.

- Targeted backend tests: `docker compose -f docker-compose.dev.yml run --rm backend go test ./internal/auth -count=1` (replace the package as needed).
- Targeted frontend tests: `docker compose -f docker-compose.dev.yml run --rm --no-deps frontend npm test -- src/lib/jalali.test.ts`.
- Frontend checks: use the same frontend Compose prefix with `npm run typecheck`, `npm run lint`, or `npm run build` (outputs `frontend/dist/`).
- Regenerate database code after SQL changes: `docker compose -f docker-compose.dev.yml run --rm --no-deps backend go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.27.0 generate`. Commit generated changes.

## Coding Style & Naming Conventions

Use `gofmt` for Go. Match TypeScript's existing two-space indentation, single quotes, and semicolons; use PascalCase component names. Biome enforces recommended lint rules; its formatter is disabled. Preserve Persian right-to-left layouts and existing date-conversion helpers.

## Testing Guidelines

Go tests use `*_test.go`; frontend tests use `*.test.ts(x)` with Vitest, jsdom, and Testing Library. Integration tests require `TEST_DATABASE_URL` and create disposable databases. Add constraint-violation tests for schema rules. No numeric coverage threshold is configured. Run only affected tests; run the full suite only when explicitly requested.

## Commit & Pull Request Guidelines

Follow history's Conventional Commit style: `feat(web): ...`, `fix(ops): ...`, or `docs(plan): ...`. PRs should describe behavior changes, link relevant issues/plans, list verification performed, and include screenshots for UI changes. Explain migration and configuration impacts.

## Security & Agent Instructions

Keep `.env`, credentials, student tokens/PINs, and `backup/secrets/` out of commits and logs. Use non-Astra subagent models with suitable reasoning effort; invoking or delegating to Astra requires explicit prior user approval.

---
name: nextjs-frontend
description: Conventions for the Next.js app in web/ — routing, server and client components, data fetching, API client, state, forms, testing. Use whenever creating or changing anything in web/.
---

# Next.js frontend

Next.js 16 (App Router, `next build --webpack`), React 19, TypeScript strict, Tailwind 3, shadcn/ui + Radix, pnpm. Read `ui-ux-design` before changing anything visual.

## Routing
- `src/app/(marketing)` — public site. `src/app/(workspace)/[organizationSlug]/<module>` — the CRM (spec §55.1). Module metadata is in `src/constants/workspace.ts`; add the module there first.
- `src/proxy.ts` redirects requests without the `sf_session` cookie to `/login?next=`; the API decides access. Status codes must be decided in the proxy or before streaming starts — `notFound()` inside a streamed layout returns 200.
- Every workspace route provides loading, empty, error and permission-denied states (§55.7). Use `error.tsx` and `loading.tsx` inside the segment, not at the app root.

## Data
- Client components call the API through `api` in `src/lib/api/client.ts` (openapi-fetch typed from `contracts/openapi.yaml`; regenerate with `make openapi`) via the same-origin proxy `/api/v1/*`. Wrap calls in `unwrap`/`unwrapList`; errors are `ApiError` with the problem `code`, `requestId` and `fieldErrors`. Server components may use `apiGet` from `src/lib/crm-api.ts`.
- Client server-state uses TanStack Query (provider in `components/providers/app-providers.tsx`). Query keys start with the organization: `["org", orgId, "leads", filters]`. Invalidate or update caches after mutations and SSE events.
- Zustand (`src/stores`) only for UI preferences (sidebar, inbox layout, editor scratch state). Never copy CRM records into it.
- Credentials: HttpOnly cookies set by the API. Never put tokens in localStorage, sessionStorage or client-readable cookies.
- Frontend permission checks are cosmetic; the backend is authoritative.

## Forms
React Hook Form + Zod resolver. Map API `VALIDATION_ERROR.details[].field` onto form fields. Send `Idempotency-Key` on create/payment mutations. Disable submit while pending; show the API `request_id` on unexpected errors.

## Libraries by feature
Install only when the feature is built: TanStack Table (lists), React Hook Form + @hookform/resolvers (forms), dnd-kit (pipeline board, optimistic move + rollback on `VERSION_CONFLICT`), React Flow / @xyflow (workflow builder), FullCalendar (calendar), Recharts (reports).

## Code style
- Server components by default; `"use client"` only where state, effects or browser APIs are needed, as low in the tree as possible.
- `import "server-only"` in modules that read server env or call the API with credentials.
- Format money with `Intl.NumberFormat("en-KE", { style: "currency", currency })` from minor units; dates in the organization timezone (default Africa/Nairobi).
- No `any`. Lint must be error-free.

## Tests
- Vitest (`tests/unit`) for logic, schemas and components with Testing Library.
- Playwright (`tests/e2e`) runs against a production build on desktop and Pixel 7 projects. Prefer role- and label-based locators; if an element can't be found by role, fix its accessibility rather than the selector.

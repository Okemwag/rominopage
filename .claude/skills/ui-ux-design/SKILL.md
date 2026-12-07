---
name: ui-ux-design
description: SalesFlow's visual language and UX rules — preserving the existing dark design, component patterns, copy tone, accessibility and CRM interaction design. Use before designing or changing any page, component, copy or layout in web/.
---

# UI and UX design

## Preserve the established look
The marketing site keeps its original design; change wording and individual components, not the visual language. Do not restyle it without the owner asking.
- Dark theme only on marketing. In `globals.css`, `:root` holds the dark palette and is declared after `.dark`, so it always wins. Don't "fix" this ordering without a deliberate theme project.
- Typography: Satoshi (`font-heading`); emphasis words in section titles use `font-subheading italic` (e.g. "Every lead, from first message to *paid invoice*").
- Accents: sky→blue gradients (`from-sky-400 to-blue-600`), blurred blue glows (`blur-[8rem]`/`[10rem]`), `MagicCard` hover gradients `#38bdf8 → #3b82f6`, orbiting circles and ripple in hero/integration, particles in the CTA.
- Motion: wrap blocks in `components/global/container.tsx` (fade-up on view) with staggered `delay`. Respect `prefers-reduced-motion`.
- Buttons: `default`/`white` for primary on dark, `blue` for the main conversion action, `ghost` for nav.
- Removed shadcn components (accordion, tabs, table, …) can be re-added with `pnpm dlx shadcn@latest add <name>` when a feature needs them.
- Workspace (product UI) uses the same tokens plus `brand`, `success`, `warning`, `info`, `danger`. It is denser and calmer: no glows or particles in the product.

## Copy
- Plain, concrete, outcome-first: "Never lose another lead", not "AI-powered synergy".
- Kenyan/African context: KSh/KES, M-Pesa, WhatsApp, local industries. Use sentence case for UI labels and Title Case only where the original design does (feature cards, plan buttons).
- Never invent customer logos, testimonials, statistics or certifications. Sample data must be labeled ("Illustrative figures with sample data").
- Prices and commitments must match spec §28 and be marked preliminary until finalized.

## CRM UX principles
- Speed to first response is the product. The next action (reply, call, assign) is always one click from any lead or conversation.
- Show ownership and SLA state everywhere: who owns it, how long since the last customer message, what is overdue.
- Every list: search, filters, saved views, keyboard navigation, sticky header, empty state with the next step, skeletons while loading.
- Destructive or external actions (send to customer, merge, void invoice, start campaign) need confirmation that states the consequence. Messages blocked by policy explain why (e.g. outside the 24-hour WhatsApp window, use a template).
- Optimistic UI only where rollback is cheap (stage moves, tags), with a toast on rollback.
- Mobile first for reps: the inbox and lead detail must work one-handed at 360px width; tap targets ≥ 44px.

## Accessibility (WCAG 2.2 AA, spec §55.7)
- Semantic landmarks, one `h1` per page, headings in order, `aria-labelledby` on sections.
- Every interactive element reachable and operable by keyboard with a visible focus ring; icon-only buttons have `aria-label`; toggles use `role="switch"` + `aria-checked`.
- Text contrast ≥ 4.5:1 (3:1 for large text); never rely on color alone for status — pair it with an icon or label.
- Respect reduced motion; no content that flashes.

## Checking your work
Run the API, the worker and the web app (see README), sign up and create an organization, then take Playwright screenshots at 1440×900 and 390×844, and look at them before reporting. Check overflow on long KES amounts and long names.

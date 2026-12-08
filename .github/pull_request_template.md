## What and why
<!-- The change, and the backlog row / SPEC section it implements. -->

## How it was verified
<!-- Commands run and their result (engineering-workflow skill: definition of done). -->

## Security checklist
- [ ] No secrets, keys or `.env` files added (the pre-commit hook and gitleaks check this).
- [ ] New tenant data goes through `database.InTenantTx`, with RLS and a two-tenant test.
- [ ] Inputs are validated; errors don't leak internals; nothing sensitive is logged.
- [ ] New dependencies are needed, maintained and permissively licensed (CI's licence gate).
- [ ] **Trust boundaries:** does this add or change a public endpoint, webhook, integration, permission, personal-data table, file handling, outbound HTTP, pipeline or infrastructure?
  - [ ] No.
  - [ ] Yes, and `docs/security/threat-model.md` is updated (rows: …).

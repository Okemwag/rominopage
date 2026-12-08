# Security champions

A security champion is an engineer on a product team who keeps security in the team's daily work: someone teammates ask first, not a gatekeeper. Today the project is small, so the champion and the code owner are the same person; the role is written down so it scales as the team grows.

## The role (about 10% of a week)
- **Design:** runs the 15-minute threat-model session (`threat-model.md`) for features that touch a trust boundary.
- **Review:** is a required reviewer, through `.github/CODEOWNERS`, for auth, tenancy, webhooks, migrations, `.github/` and `infrastructure/`.
- **Triage:** looks at new code-scanning alerts, Dependabot PRs and Falco alerts each week; fixes, or suppresses narrowly with a reason and expiry (security-scanning skill).
- **Learn and share:** brings one lesson a month to the team (a finding, an incident, a new attack technique).
- **Escalate:** pulls in the incident process (`docs/runbooks/incident.md`) when something looks wrong.

## Champions
| Team | Champion | Since |
|---|---|---|
| Core (backend, web, platform) | Code owner (see `.github/CODEOWNERS`) | 2026-12 |

## Growing the program
- New engineers pair with a champion on their first change that touches a boundary.
- When a team reaches about five engineers, it nominates its own champion.
- Champions meet monthly to review the threat model's open risks and the scanner suppression list (each suppression has an expiry; expired ones fail CI).

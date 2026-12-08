# Security policy

## Reporting a vulnerability
Please report vulnerabilities privately through GitHub's **Report a vulnerability** button (Security → Advisories) on this repository. Do not open a public issue.

Include what you found, how to reproduce it, and the impact you expect. We aim to acknowledge within 2 business days and to agree on a fix timeline within 7 days. We will credit you if you wish.

## Scope
In scope: this repository's code, its deployment configuration, and SalesFlow environments we operate. Out of scope: denial of service, social engineering, and findings in third-party services we don't control (report those to the vendor).

## How we handle it
Triage follows `docs/runbooks/incident.md`. Personal-data breaches are notified under the Kenya Data Protection Act as described there.

## How security is built in
See `docs/security/` (threat model, security champions) and ADR 0009/0010 for the pipeline, supply-chain and runtime controls.

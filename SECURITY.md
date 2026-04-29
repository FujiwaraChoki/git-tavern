# Security Policy

GitTavern is pre-1.0 infrastructure software. Please do not run it as a public
multi-tenant forge without reviewing the security model and deployment
environment.

## Reporting Vulnerabilities

Please report vulnerabilities privately to `security@gittavern.dev`.

Include:

- A short description of the issue.
- Reproduction steps or a proof of concept.
- The affected commit/version.
- Any suggested mitigation.

Please avoid public disclosure until there has been a reasonable chance to
triage and ship a fix.

## Current Security Notes

- Repository authorization is enforced for web, SSH Git, and smart HTTP Git.
- Private repository misses intentionally return a generic 404.
- Sessions store token hashes, not raw tokens.
- Runner jobs execute repository-controlled code. Treat runners as untrusted
  workload infrastructure and isolate them accordingly.
- Local development email falls back to PostgreSQL `email_outbox`; production
  delivery requires a verified Resend sending domain.

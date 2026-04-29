# Release Checklist

Use this before tagging an open-source release.

## Preflight

- [ ] Rotate any secrets that were used during development.
- [ ] Verify `gittavern.dev` is configured as a Resend sending domain.
- [ ] Confirm `.env`, `.gittavern-data/`, `.omx/`, `.playwright-mcp/`, `dist/`,
      screenshots, and logs are not staged.
- [ ] Run `make test`.
- [ ] Run `make build`.
- [ ] Start from a clean database and complete the smoke test:
  - sign up
  - verify email or confirm outbox fallback
  - add SSH key
  - create repository
  - push over SSH
  - open issue
  - open PR
  - run workflow
  - merge PR

## Tagging

```sh
git tag -a v0.1.0 -m "GitTavern v0.1.0"
git push origin v0.1.0
```

## Release Notes

Mention that this is an alpha release intended for local development and
evaluation, not production multi-tenant hosting.

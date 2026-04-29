# Contributing

Thanks for taking a look at GitTavern. This project is early, so small,
well-scoped changes are easiest to review.

## Development

```sh
cp .env.example .env
make db-up
make run
```

In another shell:

```sh
make test
make build
```

GitTavern stores forge metadata in PostgreSQL and bare Git repositories under
`.gittavern-data/`. Do not commit `.env`, `.gittavern-data/`, screenshots, or
generated binaries.

## Pull Requests

- Open an issue for large design changes before implementing them.
- Keep PRs focused on one feature or bug fix.
- Add or update tests when behavior changes.
- Run `gofmt`, `make test`, and `make build` before asking for review.
- Never include real API keys, private SSH keys, database dumps, or user data.

## Code Style

- Prefer explicit SQL through the existing store layer.
- Keep Git object storage as bare repositories on disk unless a change is
  specifically about storage architecture.
- Use native Git plumbing for transport and repository operations.
- Keep web UI changes consistent with the current compact, text-forward style.

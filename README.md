# GitTavern

GitTavern is a Git-compatible forge prototype: create repositories in the
browser, push with normal Git over SSH or smart HTTP, review pull requests, and
run lightweight CI workflows.

This is an alpha project. It is useful for local development, demos, and design
iteration, but it is not ready to run as a public multi-tenant forge without a
security and operations review.

## Features

- PostgreSQL-backed users, sessions, repositories, issues, pull requests, and
  organization metadata
- Git over SSH and smart HTTP using native Git plumbing
- Repository browser, commit history, file viewer, and Pierre Diffs-powered
  patch rendering
- Pull request comments, reviews, inline comments, branch protection, stale
  review dismissal, and multiple merge methods
- Organizations, invitations, team permissions, and audit events
- Webhooks with signed delivery and delivery logs
- Email verification, password reset, TOTP, session management, and Resend
  email delivery with local outbox fallback
- GitHub import for repositories plus issues, PR shells, labels, milestones,
  and releases
- GitHub Actions-style workflow subset with self-hosted runner agent, live
  logs, artifacts, secrets, matrix jobs, cancellation, and commit statuses

## Run

```sh
cp .env.example .env
make db-up
make run
```

The server starts:

- Web UI: http://localhost:8080
- Git SSH: `ssh://git@localhost:2222/{owner}/{repo}.git`
- Git HTTP: `http://localhost:8080/git/{owner}/{repo}.git`
- PostgreSQL: `postgres://gittavern:gittavern@127.0.0.1:55432/gittavern?sslmode=disable`
- Bare Git repos: `.gittavern-data/repositories/`

GitTavern requires PostgreSQL. Edit `.env` or set `DATABASE_URL` explicitly for
a different database:

```sh
export DATABASE_URL="postgres://user:pass@host:55432/gittavern?sslmode=disable"
```

## Development

```sh
make test
make build
```

Useful local files:

- `.env.example`: configuration template
- `.env`: local secrets and overrides, ignored by Git
- `.gittavern-data/`: local Git repository storage, ignored by Git
- `infra/docker-compose.yml`: local PostgreSQL

## First Push

1. Open http://localhost:8080 and create an account.
2. Add your SSH public key in **SSH keys**.
3. Create a repository such as `acme/demo`.
4. In any local Git repository, add GitTavern as a remote:

```sh
git remote add tavern ssh://git@localhost:2222/acme/demo.git
git push tavern main
```

5. Refresh the repository page in GitTavern to browse files and commits.

Git transport requires a registered SSH key. Repositories are private by default
in this v0: the account that owns the repository can fetch and push over SSH.

For smart HTTP Git, create a personal access token in **settings → tokens** and
use it as the password:

```sh
git clone http://localhost:8080/git/acme/demo.git
```

Protected branches reject direct pushes over both SSH and HTTP when the branch
rule requires pull requests.

## CI Workflows

GitTavern runs simple push workflows from:

- `.gittavern/workflows/*.yml`
- `.github/workflows/*.yml`

Supported workflow shape:

```yaml
name: ci
on: push
jobs:
  test:
    runs-on: tavern-linux-small
    steps:
      - uses: actions/checkout@v4
      - name: test
        run: go test ./...
```

Repo admins can add workflow secrets in **repo → secrets**. Secrets are injected
as environment variables and masked in logs. Steps can write files into
`$GITTAVERN_ARTIFACTS_DIR`; GitTavern records those artifacts on the workflow
run page. Runs can be manually dispatched from the Actions page, then rerun or
cancelled from the Actions detail page.

By default jobs run as local shell commands. Set `GITTAVERN_RUNNER_DOCKER=1` to
run steps inside Docker:

```sh
export GITTAVERN_RUNNER_DOCKER=1
export GITTAVERN_RUNNER_DOCKER_IMAGE=alpine:3.20
```

## Self-Hosted Runner Agent

Repo admins can create runner registration tokens in **repo → runners**. Start
an agent with:

```sh
make build
GITTAVERN_URL=http://127.0.0.1:8080 \
GITTAVERN_RUNNER_TOKEN=gtr_xxxxxxxxx \
./dist/gittavern-runner start
```

The agent registers once, receives an agent token, polls GitTavern for queued
jobs, sends heartbeats while executing, and posts logs/artifacts back to the
server. Queued jobs are matched to runner labels from `runs-on`; for example,
`runs-on: [self-hosted, linux]` waits for an agent with both labels. When a repo
has a registered runner, push workflows are queued for agents instead of running
inside the web process. Without a registered runner, local dev falls back to the
inline runner.

The next milestone is runner groups, richer review diffs, and production
operability.

Email is sent through Resend when `RESEND_API_KEY` is set:

```sh
export RESEND_API_KEY=re_xxxxxxxxx
export GITTAVERN_EMAIL_FROM="GitTavern <noreply@gittavern.dev>"
export GITTAVERN_BASE_URL="https://gittavern.example.com"
```

Without `RESEND_API_KEY`, GitTavern records emails in the PostgreSQL
`email_outbox` table so local development stays deterministic.

The `GITTAVERN_EMAIL_FROM` domain must be verified in Resend before real email
delivery works.

## Security

Please report vulnerabilities privately. See [SECURITY.md](SECURITY.md).

## Contributing

Contributions are welcome while the project is young. See
[CONTRIBUTING.md](CONTRIBUTING.md).

## License

MIT. See [LICENSE](LICENSE).

## Trademarks

GitTavern is not affiliated with the Git project, GitHub, GitLab, Gitea, or
Forgejo. See [TRADEMARKS.md](TRADEMARKS.md).

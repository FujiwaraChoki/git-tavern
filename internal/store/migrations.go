package store

import "context"

const schemaSQL = `
CREATE TABLE IF NOT EXISTS schema_migrations (
	version integer PRIMARY KEY,
	applied_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS json_imports (
	name text PRIMARY KEY,
	imported_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS users (
	id bigserial PRIMARY KEY,
	username text NOT NULL,
	email text NOT NULL,
	password_hash text NOT NULL,
	email_verified_at timestamptz,
	email_notifications_enabled boolean NOT NULL DEFAULT true,
	totp_secret text NOT NULL DEFAULT '',
	totp_enabled_at timestamptz,
	profile_picture_url text NOT NULL DEFAULT '',
	created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS users_username_lower_key ON users (lower(username));
CREATE UNIQUE INDEX IF NOT EXISTS users_email_lower_key ON users (lower(email));
ALTER TABLE users ADD COLUMN IF NOT EXISTS email_verified_at timestamptz;
ALTER TABLE users ADD COLUMN IF NOT EXISTS email_notifications_enabled boolean NOT NULL DEFAULT true;
ALTER TABLE users ADD COLUMN IF NOT EXISTS totp_secret text NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS totp_enabled_at timestamptz;
ALTER TABLE users ADD COLUMN IF NOT EXISTS profile_picture_url text NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS sessions (
	id bigserial PRIMARY KEY,
	token_hash text NOT NULL UNIQUE,
	user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	user_agent text NOT NULL DEFAULT '',
	ip_address text NOT NULL DEFAULT '',
	expires_at timestamptz NOT NULL,
	created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS sessions_user_id_idx ON sessions (user_id);
CREATE INDEX IF NOT EXISTS sessions_expires_at_idx ON sessions (expires_at);
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS user_agent text NOT NULL DEFAULT '';
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS ip_address text NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS email_verification_tokens (
	id bigserial PRIMARY KEY,
	user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	token_hash text NOT NULL UNIQUE,
	token_prefix text NOT NULL,
	expires_at timestamptz NOT NULL,
	used_at timestamptz,
	created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS email_verification_tokens_user_id_idx ON email_verification_tokens (user_id);

CREATE TABLE IF NOT EXISTS password_reset_tokens (
	id bigserial PRIMARY KEY,
	user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	token_hash text NOT NULL UNIQUE,
	token_prefix text NOT NULL,
	expires_at timestamptz NOT NULL,
	used_at timestamptz,
	created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS password_reset_tokens_user_id_idx ON password_reset_tokens (user_id);

CREATE TABLE IF NOT EXISTS ssh_keys (
	id bigserial PRIMARY KEY,
	user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	name text NOT NULL,
	authorized_key text NOT NULL,
	fingerprint text NOT NULL UNIQUE,
	created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ssh_keys_user_id_idx ON ssh_keys (user_id);

CREATE TABLE IF NOT EXISTS repositories (
	id bigserial PRIMARY KEY,
	owner_user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	owner_name text NOT NULL,
	name text NOT NULL,
	description text NOT NULL DEFAULT '',
	disk_path text NOT NULL,
	visibility text NOT NULL DEFAULT 'private',
	created_at timestamptz NOT NULL DEFAULT now(),
	CONSTRAINT repositories_visibility_check CHECK (visibility IN ('private', 'public'))
);
CREATE UNIQUE INDEX IF NOT EXISTS repositories_owner_name_lower_key ON repositories (lower(owner_name), lower(name));
CREATE INDEX IF NOT EXISTS repositories_owner_user_id_idx ON repositories (owner_user_id);

CREATE TABLE IF NOT EXISTS organizations (
	id bigserial PRIMARY KEY,
	name text NOT NULL,
	display_name text NOT NULL DEFAULT '',
	created_by_user_id bigint NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
	created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS organizations_name_lower_key ON organizations (lower(name));

CREATE TABLE IF NOT EXISTS organization_members (
	id bigserial PRIMARY KEY,
	org_id bigint NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	role text NOT NULL,
	created_at timestamptz NOT NULL DEFAULT now(),
	CONSTRAINT organization_members_role_check CHECK (role IN ('member', 'admin', 'owner')),
	UNIQUE (org_id, user_id)
);
CREATE INDEX IF NOT EXISTS organization_members_user_id_idx ON organization_members (user_id);

CREATE TABLE IF NOT EXISTS organization_invitations (
	id bigserial PRIMARY KEY,
	org_id bigint NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	email text NOT NULL,
	role text NOT NULL DEFAULT 'member',
	token_hash text NOT NULL UNIQUE,
	token_prefix text NOT NULL,
	invited_by_user_id bigint NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
	accepted_by_user_id bigint REFERENCES users(id) ON DELETE SET NULL,
	expires_at timestamptz NOT NULL,
	accepted_at timestamptz,
	created_at timestamptz NOT NULL DEFAULT now(),
	CONSTRAINT organization_invitations_role_check CHECK (role IN ('member', 'admin', 'owner'))
);
CREATE INDEX IF NOT EXISTS organization_invitations_org_id_idx ON organization_invitations (org_id);

CREATE TABLE IF NOT EXISTS organization_teams (
	id bigserial PRIMARY KEY,
	org_id bigint NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	name text NOT NULL,
	description text NOT NULL DEFAULT '',
	created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS organization_teams_org_id_idx ON organization_teams (org_id);
CREATE UNIQUE INDEX IF NOT EXISTS organization_teams_org_name_lower_key ON organization_teams (org_id, lower(name));

CREATE TABLE IF NOT EXISTS organization_team_members (
	team_id bigint NOT NULL REFERENCES organization_teams(id) ON DELETE CASCADE,
	user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	created_at timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (team_id, user_id)
);
CREATE INDEX IF NOT EXISTS organization_team_members_user_id_idx ON organization_team_members (user_id);

CREATE TABLE IF NOT EXISTS repo_team_permissions (
	repo_id bigint NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
	team_id bigint NOT NULL REFERENCES organization_teams(id) ON DELETE CASCADE,
	role text NOT NULL,
	created_at timestamptz NOT NULL DEFAULT now(),
	CONSTRAINT repo_team_permissions_role_check CHECK (role IN ('read', 'write', 'admin')),
	PRIMARY KEY (repo_id, team_id)
);
CREATE INDEX IF NOT EXISTS repo_team_permissions_team_id_idx ON repo_team_permissions (team_id);

CREATE TABLE IF NOT EXISTS organization_audit_log (
	id bigserial PRIMARY KEY,
	org_id bigint NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
	actor_user_id bigint REFERENCES users(id) ON DELETE SET NULL,
	action text NOT NULL,
	subject text NOT NULL DEFAULT '',
	payload jsonb NOT NULL DEFAULT '{}',
	created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS organization_audit_log_org_id_created_at_idx ON organization_audit_log (org_id, created_at DESC);

CREATE TABLE IF NOT EXISTS repo_collaborators (
	id bigserial PRIMARY KEY,
	repo_id bigint NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
	user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	role text NOT NULL,
	created_at timestamptz NOT NULL DEFAULT now(),
	CONSTRAINT repo_collaborators_role_check CHECK (role IN ('read', 'write', 'admin')),
	UNIQUE (repo_id, user_id)
);
CREATE INDEX IF NOT EXISTS repo_collaborators_user_id_idx ON repo_collaborators (user_id);

CREATE TABLE IF NOT EXISTS repo_watchers (
	repo_id bigint NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
	user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	created_at timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (repo_id, user_id)
);
CREATE INDEX IF NOT EXISTS repo_watchers_user_id_idx ON repo_watchers (user_id);

CREATE TABLE IF NOT EXISTS notifications (
	id bigserial PRIMARY KEY,
	user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	repo_id bigint REFERENCES repositories(id) ON DELETE CASCADE,
	actor_user_id bigint REFERENCES users(id) ON DELETE SET NULL,
	event_type text NOT NULL,
	subject text NOT NULL,
	url text NOT NULL DEFAULT '',
	read_at timestamptz,
	created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS notifications_user_id_created_at_idx ON notifications (user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS personal_access_tokens (
	id bigserial PRIMARY KEY,
	user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	name text NOT NULL,
	token_hash text NOT NULL UNIQUE,
	token_prefix text NOT NULL,
	expires_at timestamptz,
	last_used_at timestamptz,
	revoked_at timestamptz,
	created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS personal_access_tokens_user_id_idx ON personal_access_tokens (user_id);

ALTER TABLE repositories ADD COLUMN IF NOT EXISTS owner_type text NOT NULL DEFAULT 'user';
ALTER TABLE repositories ADD COLUMN IF NOT EXISTS owner_org_id bigint REFERENCES organizations(id) ON DELETE CASCADE;
ALTER TABLE repositories ALTER COLUMN owner_user_id DROP NOT NULL;
ALTER TABLE repositories DROP CONSTRAINT IF EXISTS repositories_owner_type_check;
ALTER TABLE repositories ADD CONSTRAINT repositories_owner_type_check CHECK (owner_type IN ('user', 'org'));
CREATE INDEX IF NOT EXISTS repositories_owner_org_id_idx ON repositories (owner_org_id);

CREATE TABLE IF NOT EXISTS branch_protections (
	id bigserial PRIMARY KEY,
	repo_id bigint NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
	branch text NOT NULL,
	require_pull_request boolean NOT NULL DEFAULT true,
	required_approvals integer NOT NULL DEFAULT 1,
	required_status_checks text[] NOT NULL DEFAULT '{}',
	block_on_change_requests boolean NOT NULL DEFAULT true,
	allow_force_pushes boolean NOT NULL DEFAULT false,
	created_at timestamptz NOT NULL DEFAULT now(),
	updated_at timestamptz NOT NULL DEFAULT now(),
	CONSTRAINT branch_protections_required_approvals_check CHECK (required_approvals >= 0),
	UNIQUE (repo_id, branch)
);
CREATE INDEX IF NOT EXISTS branch_protections_repo_id_idx ON branch_protections (repo_id);
ALTER TABLE branch_protections ADD COLUMN IF NOT EXISTS required_status_checks text[] NOT NULL DEFAULT '{}';

CREATE TABLE IF NOT EXISTS issues (
	id bigserial PRIMARY KEY,
	repo_id bigint NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
	number integer NOT NULL,
	title text NOT NULL,
	body text NOT NULL DEFAULT '',
	author_user_id bigint NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
	status text NOT NULL DEFAULT 'open',
	created_at timestamptz NOT NULL DEFAULT now(),
	updated_at timestamptz NOT NULL DEFAULT now(),
	CONSTRAINT issues_status_check CHECK (status IN ('open', 'closed')),
	UNIQUE (repo_id, number)
);
CREATE INDEX IF NOT EXISTS issues_repo_id_idx ON issues (repo_id);

CREATE TABLE IF NOT EXISTS repo_labels (
	id bigserial PRIMARY KEY,
	repo_id bigint NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
	name text NOT NULL,
	color text NOT NULL DEFAULT '6b7280',
	description text NOT NULL DEFAULT '',
	created_at timestamptz NOT NULL DEFAULT now(),
	UNIQUE (repo_id, name)
);
CREATE UNIQUE INDEX IF NOT EXISTS repo_labels_repo_name_lower_key ON repo_labels (repo_id, lower(name));

CREATE TABLE IF NOT EXISTS milestones (
	id bigserial PRIMARY KEY,
	repo_id bigint NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
	number integer NOT NULL,
	title text NOT NULL,
	description text NOT NULL DEFAULT '',
	due_on date,
	status text NOT NULL DEFAULT 'open',
	created_at timestamptz NOT NULL DEFAULT now(),
	updated_at timestamptz NOT NULL DEFAULT now(),
	CONSTRAINT milestones_status_check CHECK (status IN ('open', 'closed')),
	UNIQUE (repo_id, number)
);
CREATE INDEX IF NOT EXISTS milestones_repo_id_idx ON milestones (repo_id);
ALTER TABLE issues ADD COLUMN IF NOT EXISTS milestone_id bigint REFERENCES milestones(id) ON DELETE SET NULL;

CREATE TABLE IF NOT EXISTS issue_labels (
	issue_id bigint NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
	label_id bigint NOT NULL REFERENCES repo_labels(id) ON DELETE CASCADE,
	created_at timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (issue_id, label_id)
);
CREATE INDEX IF NOT EXISTS issue_labels_label_id_idx ON issue_labels (label_id);

CREATE TABLE IF NOT EXISTS issue_assignees (
	issue_id bigint NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
	user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	created_at timestamptz NOT NULL DEFAULT now(),
	PRIMARY KEY (issue_id, user_id)
);
CREATE INDEX IF NOT EXISTS issue_assignees_user_id_idx ON issue_assignees (user_id);

CREATE TABLE IF NOT EXISTS issue_comments (
	id bigserial PRIMARY KEY,
	issue_id bigint NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
	number integer NOT NULL,
	author_user_id bigint NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
	body text NOT NULL,
	created_at timestamptz NOT NULL DEFAULT now(),
	UNIQUE (issue_id, number)
);
CREATE INDEX IF NOT EXISTS issue_comments_issue_id_idx ON issue_comments (issue_id);

CREATE TABLE IF NOT EXISTS pull_requests (
	id bigserial PRIMARY KEY,
	repo_id bigint NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
	number integer NOT NULL,
	title text NOT NULL,
	body text NOT NULL DEFAULT '',
	author_user_id bigint NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
	base_ref text NOT NULL,
	head_ref text NOT NULL,
	status text NOT NULL DEFAULT 'open',
	merged_at timestamptz,
	created_at timestamptz NOT NULL DEFAULT now(),
	updated_at timestamptz NOT NULL DEFAULT now(),
	CONSTRAINT pull_requests_status_check CHECK (status IN ('open', 'closed', 'merged')),
	UNIQUE (repo_id, number)
);
CREATE INDEX IF NOT EXISTS pull_requests_repo_id_idx ON pull_requests (repo_id);

CREATE TABLE IF NOT EXISTS pull_request_reviews (
	id bigserial PRIMARY KEY,
	pull_request_id bigint NOT NULL REFERENCES pull_requests(id) ON DELETE CASCADE,
	reviewer_user_id bigint NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
	state text NOT NULL,
	body text NOT NULL DEFAULT '',
	commit_sha text NOT NULL DEFAULT '',
	created_at timestamptz NOT NULL DEFAULT now(),
	CONSTRAINT pull_request_reviews_state_check CHECK (state IN ('approved', 'changes_requested', 'commented'))
);
CREATE INDEX IF NOT EXISTS pull_request_reviews_pull_request_id_idx ON pull_request_reviews (pull_request_id);
CREATE INDEX IF NOT EXISTS pull_request_reviews_reviewer_user_id_idx ON pull_request_reviews (reviewer_user_id);
ALTER TABLE pull_request_reviews ADD COLUMN IF NOT EXISTS commit_sha text NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS pull_request_inline_comments (
	id bigserial PRIMARY KEY,
	pull_request_id bigint NOT NULL REFERENCES pull_requests(id) ON DELETE CASCADE,
	author_user_id bigint NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
	commit_sha text NOT NULL DEFAULT '',
	file_path text NOT NULL,
	line integer NOT NULL,
	side text NOT NULL DEFAULT 'new',
	body text NOT NULL,
	created_at timestamptz NOT NULL DEFAULT now(),
	CONSTRAINT pull_request_inline_comments_side_check CHECK (side IN ('old', 'new'))
);
CREATE INDEX IF NOT EXISTS pull_request_inline_comments_pull_request_id_idx ON pull_request_inline_comments (pull_request_id);
CREATE INDEX IF NOT EXISTS pull_request_inline_comments_author_user_id_idx ON pull_request_inline_comments (author_user_id);

ALTER TABLE pull_requests ADD COLUMN IF NOT EXISTS merged_by_user_id bigint REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE pull_requests ADD COLUMN IF NOT EXISTS merge_method text NOT NULL DEFAULT '';
ALTER TABLE pull_requests DROP CONSTRAINT IF EXISTS pull_requests_merge_method_check;
ALTER TABLE pull_requests ADD CONSTRAINT pull_requests_merge_method_check CHECK (merge_method IN ('', 'fast_forward', 'squash', 'rebase'));

CREATE TABLE IF NOT EXISTS commit_statuses (
	id bigserial PRIMARY KEY,
	repo_id bigint NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
	sha text NOT NULL,
	context text NOT NULL,
	state text NOT NULL,
	description text NOT NULL DEFAULT '',
	target_url text NOT NULL DEFAULT '',
	creator_user_id bigint NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
	created_at timestamptz NOT NULL DEFAULT now(),
	CONSTRAINT commit_statuses_state_check CHECK (state IN ('pending', 'success', 'failure', 'error'))
);
CREATE INDEX IF NOT EXISTS commit_statuses_repo_sha_idx ON commit_statuses (repo_id, sha);
CREATE INDEX IF NOT EXISTS commit_statuses_repo_context_idx ON commit_statuses (repo_id, context);

CREATE TABLE IF NOT EXISTS workflow_runs (
	id bigserial PRIMARY KEY,
	repo_id bigint NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
	number integer NOT NULL,
	workflow_name text NOT NULL,
	workflow_path text NOT NULL DEFAULT '',
	trigger text NOT NULL,
	ref text NOT NULL,
	sha text NOT NULL,
	status text NOT NULL DEFAULT 'queued',
	conclusion text NOT NULL DEFAULT '',
	created_at timestamptz NOT NULL DEFAULT now(),
	started_at timestamptz,
	completed_at timestamptz,
	CONSTRAINT workflow_runs_status_check CHECK (status IN ('queued', 'running', 'completed')),
	CONSTRAINT workflow_runs_conclusion_check CHECK (conclusion IN ('', 'success', 'failure', 'cancelled', 'skipped')),
	UNIQUE (repo_id, number)
);
CREATE INDEX IF NOT EXISTS workflow_runs_repo_id_idx ON workflow_runs (repo_id);

CREATE TABLE IF NOT EXISTS workflow_jobs (
	id bigserial PRIMARY KEY,
	run_id bigint NOT NULL REFERENCES workflow_runs(id) ON DELETE CASCADE,
	name text NOT NULL,
	status text NOT NULL DEFAULT 'queued',
	conclusion text NOT NULL DEFAULT '',
	log text NOT NULL DEFAULT '',
	created_at timestamptz NOT NULL DEFAULT now(),
	started_at timestamptz,
	completed_at timestamptz,
	CONSTRAINT workflow_jobs_status_check CHECK (status IN ('queued', 'running', 'completed')),
	CONSTRAINT workflow_jobs_conclusion_check CHECK (conclusion IN ('', 'success', 'failure', 'cancelled', 'skipped'))
);
CREATE INDEX IF NOT EXISTS workflow_jobs_run_id_idx ON workflow_jobs (run_id);
ALTER TABLE workflow_jobs ADD COLUMN IF NOT EXISTS steps_json jsonb NOT NULL DEFAULT '[]';
ALTER TABLE workflow_jobs ADD COLUMN IF NOT EXISTS required_labels text[] NOT NULL DEFAULT '{}';
ALTER TABLE workflow_jobs ADD COLUMN IF NOT EXISTS runner_agent_id bigint;
ALTER TABLE workflow_jobs ADD COLUMN IF NOT EXISTS lease_expires_at timestamptz;
CREATE INDEX IF NOT EXISTS workflow_jobs_status_idx ON workflow_jobs (status, lease_expires_at);

CREATE TABLE IF NOT EXISTS runner_registration_tokens (
	id bigserial PRIMARY KEY,
	repo_id bigint NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
	name text NOT NULL,
	token_hash text NOT NULL UNIQUE,
	token_prefix text NOT NULL,
	labels text[] NOT NULL DEFAULT '{}',
	expires_at timestamptz,
	used_at timestamptz,
	created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS runner_registration_tokens_repo_id_idx ON runner_registration_tokens (repo_id);

CREATE TABLE IF NOT EXISTS runner_agents (
	id bigserial PRIMARY KEY,
	repo_id bigint NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
	name text NOT NULL,
	token_hash text NOT NULL UNIQUE,
	token_prefix text NOT NULL,
	labels text[] NOT NULL DEFAULT '{}',
	status text NOT NULL DEFAULT 'online',
	last_seen_at timestamptz NOT NULL DEFAULT now(),
	created_at timestamptz NOT NULL DEFAULT now(),
	CONSTRAINT runner_agents_status_check CHECK (status IN ('online', 'offline'))
);
CREATE INDEX IF NOT EXISTS runner_agents_repo_id_idx ON runner_agents (repo_id);
ALTER TABLE workflow_jobs DROP CONSTRAINT IF EXISTS workflow_jobs_runner_agent_id_fkey;
ALTER TABLE workflow_jobs ADD CONSTRAINT workflow_jobs_runner_agent_id_fkey FOREIGN KEY (runner_agent_id) REFERENCES runner_agents(id) ON DELETE SET NULL;

CREATE TABLE IF NOT EXISTS workflow_secrets (
	id bigserial PRIMARY KEY,
	repo_id bigint NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
	name text NOT NULL,
	secret_value text NOT NULL,
	created_at timestamptz NOT NULL DEFAULT now(),
	updated_at timestamptz NOT NULL DEFAULT now(),
	UNIQUE (repo_id, name)
);
CREATE UNIQUE INDEX IF NOT EXISTS workflow_secrets_repo_name_lower_key ON workflow_secrets (repo_id, lower(name));

CREATE TABLE IF NOT EXISTS workflow_artifacts (
	id bigserial PRIMARY KEY,
	run_id bigint NOT NULL REFERENCES workflow_runs(id) ON DELETE CASCADE,
	job_id bigint NOT NULL REFERENCES workflow_jobs(id) ON DELETE CASCADE,
	name text NOT NULL,
	disk_path text NOT NULL,
	size_bytes bigint NOT NULL DEFAULT 0,
	created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS workflow_artifacts_run_id_idx ON workflow_artifacts (run_id);
CREATE INDEX IF NOT EXISTS workflow_artifacts_job_id_idx ON workflow_artifacts (job_id);

CREATE TABLE IF NOT EXISTS releases (
	id bigserial PRIMARY KEY,
	repo_id bigint NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
	tag_name text NOT NULL,
	title text NOT NULL,
	notes text NOT NULL DEFAULT '',
	is_draft boolean NOT NULL DEFAULT false,
	is_prerelease boolean NOT NULL DEFAULT false,
	author_user_id bigint NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
	created_at timestamptz NOT NULL DEFAULT now(),
	published_at timestamptz,
	UNIQUE (repo_id, tag_name)
);
CREATE INDEX IF NOT EXISTS releases_repo_id_idx ON releases (repo_id);

CREATE TABLE IF NOT EXISTS pull_request_comments (
	id bigserial PRIMARY KEY,
	pull_request_id bigint NOT NULL REFERENCES pull_requests(id) ON DELETE CASCADE,
	number integer NOT NULL,
	author_user_id bigint NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
	body text NOT NULL,
	created_at timestamptz NOT NULL DEFAULT now(),
	UNIQUE (pull_request_id, number)
);
CREATE INDEX IF NOT EXISTS pull_request_comments_pull_request_id_idx ON pull_request_comments (pull_request_id);

CREATE TABLE IF NOT EXISTS webhooks (
	id bigserial PRIMARY KEY,
	repo_id bigint NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
	url text NOT NULL,
	secret text NOT NULL DEFAULT '',
	events text[] NOT NULL DEFAULT '{}',
	created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS webhooks_repo_id_idx ON webhooks (repo_id);

CREATE TABLE IF NOT EXISTS webhook_deliveries (
	id bigserial PRIMARY KEY,
	webhook_id bigint NOT NULL REFERENCES webhooks(id) ON DELETE CASCADE,
	event_type text NOT NULL,
	status_code integer NOT NULL DEFAULT 0,
	success boolean NOT NULL DEFAULT false,
	error text NOT NULL DEFAULT '',
	request_body jsonb NOT NULL DEFAULT '{}',
	response_body text NOT NULL DEFAULT '',
	created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS webhook_deliveries_webhook_id_idx ON webhook_deliveries (webhook_id, created_at DESC);
CREATE INDEX IF NOT EXISTS webhook_deliveries_event_type_idx ON webhook_deliveries (event_type);

CREATE TABLE IF NOT EXISTS email_outbox (
	id bigserial PRIMARY KEY,
	to_email text NOT NULL,
	subject text NOT NULL,
	text_body text NOT NULL,
	provider text NOT NULL DEFAULT 'local',
	provider_message_id text,
	status text NOT NULL DEFAULT 'queued',
	created_at timestamptz NOT NULL DEFAULT now(),
	sent_at timestamptz
);
ALTER TABLE email_outbox ADD COLUMN IF NOT EXISTS error_text text NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS repo_events (
	id bigserial PRIMARY KEY,
	repo_id bigint NOT NULL REFERENCES repositories(id) ON DELETE CASCADE,
	event_type text NOT NULL,
	actor_user_id bigint REFERENCES users(id) ON DELETE SET NULL,
	payload jsonb NOT NULL DEFAULT '{}',
	created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS repo_events_repo_id_idx ON repo_events (repo_id);
`

func (s *Store) migrate(ctx context.Context) error {
	_, err := s.db.Exec(ctx, schemaSQL)
	return err
}

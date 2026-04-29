package store

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		databaseURL = os.Getenv("DATABASE_URL")
	}
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL or DATABASE_URL is required for PostgreSQL store tests")
	}

	ctx := context.Background()
	admin, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect admin database: %v", err)
	}
	defer admin.Close()

	schema := fmt.Sprintf("test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, `CREATE SCHEMA `+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(ctx, `DROP SCHEMA IF EXISTS `+schema+` CASCADE`)
	})

	testURL := withSearchPath(t, databaseURL, schema)
	s, err := NewPostgres(ctx, t.TempDir(), testURL)
	if err != nil {
		t.Fatalf("NewPostgres() error = %v", err)
	}
	t.Cleanup(s.Close)
	return s
}

func withSearchPath(t *testing.T, databaseURL, schema string) string {
	t.Helper()
	parsed, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatalf("parse database url: %v", err)
	}
	q := parsed.Query()
	q.Set("search_path", schema)
	parsed.RawQuery = q.Encode()
	return parsed.String()
}

func createUser(t *testing.T, s *Store, username string) {
	t.Helper()
	if _, err := s.RegisterUser(username, username+"@example.com", "correcthorsebattery"); err != nil && !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("RegisterUser(%q) error = %v", username, err)
	}
}

func TestCreateRepository(t *testing.T) {
	s := testStore(t)
	createUser(t, s, "acme")

	repo, err := s.Create("acme", "demo", "A demo repository")
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if repo.FullName() != "acme/demo" {
		t.Fatalf("FullName() = %q, want acme/demo", repo.FullName())
	}
	if _, ok := s.Get("acme", "demo"); !ok {
		t.Fatal("created repository was not stored")
	}
	if _, err := s.Path("acme", "demo"); err != nil {
		t.Fatalf("Path() error = %v", err)
	}
}

func TestCreateRejectsDuplicateRepository(t *testing.T) {
	s := testStore(t)
	createUser(t, s, "acme")

	if _, err := s.Create("acme", "demo", ""); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if _, err := s.Create("ACME", "demo", ""); err == nil {
		t.Fatal("expected duplicate repository error")
	}
}

func TestImportGitRepository(t *testing.T) {
	s := testStore(t)
	createUser(t, s, "acme")

	work := t.TempDir()
	source := filepath.Join(work, "source")
	bare := filepath.Join(work, "source.git")
	runGit(t, work, "init", "-b", "main", source)
	runGit(t, source, "config", "user.email", "acme@example.com")
	runGit(t, source, "config", "user.name", "Acme")
	if err := os.WriteFile(filepath.Join(source, "README.md"), []byte("imported\n"), 0o644); err != nil {
		t.Fatalf("write readme: %v", err)
	}
	runGit(t, source, "add", "README.md")
	runGit(t, source, "commit", "-m", "initial")
	runGit(t, work, "clone", "--bare", source, bare)

	repo, err := s.ImportGitRepository("acme", "imported", "Imported repo", bare)
	if err != nil {
		t.Fatalf("ImportGitRepository() error = %v", err)
	}
	out := runGit(t, "", "--git-dir", repo.DiskPath, "show", "main:README.md")
	if strings.TrimSpace(out) != "imported" {
		t.Fatalf("imported README = %q, want imported", out)
	}
}

func TestOrganizationRepositoryPermissions(t *testing.T) {
	s := testStore(t)
	createUser(t, s, "owner")
	createUser(t, s, "dev")
	createUser(t, s, "outsider")

	org, err := s.CreateOrganization("owner", "acme", "Acme Engineering")
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	if org.Role != "owner" {
		t.Fatalf("organization role = %q, want owner", org.Role)
	}
	if !s.CanCreateRepo("owner", "acme") {
		t.Fatal("owner should be able to create org repository")
	}
	if s.CanCreateRepo("dev", "acme") {
		t.Fatal("non-member should not be able to create org repository")
	}
	if err := s.AddOrgMember("owner", "acme", "dev", "member"); err != nil {
		t.Fatalf("AddOrgMember() error = %v", err)
	}
	if s.CanCreateRepo("dev", "acme") {
		t.Fatal("plain member should not be able to create org repository")
	}
	repo, err := s.Create("acme", "platform", "Shared repo")
	if err != nil {
		t.Fatalf("Create() org repo error = %v", err)
	}
	if repo.OwnerType != "org" || repo.OwnerOrgID == nil {
		t.Fatalf("repo ownership = %#v, want org owner", repo)
	}
	if !s.HasRepoRole("dev", "acme", "platform", "write") {
		t.Fatal("org member should have write access to org repo")
	}
	if s.HasRepoRole("outsider", "acme", "platform", "read") {
		t.Fatal("outsider should not have private repo access")
	}
	if !s.CanGitAccess("dev", "acme", "platform", "git-receive-pack") {
		t.Fatal("org member should be able to push")
	}
	if s.CanGitAccess("outsider", "acme", "platform", "git-upload-pack") {
		t.Fatal("outsider should not be able to fetch private org repo")
	}
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s failed: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return string(out)
}

func TestRepositoryCollaboratorRoles(t *testing.T) {
	s := testStore(t)
	createUser(t, s, "owner")
	createUser(t, s, "reader")
	createUser(t, s, "writer")

	if _, err := s.Create("owner", "demo", ""); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if err := s.AddRepoCollaborator("owner", "owner", "demo", "reader", "read"); err != nil {
		t.Fatalf("AddRepoCollaborator(read) error = %v", err)
	}
	if !s.CanGitAccess("reader", "owner", "demo", "git-upload-pack") {
		t.Fatal("read collaborator should be able to fetch")
	}
	if s.CanGitAccess("reader", "owner", "demo", "git-receive-pack") {
		t.Fatal("read collaborator should not be able to push")
	}
	if err := s.AddRepoCollaborator("owner", "owner", "demo", "writer", "write"); err != nil {
		t.Fatalf("AddRepoCollaborator(write) error = %v", err)
	}
	if !s.CanGitAccess("writer", "owner", "demo", "git-receive-pack") {
		t.Fatal("write collaborator should be able to push")
	}
	if err := s.AddRepoCollaborator("reader", "owner", "demo", "writer", "admin"); err == nil {
		t.Fatal("read collaborator should not be able to administer collaborators")
	}
}

func TestWatchRepositoryNotifications(t *testing.T) {
	s := testStore(t)
	createUser(t, s, "owner")
	createUser(t, s, "watcher")
	if _, err := s.Create("owner", "demo", ""); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	repo, ok := s.Get("owner", "demo")
	if !ok {
		t.Fatal("repo not found")
	}
	if err := s.WatchRepository("watcher", "owner", "demo"); err != nil {
		t.Fatalf("WatchRepository() error = %v", err)
	}
	if !s.IsWatching("watcher", "owner", "demo") {
		t.Fatal("watcher should be watching")
	}
	s.NotifyWatchers(repo, "issue.opened", "owner", "issue opened", "/r/owner/demo/issues/1")
	notifications := s.Notifications("watcher")
	if len(notifications) != 1 || notifications[0].Subject != "issue opened" {
		t.Fatalf("Notifications() = %#v, want issue opened", notifications)
	}
	if err := s.UnwatchRepository("watcher", "owner", "demo"); err != nil {
		t.Fatalf("UnwatchRepository() error = %v", err)
	}
	if s.IsWatching("watcher", "owner", "demo") {
		t.Fatal("watcher should not be watching")
	}
}

func TestAuthenticateUserAndSession(t *testing.T) {
	s := testStore(t)
	createUser(t, s, "acme")

	if _, ok := s.AuthenticateUser("acme", "wrong-password"); ok {
		t.Fatal("wrong password authenticated")
	}
	user, ok := s.AuthenticateUser("ACME", "correcthorsebattery")
	if !ok {
		t.Fatal("expected user to authenticate")
	}
	if user.Username != "acme" {
		t.Fatalf("Username = %q, want acme", user.Username)
	}
	token, err := s.CreateSession("acme", time.Hour)
	if err != nil {
		t.Fatalf("CreateSession() error = %v", err)
	}
	sessionUser, ok := s.UserBySessionToken(token)
	if !ok || sessionUser.Username != "acme" {
		t.Fatalf("UserBySessionToken() = (%#v, %v), want acme true", sessionUser, ok)
	}
	s.DeleteSession(token)
	if _, ok := s.UserBySessionToken(token); ok {
		t.Fatal("deleted session still authenticated")
	}
}

func TestAddSSHKeyAndLookup(t *testing.T) {
	s := testStore(t)
	createUser(t, s, "acme")

	const authorized = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIHilxOFmGAEqA0gEhhjkxUm0iXFbjmDNpCJg0vC//kPP test@example.com"
	key, err := s.AddSSHKey("acme", "laptop", authorized)
	if err != nil {
		t.Fatalf("AddSSHKey() error = %v", err)
	}
	if key.Fingerprint == "" {
		t.Fatal("expected fingerprint")
	}
}

func TestIssueLifecycle(t *testing.T) {
	s := testStore(t)
	createUser(t, s, "acme")
	createUser(t, s, "sami")
	if _, err := s.Create("acme", "demo", ""); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	issue, err := s.CreateIssue("acme", "demo", "sami", "Bug", "It broke")
	if err != nil {
		t.Fatalf("CreateIssue() error = %v", err)
	}
	if issue.ID != 1 || issue.Status != StatusOpen {
		t.Fatalf("issue = %#v", issue)
	}
	issue, err = s.AddIssueComment("acme", "demo", issue.ID, "sami", "More detail")
	if err != nil {
		t.Fatalf("AddIssueComment() error = %v", err)
	}
	if len(issue.Comments) != 1 {
		t.Fatalf("comments = %d, want 1", len(issue.Comments))
	}
	issue, err = s.SetIssueStatus("acme", "demo", issue.ID, StatusClosed)
	if err != nil {
		t.Fatalf("SetIssueStatus() error = %v", err)
	}
	if issue.Status != StatusClosed {
		t.Fatalf("status = %q, want closed", issue.Status)
	}
}

func TestPullLifecycle(t *testing.T) {
	s := testStore(t)
	createUser(t, s, "acme")
	createUser(t, s, "sami")
	if _, err := s.Create("acme", "demo", ""); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	pr, err := s.CreatePull("acme", "demo", "sami", "Change", "Body", "main", "feature")
	if err != nil {
		t.Fatalf("CreatePull() error = %v", err)
	}
	if pr.ID != 1 || pr.Status != StatusOpen {
		t.Fatalf("pull = %#v", pr)
	}
	pr, err = s.MarkPullMerged("acme", "demo", pr.ID)
	if err != nil {
		t.Fatalf("MarkPullMerged() error = %v", err)
	}
	if pr.Status != StatusMerged || pr.MergedAt == nil {
		t.Fatalf("pull after merge = %#v", pr)
	}
}

func TestBranchProtectionAndPullReviews(t *testing.T) {
	s := testStore(t)
	createUser(t, s, "acme")
	createUser(t, s, "author")
	createUser(t, s, "reviewer")
	if _, err := s.Create("acme", "demo", ""); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	pr, err := s.CreatePull("acme", "demo", "author", "Change", "Body", "main", "feature")
	if err != nil {
		t.Fatalf("CreatePull() error = %v", err)
	}
	if _, err := s.SaveBranchProtection("acme", "demo", "main", true, 1, nil, true, false); err != nil {
		t.Fatalf("SaveBranchProtection() error = %v", err)
	}
	check := s.MergeCheck("acme", "demo", pr.ID)
	if check.Allowed {
		t.Fatal("merge should be blocked without approval")
	}
	if _, err := s.AddPullReview("acme", "demo", pr.ID, "reviewer", "changes_requested", "Needs work"); err != nil {
		t.Fatalf("AddPullReview(changes_requested) error = %v", err)
	}
	check = s.MergeCheck("acme", "demo", pr.ID)
	if check.Allowed || check.ChangeRequests != 1 {
		t.Fatalf("merge check after changes request = %#v, want blocked with 1 change request", check)
	}
	if _, err := s.AddPullReview("acme", "demo", pr.ID, "reviewer", "approved", "Looks good"); err != nil {
		t.Fatalf("AddPullReview(approved) error = %v", err)
	}
	check = s.MergeCheck("acme", "demo", pr.ID)
	if !check.Allowed || check.Approvals != 1 {
		t.Fatalf("merge check after approval = %#v, want allowed with 1 approval", check)
	}
	pr, ok := s.Pull("acme", "demo", pr.ID)
	if !ok || len(pr.Reviews) != 2 {
		t.Fatalf("Pull() reviews = %d, ok %v; want 2 true", len(pr.Reviews), ok)
	}
}

func TestPullInlineCommentsAndStaleReviews(t *testing.T) {
	s := testStore(t)
	createUser(t, s, "acme")
	createUser(t, s, "author")
	createUser(t, s, "reviewer")
	if _, err := s.Create("acme", "demo", ""); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	pr, err := s.CreatePull("acme", "demo", "author", "Change", "Body", "main", "feature")
	if err != nil {
		t.Fatalf("CreatePull() error = %v", err)
	}
	if _, err := s.SaveBranchProtection("acme", "demo", "main", true, 1, nil, true, false); err != nil {
		t.Fatalf("SaveBranchProtection() error = %v", err)
	}
	if _, err := s.AddPullReview("acme", "demo", pr.ID, "reviewer", "approved", "old approval", "oldsha"); err != nil {
		t.Fatalf("AddPullReview(old) error = %v", err)
	}
	check := s.MergeCheckForCommit("acme", "demo", pr.ID, "newsha")
	if check.Allowed || check.Approvals != 0 || check.StaleReviews != 1 {
		t.Fatalf("stale merge check = %#v, want blocked with one stale review", check)
	}
	if _, err := s.AddPullReview("acme", "demo", pr.ID, "reviewer", "approved", "fresh approval", "newsha"); err != nil {
		t.Fatalf("AddPullReview(new) error = %v", err)
	}
	check = s.MergeCheckForCommit("acme", "demo", pr.ID, "newsha")
	if !check.Allowed || check.Approvals != 1 {
		t.Fatalf("fresh merge check = %#v, want allowed with one approval", check)
	}
	comment, err := s.AddPullInlineComment("acme", "demo", pr.ID, "author", "newsha", "app/main.go", 12, "new", "This line matters")
	if err != nil {
		t.Fatalf("AddPullInlineComment() error = %v", err)
	}
	if comment.Path != "app/main.go" || comment.Line != 12 {
		t.Fatalf("inline comment = %#v", comment)
	}
	pr, ok := s.Pull("acme", "demo", pr.ID)
	if !ok || len(pr.InlineComments) != 1 || pr.InlineComments[0].Body != "This line matters" {
		t.Fatalf("Pull inline comments = %#v ok=%v", pr.InlineComments, ok)
	}
}

func TestRequiredCommitStatusesBlockMerge(t *testing.T) {
	s := testStore(t)
	createUser(t, s, "acme")
	createUser(t, s, "author")
	createUser(t, s, "ci")
	if _, err := s.Create("acme", "demo", ""); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	pr, err := s.CreatePull("acme", "demo", "author", "Change", "Body", "main", "feature")
	if err != nil {
		t.Fatalf("CreatePull() error = %v", err)
	}
	if _, err := s.SaveBranchProtection("acme", "demo", "main", true, 0, []string{"ci/test"}, true, false); err != nil {
		t.Fatalf("SaveBranchProtection() error = %v", err)
	}
	check := s.MergeCheckForCommit("acme", "demo", pr.ID, "abc123")
	if check.Allowed || len(check.MissingChecks) != 1 {
		t.Fatalf("merge check without status = %#v, want missing ci/test", check)
	}
	if _, err := s.CreateCommitStatus("acme", "demo", "abc123", "ci/test", "failure", "tests failed", "", "ci"); err != nil {
		t.Fatalf("CreateCommitStatus(failure) error = %v", err)
	}
	check = s.MergeCheckForCommit("acme", "demo", pr.ID, "abc123")
	if check.Allowed || len(check.FailingChecks) != 1 {
		t.Fatalf("merge check with failing status = %#v, want failing ci/test", check)
	}
	if _, err := s.CreateCommitStatus("acme", "demo", "abc123", "ci/test", "success", "tests passed", "", "ci"); err != nil {
		t.Fatalf("CreateCommitStatus(success) error = %v", err)
	}
	check = s.MergeCheckForCommit("acme", "demo", pr.ID, "abc123")
	if !check.Allowed {
		t.Fatalf("merge check with success = %#v, want allowed", check)
	}
}

func TestWorkflowRunLifecycle(t *testing.T) {
	s := testStore(t)
	createUser(t, s, "acme")
	if _, err := s.Create("acme", "demo", ""); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	run, err := s.CreateWorkflowRun("acme", "demo", "ci", ".gittavern/workflows/ci.yml", "push", "main", "abc123")
	if err != nil {
		t.Fatalf("CreateWorkflowRun() error = %v", err)
	}
	if run.Number != 1 || run.Status != "queued" {
		t.Fatalf("workflow run = %#v, want #1 queued", run)
	}
	if err := s.UpdateWorkflowRun(run.ID, "running", ""); err != nil {
		t.Fatalf("UpdateWorkflowRun(running) error = %v", err)
	}
	job, err := s.CreateWorkflowJob(run.ID, "test")
	if err != nil {
		t.Fatalf("CreateWorkflowJob() error = %v", err)
	}
	if err := s.UpdateWorkflowJob(job.ID, "completed", "success", "ok\n"); err != nil {
		t.Fatalf("UpdateWorkflowJob() error = %v", err)
	}
	if err := s.UpdateWorkflowRun(run.ID, "completed", "success"); err != nil {
		t.Fatalf("UpdateWorkflowRun(completed) error = %v", err)
	}
	got, ok := s.WorkflowRun("acme", "demo", 1)
	if !ok {
		t.Fatal("WorkflowRun() not found")
	}
	if got.Status != "completed" || got.Conclusion != "success" || len(got.Jobs) != 1 || got.Jobs[0].Log != "ok\n" {
		t.Fatalf("WorkflowRun() = %#v, want completed success with job log", got)
	}
	if runs := s.WorkflowRuns("acme", "demo"); len(runs) != 1 || runs[0].WorkflowName != "ci" {
		t.Fatalf("WorkflowRuns() = %#v, want ci", runs)
	}
	if _, err := s.SaveWorkflowSecret("acme", "demo", "DEPLOY_TOKEN", "super-secret"); err != nil {
		t.Fatalf("SaveWorkflowSecret() error = %v", err)
	}
	secrets := s.WorkflowSecrets("acme", "demo")
	if len(secrets) != 1 || secrets[0].Name != "DEPLOY_TOKEN" {
		t.Fatalf("WorkflowSecrets() = %#v, want DEPLOY_TOKEN", secrets)
	}
	values := s.WorkflowSecretValues("acme", "demo")
	if values["DEPLOY_TOKEN"] != "super-secret" {
		t.Fatalf("WorkflowSecretValues() = %#v, want secret value", values)
	}
	if _, err := s.CreateWorkflowArtifact(run.ID, job.ID, "report.txt", "/tmp/report.txt", 42); err != nil {
		t.Fatalf("CreateWorkflowArtifact() error = %v", err)
	}
	artifacts := s.WorkflowArtifacts(run.ID)
	if len(artifacts) != 1 || artifacts[0].Name != "report.txt" || artifacts[0].SizeBytes != 42 {
		t.Fatalf("WorkflowArtifacts() = %#v, want report.txt", artifacts)
	}
	artifact, ok := s.WorkflowArtifact(run.ID, artifacts[0].ID)
	if !ok || artifact.DiskPath != "/tmp/report.txt" {
		t.Fatalf("WorkflowArtifact() = (%#v, %v), want /tmp/report.txt true", artifact, ok)
	}
}

func TestRunnerRegistrationClaimAndComplete(t *testing.T) {
	s := testStore(t)
	createUser(t, s, "acme")
	if _, err := s.Create("acme", "demo", ""); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	token, raw, err := s.CreateRunnerRegistrationToken("acme", "demo", "local", []string{"self-hosted"}, time.Hour)
	if err != nil {
		t.Fatalf("CreateRunnerRegistrationToken() error = %v", err)
	}
	if raw == "" || token.Prefix == "" {
		t.Fatalf("runner token = %#v raw=%q, want raw token", token, raw)
	}
	agent, agentRaw, err := s.RegisterRunner(raw, "agent-1", nil)
	if err != nil {
		t.Fatalf("RegisterRunner() error = %v", err)
	}
	if agentRaw == "" || agent.Name != "agent-1" || agent.Owner != "acme" {
		t.Fatalf("registered agent = %#v raw=%q", agent, agentRaw)
	}
	if _, ok := s.RunnerByToken(agentRaw); !ok {
		t.Fatal("RunnerByToken() did not authenticate")
	}
	run, err := s.CreateWorkflowRun("acme", "demo", "ci", ".gittavern/workflows/ci.yml", "push", "main", "abc123")
	if err != nil {
		t.Fatalf("CreateWorkflowRun() error = %v", err)
	}
	job, err := s.CreateWorkflowJobWithSteps(run.ID, "test", `[{"name":"ok","run":"echo ok"}]`, []string{"self-hosted"})
	if err != nil {
		t.Fatalf("CreateWorkflowJobWithSteps() error = %v", err)
	}
	claimedRun, claimedJob, repo, ok := s.ClaimRunnerJob(agent, time.Minute)
	if !ok {
		t.Fatal("ClaimRunnerJob() did not claim queued job")
	}
	if claimedRun.ID != run.ID || claimedJob.ID != job.ID || repo.FullName() != "acme/demo" {
		t.Fatalf("claimed = run %#v job %#v repo %#v", claimedRun, claimedJob, repo)
	}
	if len(claimedJob.Labels) != 1 || claimedJob.Labels[0] != "self-hosted" {
		t.Fatalf("claimed labels = %#v, want self-hosted", claimedJob.Labels)
	}
	if err := s.TouchRunnerJob(agent, job.ID, time.Minute); err != nil {
		t.Fatalf("TouchRunnerJob() error = %v", err)
	}
	if err := s.CompleteRunnerJob(agent, job.ID, "success", "ok\n", nil); err != nil {
		t.Fatalf("CompleteRunnerJob() error = %v", err)
	}
	done, ok := s.WorkflowRun("acme", "demo", run.Number)
	if !ok || done.Status != "completed" || done.Conclusion != "success" {
		t.Fatalf("completed run = (%#v, %v), want completed success", done, ok)
	}

	run2, err := s.CreateWorkflowRun("acme", "demo", "ci", ".gittavern/workflows/ci.yml", "push", "main", "def456")
	if err != nil {
		t.Fatalf("CreateWorkflowRun(2) error = %v", err)
	}
	if _, err := s.CreateWorkflowJobWithSteps(run2.ID, "gpu", `[{"name":"gpu","run":"echo gpu"}]`, []string{"gpu"}); err != nil {
		t.Fatalf("CreateWorkflowJobWithSteps(gpu) error = %v", err)
	}
	if _, _, _, ok := s.ClaimRunnerJob(agent, time.Minute); ok {
		t.Fatal("agent without gpu label should not claim gpu job")
	}
	cancelled, err := s.CancelWorkflowRun("acme", "demo", run2.Number)
	if err != nil {
		t.Fatalf("CancelWorkflowRun() error = %v", err)
	}
	if cancelled.Conclusion != "cancelled" || len(cancelled.Jobs) != 1 || cancelled.Jobs[0].Conclusion != "cancelled" {
		t.Fatalf("cancelled run = %#v, want cancelled job", cancelled)
	}

	run3, err := s.CreateWorkflowRun("acme", "demo", "ci", ".gittavern/workflows/ci.yml", "push", "main", "ghi789")
	if err != nil {
		t.Fatalf("CreateWorkflowRun(3) error = %v", err)
	}
	job3, err := s.CreateWorkflowJobWithSteps(run3.ID, "slow", `[{"name":"slow","run":"sleep 60"}]`, []string{"self-hosted"})
	if err != nil {
		t.Fatalf("CreateWorkflowJobWithSteps(slow) error = %v", err)
	}
	if _, _, _, ok := s.ClaimRunnerJob(agent, time.Minute); !ok {
		t.Fatal("agent should claim slow job")
	}
	if _, err := s.CancelWorkflowRun("acme", "demo", run3.Number); err != nil {
		t.Fatalf("CancelWorkflowRun(running) error = %v", err)
	}
	if err := s.CompleteRunnerJob(agent, job3.ID, "success", "late\n", nil); err == nil {
		t.Fatal("completed cancelled job should not be overwritten by late runner")
	}
}

func TestReleaseLifecycle(t *testing.T) {
	s := testStore(t)
	createUser(t, s, "acme")
	if _, err := s.Create("acme", "demo", ""); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	release, err := s.CreateRelease("acme", "demo", "acme", "v0.1.0", "First release", "It ships", false, false)
	if err != nil {
		t.Fatalf("CreateRelease() error = %v", err)
	}
	if release.PublishedAt == nil {
		t.Fatal("published release should have PublishedAt")
	}
	releases := s.Releases("acme", "demo")
	if len(releases) != 1 || releases[0].TagName != "v0.1.0" {
		t.Fatalf("Releases() = %#v, want v0.1.0", releases)
	}
}

func TestIssueMetadataLabelsMilestonesAndSearch(t *testing.T) {
	s := testStore(t)
	createUser(t, s, "acme")
	createUser(t, s, "sami")
	if _, err := s.Create("acme", "demo", "Searchable repo"); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if _, err := s.CreateLabel("acme", "demo", "bug", "dc2626", "Something broken"); err != nil {
		t.Fatalf("CreateLabel() error = %v", err)
	}
	milestone, err := s.CreateMilestone("acme", "demo", "v0.2", "Next cut", "2026-05-31")
	if err != nil {
		t.Fatalf("CreateMilestone() error = %v", err)
	}
	issue, err := s.CreateIssue("acme", "demo", "sami", "Searchable bug", "The tavern door sticks")
	if err != nil {
		t.Fatalf("CreateIssue() error = %v", err)
	}
	issue, err = s.SetIssueMetadata("acme", "demo", issue.ID, "bug", "sami", fmt.Sprint(milestone.ID))
	if err != nil {
		t.Fatalf("SetIssueMetadata() error = %v", err)
	}
	if len(issue.Labels) != 1 || issue.Labels[0].Name != "bug" {
		t.Fatalf("issue labels = %#v, want bug", issue.Labels)
	}
	if len(issue.Assignees) != 1 || issue.Assignees[0] != "sami" {
		t.Fatalf("issue assignees = %#v, want sami", issue.Assignees)
	}
	if issue.Milestone == nil || issue.Milestone.Title != "v0.2" {
		t.Fatalf("issue milestone = %#v, want v0.2", issue.Milestone)
	}
	results := s.Search("acme", "door")
	if len(results) == 0 {
		t.Fatal("expected search to find issue body")
	}
}

func TestOrganizationTeamsInvitationsAndAudit(t *testing.T) {
	s := testStore(t)
	createUser(t, s, "owner")
	createUser(t, s, "dev")
	org, err := s.CreateOrganization("owner", "acme-org", "Acme Org")
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	if _, err := s.Create(org.Name, "demo", ""); err != nil {
		t.Fatalf("Create(org repo) error = %v", err)
	}
	inv, raw, err := s.CreateOrgInvitation("owner", org.Name, "dev@example.com", "member", time.Hour)
	if err != nil {
		t.Fatalf("CreateOrgInvitation() error = %v", err)
	}
	if inv.Prefix == "" || raw == "" {
		t.Fatalf("invitation = %#v raw=%q", inv, raw)
	}
	if err := s.AcceptOrgInvitation("dev", raw); err != nil {
		t.Fatalf("AcceptOrgInvitation() error = %v", err)
	}
	if !s.HasOrgRole("dev", org.Name, "member") {
		t.Fatal("accepted invitation did not grant org member role")
	}
	if _, err := s.CreateOrgTeam("owner", org.Name, "platform", "Infra"); err != nil {
		t.Fatalf("CreateOrgTeam() error = %v", err)
	}
	if err := s.AddOrgTeamMember("owner", org.Name, "platform", "dev"); err != nil {
		t.Fatalf("AddOrgTeamMember() error = %v", err)
	}
	if err := s.GrantTeamRepoRole("owner", org.Name, "platform", "demo", "admin"); err != nil {
		t.Fatalf("GrantTeamRepoRole() error = %v", err)
	}
	if !s.HasRepoRole("dev", org.Name, "demo", "admin") {
		t.Fatalf("team repo role did not grant admin, got %q", s.RepoRole("dev", org.Name, "demo"))
	}
	teams := s.OrgTeams(org.Name)
	if len(teams) != 1 || len(teams[0].Members) != 1 || len(teams[0].Repos) != 1 {
		t.Fatalf("OrgTeams() = %#v", teams)
	}
	if audit := s.OrgAuditLog(org.Name); len(audit) == 0 {
		t.Fatal("expected audit log entries")
	}
}

func TestPersonalAccessTokens(t *testing.T) {
	s := testStore(t)
	createUser(t, s, "acme")
	token, raw, err := s.CreatePersonalAccessToken("acme", "automation", time.Hour)
	if err != nil {
		t.Fatalf("CreatePersonalAccessToken() error = %v", err)
	}
	if raw == "" || token.Prefix == "" || strings.Contains(raw, token.Name) {
		t.Fatalf("token raw/prefix looks wrong: token=%#v raw=%q", token, raw)
	}
	user, ok := s.UserByPersonalAccessToken(raw)
	if !ok || user.Username != "acme" {
		t.Fatalf("UserByPersonalAccessToken() = (%#v, %v), want acme true", user, ok)
	}
	tokens := s.PersonalAccessTokens("acme")
	if len(tokens) != 1 || tokens[0].Prefix != token.Prefix {
		t.Fatalf("PersonalAccessTokens() = %#v, want one token", tokens)
	}
}

func TestWebhooksAndOutbox(t *testing.T) {
	s := testStore(t)
	createUser(t, s, "acme")
	if _, err := s.Create("acme", "demo", ""); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	hook, err := s.CreateWebhook("acme", "demo", "https://example.com/hook", "secret", "issue.opened,pull_request.opened")
	if err != nil {
		t.Fatalf("CreateWebhook() error = %v", err)
	}
	if len(hook.Events) != 2 {
		t.Fatalf("events = %#v, want 2", hook.Events)
	}
	if _, err := s.RecordEmail("acme@example.com", "Subject", "Body"); err != nil {
		t.Fatalf("RecordEmail() error = %v", err)
	}
	if got := s.Outbox(); len(got) != 1 {
		t.Fatalf("Outbox length = %d, want 1", len(got))
	}
}

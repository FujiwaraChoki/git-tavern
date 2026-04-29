package store

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/crypto/ssh"
)

const (
	StatusOpen   = "open"
	StatusClosed = "closed"
	StatusMerged = "merged"
)

var slugPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,62}$`)

type Repository struct {
	ID          int64     `json:"-"`
	OwnerID     int64     `json:"-"`
	OwnerOrgID  *int64    `json:"-"`
	OwnerType   string    `json:"owner_type,omitempty"`
	Owner       string    `json:"owner"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	DiskPath    string    `json:"disk_path,omitempty"`
	Visibility  string    `json:"visibility,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

type Comment struct {
	ID        int       `json:"id"`
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

type Label struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Color       string    `json:"color"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
}

type Milestone struct {
	ID          int       `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	DueOn       *string   `json:"due_on,omitempty"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Issue struct {
	ID        int        `json:"id"`
	Owner     string     `json:"owner"`
	Repo      string     `json:"repo"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	Author    string     `json:"author"`
	Status    string     `json:"status"`
	Labels    []Label    `json:"labels"`
	Assignees []string   `json:"assignees"`
	Milestone *Milestone `json:"milestone,omitempty"`
	Comments  []Comment  `json:"comments"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

type PullReview struct {
	ID        int       `json:"id"`
	Reviewer  string    `json:"reviewer"`
	State     string    `json:"state"`
	Body      string    `json:"body"`
	CommitSHA string    `json:"commit_sha"`
	CreatedAt time.Time `json:"created_at"`
}

type PullInlineComment struct {
	ID        int       `json:"id"`
	Author    string    `json:"author"`
	CommitSHA string    `json:"commit_sha"`
	Path      string    `json:"path"`
	Line      int       `json:"line"`
	Side      string    `json:"side"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

type PullRequest struct {
	ID             int                 `json:"id"`
	Owner          string              `json:"owner"`
	Repo           string              `json:"repo"`
	Title          string              `json:"title"`
	Body           string              `json:"body"`
	Author         string              `json:"author"`
	Base           string              `json:"base"`
	Head           string              `json:"head"`
	Status         string              `json:"status"`
	Comments       []Comment           `json:"comments"`
	Reviews        []PullReview        `json:"reviews"`
	InlineComments []PullInlineComment `json:"inline_comments"`
	CreatedAt      time.Time           `json:"created_at"`
	UpdatedAt      time.Time           `json:"updated_at"`
	MergedAt       *time.Time          `json:"merged_at,omitempty"`
}

type BranchProtection struct {
	ID                    int64     `json:"id"`
	Branch                string    `json:"branch"`
	RequirePullRequest    bool      `json:"require_pull_request"`
	RequiredApprovals     int       `json:"required_approvals"`
	RequiredStatusChecks  []string  `json:"required_status_checks"`
	BlockOnChangeRequests bool      `json:"block_on_change_requests"`
	AllowForcePushes      bool      `json:"allow_force_pushes"`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`
}

type MergeCheck struct {
	Allowed           bool
	Reasons           []string
	Protection        *BranchProtection
	Approvals         int
	RequiredApprovals int
	ChangeRequests    int
	StaleReviews      int
	Statuses          []CommitStatus
	MissingChecks     []string
	FailingChecks     []string
}

type CommitStatus struct {
	ID          int64     `json:"id"`
	SHA         string    `json:"sha"`
	Context     string    `json:"context"`
	State       string    `json:"state"`
	Description string    `json:"description"`
	TargetURL   string    `json:"target_url"`
	Creator     string    `json:"creator"`
	CreatedAt   time.Time `json:"created_at"`
}

type WorkflowRun struct {
	ID           int64         `json:"id"`
	Number       int           `json:"number"`
	Owner        string        `json:"owner"`
	Repo         string        `json:"repo"`
	WorkflowName string        `json:"workflow_name"`
	WorkflowPath string        `json:"workflow_path"`
	Trigger      string        `json:"trigger"`
	Ref          string        `json:"ref"`
	SHA          string        `json:"sha"`
	Status       string        `json:"status"`
	Conclusion   string        `json:"conclusion"`
	Jobs         []WorkflowJob `json:"jobs"`
	CreatedAt    time.Time     `json:"created_at"`
	StartedAt    *time.Time    `json:"started_at,omitempty"`
	CompletedAt  *time.Time    `json:"completed_at,omitempty"`
}

type WorkflowJob struct {
	ID          int64      `json:"id"`
	RunID       int64      `json:"run_id"`
	Name        string     `json:"name"`
	Status      string     `json:"status"`
	Conclusion  string     `json:"conclusion"`
	Log         string     `json:"log"`
	StepsJSON   string     `json:"-"`
	Labels      []string   `json:"labels"`
	CreatedAt   time.Time  `json:"created_at"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
}

type RunnerRegistrationToken struct {
	ID        int64      `json:"id"`
	Name      string     `json:"name"`
	Prefix    string     `json:"prefix"`
	Labels    []string   `json:"labels"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	UsedAt    *time.Time `json:"used_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

type RunnerAgent struct {
	ID         int64     `json:"id"`
	RepoID     int64     `json:"repo_id"`
	Owner      string    `json:"owner"`
	Repo       string    `json:"repo"`
	Name       string    `json:"name"`
	Prefix     string    `json:"prefix"`
	Labels     []string  `json:"labels"`
	Status     string    `json:"status"`
	LastSeenAt time.Time `json:"last_seen_at"`
	CreatedAt  time.Time `json:"created_at"`
}

type WorkflowSecret struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type WorkflowArtifact struct {
	ID        int64     `json:"id"`
	RunID     int64     `json:"run_id"`
	JobID     int64     `json:"job_id"`
	Name      string    `json:"name"`
	DiskPath  string    `json:"-"`
	SizeBytes int64     `json:"size_bytes"`
	CreatedAt time.Time `json:"created_at"`
}

type Release struct {
	ID          int64      `json:"id"`
	Owner       string     `json:"owner"`
	Repo        string     `json:"repo"`
	TagName     string     `json:"tag_name"`
	Title       string     `json:"title"`
	Notes       string     `json:"notes"`
	Draft       bool       `json:"draft"`
	Prerelease  bool       `json:"prerelease"`
	Author      string     `json:"author"`
	CreatedAt   time.Time  `json:"created_at"`
	PublishedAt *time.Time `json:"published_at,omitempty"`
}

type PersonalAccessToken struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
}

type SearchResult struct {
	Type      string
	Title     string
	URL       string
	Repo      string
	Status    string
	Snippet   string
	CreatedAt time.Time
}

type SearchFilters struct {
	Type   string
	Repo   string
	Status string
	Author string
}

type Notification struct {
	ID        int64      `json:"id"`
	Repo      string     `json:"repo"`
	Actor     string     `json:"actor"`
	EventType string     `json:"event_type"`
	Subject   string     `json:"subject"`
	URL       string     `json:"url"`
	ReadAt    *time.Time `json:"read_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

type Webhook struct {
	ID        int       `json:"id"`
	Owner     string    `json:"owner"`
	Repo      string    `json:"repo"`
	URL       string    `json:"url"`
	Secret    string    `json:"secret"`
	Events    []string  `json:"events"`
	CreatedAt time.Time `json:"created_at"`
}

type WebhookDelivery struct {
	ID           int64     `json:"id"`
	WebhookID    int       `json:"webhook_id"`
	EventType    string    `json:"event_type"`
	StatusCode   int       `json:"status_code"`
	Success      bool      `json:"success"`
	Error        string    `json:"error"`
	RequestBody  string    `json:"request_body"`
	ResponseBody string    `json:"response_body"`
	CreatedAt    time.Time `json:"created_at"`
}

type EmailOutboxEntry struct {
	ID        int       `json:"id"`
	To        string    `json:"to"`
	Subject   string    `json:"subject"`
	Text      string    `json:"text"`
	Provider  string    `json:"provider"`
	Status    string    `json:"status"`
	Error     string    `json:"error"`
	CreatedAt time.Time `json:"created_at"`
}

type User struct {
	ID                        int64      `json:"-"`
	Username                  string     `json:"username"`
	Email                     string     `json:"email"`
	PasswordHash              string     `json:"password_hash"`
	EmailVerifiedAt           *time.Time `json:"email_verified_at,omitempty"`
	EmailNotificationsEnabled bool       `json:"email_notifications_enabled"`
	TOTPSecret                string     `json:"-"`
	TOTPEnabledAt             *time.Time `json:"totp_enabled_at,omitempty"`
	ProfilePictureURL         string     `json:"profile_picture_url,omitempty"`
	SSHKeys                   []SSHKey   `json:"ssh_keys"`
	CreatedAt                 time.Time  `json:"created_at"`
}

type Session struct {
	ID        int64     `json:"id"`
	Current   bool      `json:"current"`
	UserAgent string    `json:"user_agent"`
	IPAddress string    `json:"ip_address"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

type SSHKey struct {
	Name        string    `json:"name"`
	Authorized  string    `json:"authorized"`
	Fingerprint string    `json:"fingerprint"`
	CreatedAt   time.Time `json:"created_at"`
}

type Organization struct {
	ID          int64     `json:"-"`
	Name        string    `json:"name"`
	DisplayName string    `json:"display_name"`
	Role        string    `json:"role,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	JoinedAt    time.Time `json:"joined_at,omitempty"`
}

type OrganizationInvitation struct {
	ID         int64      `json:"id"`
	Org        string     `json:"org"`
	Email      string     `json:"email"`
	Role       string     `json:"role"`
	Prefix     string     `json:"prefix"`
	InvitedBy  string     `json:"invited_by"`
	AcceptedBy string     `json:"accepted_by,omitempty"`
	ExpiresAt  time.Time  `json:"expires_at"`
	AcceptedAt *time.Time `json:"accepted_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

type OrganizationTeam struct {
	ID          int64                `json:"id"`
	Org         string               `json:"org"`
	Name        string               `json:"name"`
	Description string               `json:"description"`
	Members     []Collaborator       `json:"members,omitempty"`
	Repos       []TeamRepoPermission `json:"repos,omitempty"`
	CreatedAt   time.Time            `json:"created_at"`
}

type TeamRepoPermission struct {
	Owner string `json:"owner"`
	Repo  string `json:"repo"`
	Role  string `json:"role"`
}

type AuditLogEntry struct {
	ID        int64     `json:"id"`
	Actor     string    `json:"actor"`
	Action    string    `json:"action"`
	Subject   string    `json:"subject"`
	CreatedAt time.Time `json:"created_at"`
}

type Collaborator struct {
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

type Store struct {
	dataDir  string
	reposDir string
	db       *pgxpool.Pool
}

func New(dataDir string) (*Store, error) {
	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		return nil, errors.New("DATABASE_URL is required; start PostgreSQL and set DATABASE_URL")
	}
	return NewPostgres(context.Background(), dataDir, databaseURL)
}

func NewPostgres(ctx context.Context, dataDir, databaseURL string) (*Store, error) {
	reposDir := filepath.Join(dataDir, "repositories")
	if err := os.MkdirAll(reposDir, 0o755); err != nil {
		return nil, err
	}
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, err
	}
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(ctx); err != nil {
		db.Close()
		return nil, err
	}
	s := &Store{dataDir: dataDir, reposDir: reposDir, db: db}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.ImportJSON(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() {
	if s.db != nil {
		s.db.Close()
	}
}

func (s *Store) DataDir() string {
	return s.dataDir
}

func (s *Store) RepositoriesDir() string {
	return s.reposDir
}

func (s *Store) DB() *pgxpool.Pool {
	return s.db
}

func (s *Store) RegisterUser(username, email, password string) (User, error) {
	username = strings.TrimSpace(username)
	email = strings.TrimSpace(email)
	if err := validateSlug("username", username); err != nil {
		return User{}, err
	}
	if !strings.Contains(email, "@") {
		return User{}, errors.New("email must look like an email address")
	}
	if len(password) < 8 {
		return User{}, errors.New("password must be at least 8 characters")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return User{}, err
	}
	var user User
	err = s.db.QueryRow(context.Background(), `
		INSERT INTO users (username, email, password_hash)
		VALUES ($1, $2, $3)
		RETURNING id, username, email, password_hash, email_verified_at, email_notifications_enabled, totp_secret, totp_enabled_at, profile_picture_url, created_at
	`, username, email, string(hash)).Scan(&user.ID, &user.Username, &user.Email, &user.PasswordHash, &user.EmailVerifiedAt, &user.EmailNotificationsEnabled, &user.TOTPSecret, &user.TOTPEnabledAt, &user.ProfilePictureURL, &user.CreatedAt)
	if err != nil {
		return User{}, mapConstraintError(err, "user already exists")
	}
	return s.hydrateUserKeys(context.Background(), user)
}

func (s *Store) AuthenticateUser(username, password string) (User, bool) {
	user, ok := s.User(username)
	if !ok {
		return User{}, false
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return User{}, false
	}
	return user, true
}

func (s *Store) User(username string) (User, bool) {
	var user User
	err := s.db.QueryRow(context.Background(), `
		SELECT id, username, email, password_hash, email_verified_at, email_notifications_enabled, totp_secret, totp_enabled_at, profile_picture_url, created_at
		FROM users
		WHERE lower(username) = lower($1)
	`, strings.TrimSpace(username)).Scan(&user.ID, &user.Username, &user.Email, &user.PasswordHash, &user.EmailVerifiedAt, &user.EmailNotificationsEnabled, &user.TOTPSecret, &user.TOTPEnabledAt, &user.ProfilePictureURL, &user.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, false
	}
	if err != nil {
		return User{}, false
	}
	user, err = s.hydrateUserKeys(context.Background(), user)
	if err != nil {
		return User{}, false
	}
	return user, true
}

func (s *Store) AddSSHKey(username, name, authorized string) (SSHKey, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "development key"
	}
	publicKey, _, _, _, err := ssh.ParseAuthorizedKey([]byte(strings.TrimSpace(authorized)))
	if err != nil {
		return SSHKey{}, fmt.Errorf("invalid SSH public key: %w", err)
	}
	user, ok := s.User(username)
	if !ok {
		return SSHKey{}, errors.New("user not found")
	}
	key := SSHKey{
		Name:        name,
		Authorized:  strings.TrimSpace(string(ssh.MarshalAuthorizedKey(publicKey))),
		Fingerprint: ssh.FingerprintSHA256(publicKey),
	}
	err = s.db.QueryRow(context.Background(), `
		INSERT INTO ssh_keys (user_id, name, authorized_key, fingerprint)
		VALUES ($1, $2, $3, $4)
		RETURNING name, authorized_key, fingerprint, created_at
	`, user.ID, key.Name, key.Authorized, key.Fingerprint).Scan(&key.Name, &key.Authorized, &key.Fingerprint, &key.CreatedAt)
	if err != nil {
		return SSHKey{}, mapConstraintError(err, "this SSH key is already registered")
	}
	return key, nil
}

func (s *Store) UserByPublicKey(publicKey ssh.PublicKey) (User, bool) {
	fingerprint := ssh.FingerprintSHA256(publicKey)
	var user User
	err := s.db.QueryRow(context.Background(), `
		SELECT u.id, u.username, u.email, u.password_hash, u.email_verified_at, u.email_notifications_enabled, u.totp_secret, u.totp_enabled_at, u.profile_picture_url, u.created_at
		FROM users u
		JOIN ssh_keys k ON k.user_id = u.id
		WHERE k.fingerprint = $1
	`, fingerprint).Scan(&user.ID, &user.Username, &user.Email, &user.PasswordHash, &user.EmailVerifiedAt, &user.EmailNotificationsEnabled, &user.TOTPSecret, &user.TOTPEnabledAt, &user.ProfilePictureURL, &user.CreatedAt)
	if err != nil {
		return User{}, false
	}
	rows, err := s.db.Query(context.Background(), `SELECT authorized_key FROM ssh_keys WHERE user_id = $1`, user.ID)
	if err != nil {
		return User{}, false
	}
	defer rows.Close()
	marshaled := publicKey.Marshal()
	for rows.Next() {
		var authorized string
		if rows.Scan(&authorized) != nil {
			continue
		}
		registered, _, _, _, err := ssh.ParseAuthorizedKey([]byte(authorized))
		if err == nil && bytes.Equal(registered.Marshal(), marshaled) {
			user, _ = s.hydrateUserKeys(context.Background(), user)
			return user, true
		}
	}
	return User{}, false
}

func (s *Store) CanGitAccess(username, owner, name, service string) bool {
	required := "read"
	if service == "git-receive-pack" {
		required = "write"
	}
	return s.HasRepoRole(username, owner, strings.TrimSuffix(name, ".git"), required)
}

func (s *Store) CreateSession(username string, ttl time.Duration, details ...string) (string, error) {
	user, ok := s.User(username)
	if !ok {
		return "", errors.New("user not found")
	}
	userAgent, ipAddress := "", ""
	if len(details) > 0 {
		userAgent = strings.TrimSpace(details[0])
	}
	if len(details) > 1 {
		ipAddress = strings.TrimSpace(details[1])
	}
	token, err := randomToken()
	if err != nil {
		return "", err
	}
	_, err = s.db.Exec(context.Background(), `
		INSERT INTO sessions (token_hash, user_id, user_agent, ip_address, expires_at)
		VALUES ($1, $2, $3, $4, $5)
	`, hashToken(token), user.ID, userAgent, ipAddress, time.Now().UTC().Add(ttl))
	if err != nil {
		return "", err
	}
	return token, nil
}

func (s *Store) UserBySessionToken(token string) (User, bool) {
	if strings.TrimSpace(token) == "" {
		return User{}, false
	}
	var user User
	err := s.db.QueryRow(context.Background(), `
		SELECT u.id, u.username, u.email, u.password_hash, u.email_verified_at, u.email_notifications_enabled, u.totp_secret, u.totp_enabled_at, u.profile_picture_url, u.created_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > now()
	`, hashToken(token)).Scan(&user.ID, &user.Username, &user.Email, &user.PasswordHash, &user.EmailVerifiedAt, &user.EmailNotificationsEnabled, &user.TOTPSecret, &user.TOTPEnabledAt, &user.ProfilePictureURL, &user.CreatedAt)
	if err != nil {
		return User{}, false
	}
	user, err = s.hydrateUserKeys(context.Background(), user)
	return user, err == nil
}

func (s *Store) DeleteSession(token string) {
	_, _ = s.db.Exec(context.Background(), `DELETE FROM sessions WHERE token_hash = $1`, hashToken(token))
}

func (s *Store) SetEmailNotifications(username string, enabled bool) error {
	user, ok := s.User(username)
	if !ok {
		return errors.New("user not found")
	}
	_, err := s.db.Exec(context.Background(), `UPDATE users SET email_notifications_enabled = $1 WHERE id = $2`, enabled, user.ID)
	return err
}

func (s *Store) SetProfilePicture(username, pictureURL string) error {
	user, ok := s.User(username)
	if !ok {
		return errors.New("user not found")
	}
	_, err := s.db.Exec(context.Background(), `UPDATE users SET profile_picture_url = $1 WHERE id = $2`, strings.TrimSpace(pictureURL), user.ID)
	return err
}

func (s *Store) Sessions(username, currentToken string) []Session {
	user, ok := s.User(username)
	if !ok {
		return nil
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT id, token_hash, user_agent, ip_address, expires_at, created_at
		FROM sessions
		WHERE user_id = $1 AND expires_at > now()
		ORDER BY created_at DESC
	`, user.ID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	currentHash := hashToken(currentToken)
	var sessions []Session
	for rows.Next() {
		var session Session
		var tokenHash string
		if rows.Scan(&session.ID, &tokenHash, &session.UserAgent, &session.IPAddress, &session.ExpiresAt, &session.CreatedAt) == nil {
			session.Current = tokenHash == currentHash
			sessions = append(sessions, session)
		}
	}
	return sessions
}

func (s *Store) DeleteSessionByID(username string, id int64) error {
	user, ok := s.User(username)
	if !ok {
		return errors.New("user not found")
	}
	_, err := s.db.Exec(context.Background(), `DELETE FROM sessions WHERE user_id = $1 AND id = $2`, user.ID, id)
	return err
}

func (s *Store) CreateEmailVerificationToken(username string, ttl time.Duration) (string, error) {
	user, ok := s.User(username)
	if !ok {
		return "", errors.New("user not found")
	}
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	raw, err := randomToken()
	if err != nil {
		return "", err
	}
	raw = "gtv_" + raw
	_, err = s.db.Exec(context.Background(), `
		INSERT INTO email_verification_tokens (user_id, token_hash, token_prefix, expires_at)
		VALUES ($1, $2, $3, now() + $4::interval)
	`, user.ID, hashToken(raw), tokenPrefix(raw), fmt.Sprintf("%d seconds", int(ttl.Seconds())))
	return raw, err
}

func (s *Store) VerifyEmail(raw string) error {
	tag, err := s.db.Exec(context.Background(), `
		WITH used AS (
			UPDATE email_verification_tokens
			SET used_at = now()
			WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now()
			RETURNING user_id
		)
		UPDATE users SET email_verified_at = now()
		WHERE id IN (SELECT user_id FROM used)
	`, hashToken(strings.TrimSpace(raw)))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errors.New("verification token is invalid or expired")
	}
	return nil
}

func (s *Store) CreatePasswordResetToken(email string, ttl time.Duration) (string, User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	var user User
	err := s.db.QueryRow(context.Background(), `
		SELECT id, username, email, password_hash, email_verified_at, email_notifications_enabled, totp_secret, totp_enabled_at, profile_picture_url, created_at
		FROM users
		WHERE lower(email) = lower($1)
	`, email).Scan(&user.ID, &user.Username, &user.Email, &user.PasswordHash, &user.EmailVerifiedAt, &user.EmailNotificationsEnabled, &user.TOTPSecret, &user.TOTPEnabledAt, &user.ProfilePictureURL, &user.CreatedAt)
	if err != nil {
		return "", User{}, errors.New("user not found")
	}
	if ttl <= 0 {
		ttl = time.Hour
	}
	raw, err := randomToken()
	if err != nil {
		return "", User{}, err
	}
	raw = "gtrp_" + raw
	_, err = s.db.Exec(context.Background(), `
		INSERT INTO password_reset_tokens (user_id, token_hash, token_prefix, expires_at)
		VALUES ($1, $2, $3, now() + $4::interval)
	`, user.ID, hashToken(raw), tokenPrefix(raw), fmt.Sprintf("%d seconds", int(ttl.Seconds())))
	return raw, user, err
}

func (s *Store) ResetPassword(raw, password string) error {
	if len(password) < 8 {
		return errors.New("password must be at least 8 characters")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin(context.Background())
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	var userID int64
	if err := tx.QueryRow(context.Background(), `
		UPDATE password_reset_tokens
		SET used_at = now()
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now()
		RETURNING user_id
	`, hashToken(strings.TrimSpace(raw))).Scan(&userID); err != nil {
		return errors.New("password reset token is invalid or expired")
	}
	if _, err := tx.Exec(context.Background(), `UPDATE users SET password_hash = $1 WHERE id = $2`, string(hash), userID); err != nil {
		return err
	}
	if _, err := tx.Exec(context.Background(), `DELETE FROM sessions WHERE user_id = $1`, userID); err != nil {
		return err
	}
	return tx.Commit(context.Background())
}

func (s *Store) EnsureTOTPSecret(username string) (string, error) {
	user, ok := s.User(username)
	if !ok {
		return "", errors.New("user not found")
	}
	if user.TOTPSecret != "" {
		return user.TOTPSecret, nil
	}
	var data [20]byte
	if _, err := rand.Read(data[:]); err != nil {
		return "", err
	}
	secret := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(data[:])
	_, err := s.db.Exec(context.Background(), `UPDATE users SET totp_secret = $1 WHERE id = $2`, secret, user.ID)
	return secret, err
}

func (s *Store) SetTOTPEnabled(username, code string, enabled bool) error {
	user, ok := s.User(username)
	if !ok {
		return errors.New("user not found")
	}
	if enabled {
		if user.TOTPSecret == "" || !VerifyTOTP(user.TOTPSecret, code, time.Now()) {
			return errors.New("invalid authenticator code")
		}
		_, err := s.db.Exec(context.Background(), `UPDATE users SET totp_enabled_at = now() WHERE id = $1`, user.ID)
		return err
	}
	_, err := s.db.Exec(context.Background(), `UPDATE users SET totp_enabled_at = NULL WHERE id = $1`, user.ID)
	return err
}

func VerifyTOTP(secret, code string, now time.Time) bool {
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return false
	}
	for offset := -1; offset <= 1; offset++ {
		if totpCode(secret, now.Add(time.Duration(offset)*30*time.Second)) == code {
			return true
		}
	}
	return false
}

func totpCode(secret string, now time.Time) string {
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(strings.TrimSpace(secret)))
	if err != nil {
		return ""
	}
	counter := uint64(now.Unix() / 30)
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(msg[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := (uint32(sum[offset])&0x7f)<<24 | (uint32(sum[offset+1])&0xff)<<16 | (uint32(sum[offset+2])&0xff)<<8 | (uint32(sum[offset+3]) & 0xff)
	return fmt.Sprintf("%06d", value%uint32(math.Pow10(6)))
}

func (s *Store) Create(owner, name, description string) (Repository, error) {
	owner = strings.TrimSpace(owner)
	name = strings.TrimSuffix(strings.TrimSpace(name), ".git")
	description = strings.TrimSpace(description)
	if err := validateSlug("owner", owner); err != nil {
		return Repository{}, err
	}
	if err := validateSlug("repository", name); err != nil {
		return Repository{}, err
	}
	user, userOwner := s.User(owner)
	org, orgOwner := s.Organization(owner)
	if !userOwner && !orgOwner {
		return Repository{}, errors.New("owner user or organization not found")
	}
	repoPath := s.pathFor(owner, name)
	if err := os.MkdirAll(filepath.Dir(repoPath), 0o755); err != nil {
		return Repository{}, err
	}
	if _, err := os.Stat(repoPath); errors.Is(err, os.ErrNotExist) {
		cmd := exec.Command("git", "init", "--bare", "--initial-branch=main", repoPath)
		if out, err := cmd.CombinedOutput(); err != nil {
			return Repository{}, fmt.Errorf("git init failed: %w: %s", err, strings.TrimSpace(string(out)))
		}
	}
	if err := os.WriteFile(filepath.Join(repoPath, "description"), []byte(description+"\n"), 0o644); err != nil {
		return Repository{}, err
	}
	var repo Repository
	var err error
	if userOwner {
		err = s.db.QueryRow(context.Background(), `
				INSERT INTO repositories (owner_user_id, owner_type, owner_name, name, description, disk_path, visibility)
				VALUES ($1, 'user', $2, $3, $4, $5, 'private')
				RETURNING id, COALESCE(owner_user_id, 0), owner_org_id, owner_type, owner_name, name, description, disk_path, visibility, created_at
			`, user.ID, user.Username, name, description, repoPath).Scan(
			&repo.ID, &repo.OwnerID, &repo.OwnerOrgID, &repo.OwnerType, &repo.Owner, &repo.Name, &repo.Description, &repo.DiskPath, &repo.Visibility, &repo.CreatedAt,
		)
	} else {
		err = s.db.QueryRow(context.Background(), `
				INSERT INTO repositories (owner_user_id, owner_org_id, owner_type, owner_name, name, description, disk_path, visibility)
				VALUES (NULL, $1, 'org', $2, $3, $4, $5, 'private')
				RETURNING id, COALESCE(owner_user_id, 0), owner_org_id, owner_type, owner_name, name, description, disk_path, visibility, created_at
			`, org.ID, org.Name, name, description, repoPath).Scan(
			&repo.ID, &repo.OwnerID, &repo.OwnerOrgID, &repo.OwnerType, &repo.Owner, &repo.Name, &repo.Description, &repo.DiskPath, &repo.Visibility, &repo.CreatedAt,
		)
	}
	if err != nil {
		return Repository{}, mapConstraintError(err, fmt.Sprintf("repository %s/%s already exists", owner, name))
	}
	if userOwner {
		_ = s.WatchRepository(user.Username, repo.Owner, repo.Name)
	}
	return repo, nil
}

func (s *Store) ImportGitRepository(owner, name, description, remote string) (Repository, error) {
	remote = strings.TrimSpace(remote)
	if remote == "" {
		return Repository{}, errors.New("remote URL is required")
	}
	repo, err := s.Create(owner, name, description)
	if err != nil {
		return Repository{}, err
	}
	if err := fetchMirror(repo.DiskPath, remote); err != nil {
		return Repository{}, err
	}
	return repo, nil
}

func (s *Store) List() []Repository {
	rows, err := s.db.Query(context.Background(), `
		SELECT id, COALESCE(owner_user_id, 0), owner_org_id, owner_type, owner_name, name, description, disk_path, visibility, created_at
		FROM repositories
		ORDER BY lower(owner_name), lower(name)
	`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var repos []Repository
	for rows.Next() {
		repo, err := scanRepo(rows)
		if err == nil {
			repos = append(repos, repo)
		}
	}
	return repos
}

func (s *Store) Get(owner, name string) (Repository, bool) {
	var repo Repository
	err := s.db.QueryRow(context.Background(), `
		SELECT id, COALESCE(owner_user_id, 0), owner_org_id, owner_type, owner_name, name, description, disk_path, visibility, created_at
		FROM repositories
		WHERE lower(owner_name) = lower($1) AND lower(name) = lower($2)
	`, owner, strings.TrimSuffix(name, ".git")).Scan(
		&repo.ID, &repo.OwnerID, &repo.OwnerOrgID, &repo.OwnerType, &repo.Owner, &repo.Name, &repo.Description, &repo.DiskPath, &repo.Visibility, &repo.CreatedAt,
	)
	if err != nil {
		return Repository{}, false
	}
	return repo, true
}

func (s *Store) Path(owner, name string) (string, error) {
	repo, ok := s.Get(owner, name)
	if !ok {
		return "", errors.New("repository not found")
	}
	if repo.DiskPath != "" {
		return repo.DiskPath, nil
	}
	return s.pathFor(owner, strings.TrimSuffix(name, ".git")), nil
}

func (s *Store) CreateIssue(owner, repoName, author, title, body string) (Issue, error) {
	title = strings.TrimSpace(title)
	body = strings.TrimSpace(body)
	if title == "" {
		return Issue{}, errors.New("title is required")
	}
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return Issue{}, err
	}
	authorUser, ok := s.User(author)
	if !ok {
		return Issue{}, errors.New("author user not found")
	}
	var issue Issue
	err = s.db.QueryRow(context.Background(), `
		WITH next_number AS (
			SELECT COALESCE(MAX(number), 0) + 1 AS n FROM issues WHERE repo_id = $1
		)
		INSERT INTO issues (repo_id, number, title, body, author_user_id, status)
		SELECT $1, n, $2, $3, $4, $5 FROM next_number
		RETURNING number, title, body, status, created_at, updated_at
	`, repo.ID, title, body, authorUser.ID, StatusOpen).Scan(&issue.ID, &issue.Title, &issue.Body, &issue.Status, &issue.CreatedAt, &issue.UpdatedAt)
	if err != nil {
		return Issue{}, err
	}
	issue.Owner, issue.Repo, issue.Author = repo.Owner, repo.Name, authorUser.Username
	return issue, nil
}

func (s *Store) Issues(owner, repoName string) []Issue {
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return nil
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT i.number, r.owner_name, r.name, i.title, i.body, u.username, i.status, i.created_at, i.updated_at
		FROM issues i
		JOIN repositories r ON r.id = i.repo_id
		JOIN users u ON u.id = i.author_user_id
		WHERE i.repo_id = $1
		ORDER BY i.number DESC
	`, repo.ID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var issues []Issue
	for rows.Next() {
		var issue Issue
		if rows.Scan(&issue.ID, &issue.Owner, &issue.Repo, &issue.Title, &issue.Body, &issue.Author, &issue.Status, &issue.CreatedAt, &issue.UpdatedAt) == nil {
			s.hydrateIssueMetadata(&issue)
			issues = append(issues, issue)
		}
	}
	return issues
}

func (s *Store) Issue(owner, repoName string, id int) (Issue, bool) {
	issue, ok := s.issueWithoutComments(owner, repoName, id)
	if !ok {
		return Issue{}, false
	}
	s.hydrateIssueMetadata(&issue)
	issue.Comments = s.issueComments(owner, repoName, id)
	return issue, true
}

func (s *Store) AddIssueComment(owner, repoName string, id int, author, body string) (Issue, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return Issue{}, errors.New("comment body is required")
	}
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return Issue{}, err
	}
	authorUser, ok := s.User(author)
	if !ok {
		return Issue{}, errors.New("author user not found")
	}
	var issueID int64
	if err := s.db.QueryRow(context.Background(), `SELECT id FROM issues WHERE repo_id = $1 AND number = $2`, repo.ID, id).Scan(&issueID); err != nil {
		return Issue{}, errors.New("issue not found")
	}
	_, err = s.db.Exec(context.Background(), `
		WITH next_number AS (
			SELECT COALESCE(MAX(number), 0) + 1 AS n FROM issue_comments WHERE issue_id = $1
		)
		INSERT INTO issue_comments (issue_id, number, author_user_id, body)
		SELECT $1, n, $2, $3 FROM next_number
	`, issueID, authorUser.ID, body)
	if err != nil {
		return Issue{}, err
	}
	_, _ = s.db.Exec(context.Background(), `UPDATE issues SET updated_at = now() WHERE id = $1`, issueID)
	issue, _ := s.Issue(owner, repoName, id)
	return issue, nil
}

func (s *Store) CreateLabel(owner, repoName, name, color, description string) (Label, error) {
	name = strings.TrimSpace(name)
	color = strings.TrimPrefix(strings.TrimSpace(color), "#")
	description = strings.TrimSpace(description)
	if name == "" {
		return Label{}, errors.New("label name is required")
	}
	if color == "" {
		color = "6b7280"
	}
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return Label{}, err
	}
	var label Label
	err = s.db.QueryRow(context.Background(), `
		INSERT INTO repo_labels (repo_id, name, color, description)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (repo_id, lower(name)) DO UPDATE SET color = EXCLUDED.color, description = EXCLUDED.description
		RETURNING id, name, color, description, created_at
	`, repo.ID, name, color, description).Scan(&label.ID, &label.Name, &label.Color, &label.Description, &label.CreatedAt)
	return label, err
}

func (s *Store) Labels(owner, repoName string) []Label {
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return nil
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT id, name, color, description, created_at
		FROM repo_labels
		WHERE repo_id = $1
		ORDER BY lower(name)
	`, repo.ID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var labels []Label
	for rows.Next() {
		var label Label
		if rows.Scan(&label.ID, &label.Name, &label.Color, &label.Description, &label.CreatedAt) == nil {
			labels = append(labels, label)
		}
	}
	return labels
}

func (s *Store) CreateMilestone(owner, repoName, title, description, dueOn string) (Milestone, error) {
	title = strings.TrimSpace(title)
	description = strings.TrimSpace(description)
	dueOn = strings.TrimSpace(dueOn)
	if title == "" {
		return Milestone{}, errors.New("milestone title is required")
	}
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return Milestone{}, err
	}
	var due any
	if dueOn != "" {
		parsed, err := time.Parse("2006-01-02", dueOn)
		if err != nil {
			return Milestone{}, errors.New("due date must be YYYY-MM-DD")
		}
		due = parsed
	}
	var milestone Milestone
	err = s.db.QueryRow(context.Background(), `
		WITH next_number AS (
			SELECT COALESCE(MAX(number), 0) + 1 AS n FROM milestones WHERE repo_id = $1
		)
		INSERT INTO milestones (repo_id, number, title, description, due_on, status)
		SELECT $1, n, $2, $3, $4, 'open' FROM next_number
		RETURNING number, title, description, to_char(due_on, 'YYYY-MM-DD'), status, created_at, updated_at
	`, repo.ID, title, description, due).Scan(&milestone.ID, &milestone.Title, &milestone.Description, &milestone.DueOn, &milestone.Status, &milestone.CreatedAt, &milestone.UpdatedAt)
	return milestone, err
}

func (s *Store) Milestones(owner, repoName string) []Milestone {
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return nil
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT number, title, description, to_char(due_on, 'YYYY-MM-DD'), status, created_at, updated_at
		FROM milestones
		WHERE repo_id = $1
		ORDER BY number DESC
	`, repo.ID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var milestones []Milestone
	for rows.Next() {
		var milestone Milestone
		if rows.Scan(&milestone.ID, &milestone.Title, &milestone.Description, &milestone.DueOn, &milestone.Status, &milestone.CreatedAt, &milestone.UpdatedAt) == nil {
			milestones = append(milestones, milestone)
		}
	}
	return milestones
}

func (s *Store) SetIssueMetadata(owner, repoName string, id int, labelsCSV, assigneesCSV, milestoneNumber string) (Issue, error) {
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return Issue{}, err
	}
	tx, err := s.db.Begin(context.Background())
	if err != nil {
		return Issue{}, err
	}
	defer tx.Rollback(context.Background())

	var issueID int64
	if err := tx.QueryRow(context.Background(), `SELECT id FROM issues WHERE repo_id = $1 AND number = $2`, repo.ID, id).Scan(&issueID); err != nil {
		return Issue{}, errors.New("issue not found")
	}
	var milestoneID any
	milestoneNumber = strings.TrimSpace(milestoneNumber)
	if milestoneNumber != "" {
		var mid int64
		if err := tx.QueryRow(context.Background(), `SELECT id FROM milestones WHERE repo_id = $1 AND number::text = $2`, repo.ID, milestoneNumber).Scan(&mid); err != nil {
			return Issue{}, errors.New("milestone not found")
		}
		milestoneID = mid
	}
	if _, err := tx.Exec(context.Background(), `UPDATE issues SET milestone_id = $1, updated_at = now() WHERE id = $2`, milestoneID, issueID); err != nil {
		return Issue{}, err
	}

	if _, err := tx.Exec(context.Background(), `DELETE FROM issue_labels WHERE issue_id = $1`, issueID); err != nil {
		return Issue{}, err
	}
	for _, labelName := range splitCSV(labelsCSV) {
		var labelID int64
		if err := tx.QueryRow(context.Background(), `
			INSERT INTO repo_labels (repo_id, name)
			VALUES ($1, $2)
			ON CONFLICT (repo_id, lower(name)) DO UPDATE SET name = repo_labels.name
			RETURNING id
		`, repo.ID, labelName).Scan(&labelID); err != nil {
			return Issue{}, err
		}
		if _, err := tx.Exec(context.Background(), `INSERT INTO issue_labels (issue_id, label_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, issueID, labelID); err != nil {
			return Issue{}, err
		}
	}

	if _, err := tx.Exec(context.Background(), `DELETE FROM issue_assignees WHERE issue_id = $1`, issueID); err != nil {
		return Issue{}, err
	}
	for _, username := range splitCSV(assigneesCSV) {
		user, ok := s.User(username)
		if !ok {
			return Issue{}, fmt.Errorf("assignee %q not found", username)
		}
		if _, err := tx.Exec(context.Background(), `INSERT INTO issue_assignees (issue_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, issueID, user.ID); err != nil {
			return Issue{}, err
		}
	}
	if err := tx.Commit(context.Background()); err != nil {
		return Issue{}, err
	}
	issue, _ := s.Issue(owner, repoName, id)
	return issue, nil
}

func (s *Store) SetIssueStatus(owner, repoName string, id int, status string) (Issue, error) {
	if status != StatusOpen && status != StatusClosed {
		return Issue{}, errors.New("invalid issue status")
	}
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return Issue{}, err
	}
	tag, err := s.db.Exec(context.Background(), `UPDATE issues SET status = $1, updated_at = now() WHERE repo_id = $2 AND number = $3`, status, repo.ID, id)
	if err != nil {
		return Issue{}, err
	}
	if tag.RowsAffected() == 0 {
		return Issue{}, errors.New("issue not found")
	}
	issue, _ := s.Issue(owner, repoName, id)
	return issue, nil
}

func (s *Store) CreatePull(owner, repoName, author, title, body, base, head string) (PullRequest, error) {
	title = strings.TrimSpace(title)
	body = strings.TrimSpace(body)
	base = strings.TrimSpace(base)
	head = strings.TrimSpace(head)
	if title == "" || base == "" || head == "" {
		return PullRequest{}, errors.New("title, base, and head are required")
	}
	if base == head {
		return PullRequest{}, errors.New("base and head must be different branches")
	}
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return PullRequest{}, err
	}
	authorUser, ok := s.User(author)
	if !ok {
		return PullRequest{}, errors.New("author user not found")
	}
	var pr PullRequest
	err = s.db.QueryRow(context.Background(), `
		WITH next_number AS (
			SELECT COALESCE(MAX(number), 0) + 1 AS n FROM pull_requests WHERE repo_id = $1
		)
		INSERT INTO pull_requests (repo_id, number, title, body, author_user_id, base_ref, head_ref, status)
		SELECT $1, n, $2, $3, $4, $5, $6, $7 FROM next_number
		RETURNING number, title, body, base_ref, head_ref, status, created_at, updated_at, merged_at
	`, repo.ID, title, body, authorUser.ID, base, head, StatusOpen).Scan(&pr.ID, &pr.Title, &pr.Body, &pr.Base, &pr.Head, &pr.Status, &pr.CreatedAt, &pr.UpdatedAt, &pr.MergedAt)
	if err != nil {
		return PullRequest{}, err
	}
	pr.Owner, pr.Repo, pr.Author = repo.Owner, repo.Name, authorUser.Username
	return pr, nil
}

func (s *Store) Pulls(owner, repoName string) []PullRequest {
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return nil
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT p.number, r.owner_name, r.name, p.title, p.body, u.username, p.base_ref, p.head_ref, p.status, p.created_at, p.updated_at, p.merged_at
		FROM pull_requests p
		JOIN repositories r ON r.id = p.repo_id
		JOIN users u ON u.id = p.author_user_id
		WHERE p.repo_id = $1
		ORDER BY p.number DESC
	`, repo.ID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var pulls []PullRequest
	for rows.Next() {
		var pr PullRequest
		if rows.Scan(&pr.ID, &pr.Owner, &pr.Repo, &pr.Title, &pr.Body, &pr.Author, &pr.Base, &pr.Head, &pr.Status, &pr.CreatedAt, &pr.UpdatedAt, &pr.MergedAt) == nil {
			pulls = append(pulls, pr)
		}
	}
	return pulls
}

func (s *Store) Pull(owner, repoName string, id int) (PullRequest, bool) {
	pr, ok := s.pullWithoutComments(owner, repoName, id)
	if !ok {
		return PullRequest{}, false
	}
	pr.Comments = s.pullComments(owner, repoName, id)
	pr.Reviews = s.PullReviews(owner, repoName, id)
	pr.InlineComments = s.PullInlineComments(owner, repoName, id)
	return pr, true
}

func (s *Store) AddPullComment(owner, repoName string, id int, author, body string) (PullRequest, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return PullRequest{}, errors.New("comment body is required")
	}
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return PullRequest{}, err
	}
	authorUser, ok := s.User(author)
	if !ok {
		return PullRequest{}, errors.New("author user not found")
	}
	var pullID int64
	if err := s.db.QueryRow(context.Background(), `SELECT id FROM pull_requests WHERE repo_id = $1 AND number = $2`, repo.ID, id).Scan(&pullID); err != nil {
		return PullRequest{}, errors.New("pull request not found")
	}
	_, err = s.db.Exec(context.Background(), `
		WITH next_number AS (
			SELECT COALESCE(MAX(number), 0) + 1 AS n FROM pull_request_comments WHERE pull_request_id = $1
		)
		INSERT INTO pull_request_comments (pull_request_id, number, author_user_id, body)
		SELECT $1, n, $2, $3 FROM next_number
	`, pullID, authorUser.ID, body)
	if err != nil {
		return PullRequest{}, err
	}
	_, _ = s.db.Exec(context.Background(), `UPDATE pull_requests SET updated_at = now() WHERE id = $1`, pullID)
	pr, _ := s.Pull(owner, repoName, id)
	return pr, nil
}

func (s *Store) AddPullReview(owner, repoName string, id int, reviewer, state, body string, commitSHAs ...string) (PullReview, error) {
	state = strings.TrimSpace(state)
	body = strings.TrimSpace(body)
	commitSHA := ""
	if len(commitSHAs) > 0 {
		commitSHA = strings.TrimSpace(commitSHAs[0])
	}
	if state != "approved" && state != "changes_requested" && state != "commented" {
		return PullReview{}, errors.New("review state must be approved, changes_requested, or commented")
	}
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return PullReview{}, err
	}
	reviewerUser, ok := s.User(reviewer)
	if !ok {
		return PullReview{}, errors.New("reviewer user not found")
	}
	var pullID int64
	if err := s.db.QueryRow(context.Background(), `SELECT id FROM pull_requests WHERE repo_id = $1 AND number = $2`, repo.ID, id).Scan(&pullID); err != nil {
		return PullReview{}, errors.New("pull request not found")
	}
	var review PullReview
	err = s.db.QueryRow(context.Background(), `
		INSERT INTO pull_request_reviews (pull_request_id, reviewer_user_id, state, body, commit_sha)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, state, body, commit_sha, created_at
	`, pullID, reviewerUser.ID, state, body, commitSHA).Scan(&review.ID, &review.State, &review.Body, &review.CommitSHA, &review.CreatedAt)
	if err != nil {
		return PullReview{}, err
	}
	review.Reviewer = reviewerUser.Username
	_, _ = s.db.Exec(context.Background(), `UPDATE pull_requests SET updated_at = now() WHERE id = $1`, pullID)
	return review, nil
}

func (s *Store) PullReviews(owner, repoName string, id int) []PullReview {
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return nil
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT rv.id, u.username, rv.state, rv.body, rv.commit_sha, rv.created_at
		FROM pull_request_reviews rv
		JOIN pull_requests p ON p.id = rv.pull_request_id
		JOIN users u ON u.id = rv.reviewer_user_id
		WHERE p.repo_id = $1 AND p.number = $2
		ORDER BY rv.created_at, rv.id
	`, repo.ID, id)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var reviews []PullReview
	for rows.Next() {
		var review PullReview
		if rows.Scan(&review.ID, &review.Reviewer, &review.State, &review.Body, &review.CommitSHA, &review.CreatedAt) == nil {
			reviews = append(reviews, review)
		}
	}
	return reviews
}

func (s *Store) AddPullInlineComment(owner, repoName string, id int, author, commitSHA, filePath string, line int, side, body string) (PullInlineComment, error) {
	body = strings.TrimSpace(body)
	commitSHA = strings.TrimSpace(commitSHA)
	filePath = strings.Trim(strings.TrimSpace(filePath), "/")
	side = strings.TrimSpace(side)
	if side == "" {
		side = "new"
	}
	if body == "" || filePath == "" || line <= 0 {
		return PullInlineComment{}, errors.New("file, line, and body are required")
	}
	if side != "old" && side != "new" {
		return PullInlineComment{}, errors.New("comment side must be old or new")
	}
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return PullInlineComment{}, err
	}
	authorUser, ok := s.User(author)
	if !ok {
		return PullInlineComment{}, errors.New("author user not found")
	}
	var pullID int64
	if err := s.db.QueryRow(context.Background(), `SELECT id FROM pull_requests WHERE repo_id = $1 AND number = $2`, repo.ID, id).Scan(&pullID); err != nil {
		return PullInlineComment{}, errors.New("pull request not found")
	}
	var comment PullInlineComment
	err = s.db.QueryRow(context.Background(), `
		INSERT INTO pull_request_inline_comments (pull_request_id, author_user_id, commit_sha, file_path, line, side, body)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, commit_sha, file_path, line, side, body, created_at
	`, pullID, authorUser.ID, commitSHA, filePath, line, side, body).Scan(
		&comment.ID, &comment.CommitSHA, &comment.Path, &comment.Line, &comment.Side, &comment.Body, &comment.CreatedAt,
	)
	if err != nil {
		return PullInlineComment{}, err
	}
	comment.Author = authorUser.Username
	_, _ = s.db.Exec(context.Background(), `UPDATE pull_requests SET updated_at = now() WHERE id = $1`, pullID)
	return comment, nil
}

func (s *Store) PullInlineComments(owner, repoName string, id int) []PullInlineComment {
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return nil
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT c.id, u.username, c.commit_sha, c.file_path, c.line, c.side, c.body, c.created_at
		FROM pull_request_inline_comments c
		JOIN pull_requests p ON p.id = c.pull_request_id
		JOIN users u ON u.id = c.author_user_id
		WHERE p.repo_id = $1 AND p.number = $2
		ORDER BY c.file_path, c.line, c.created_at, c.id
	`, repo.ID, id)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var comments []PullInlineComment
	for rows.Next() {
		var comment PullInlineComment
		if rows.Scan(&comment.ID, &comment.Author, &comment.CommitSHA, &comment.Path, &comment.Line, &comment.Side, &comment.Body, &comment.CreatedAt) == nil {
			comments = append(comments, comment)
		}
	}
	return comments
}

func (s *Store) SaveBranchProtection(owner, repoName, branch string, requirePR bool, requiredApprovals int, requiredChecks []string, blockChanges, allowForce bool) (BranchProtection, error) {
	branch = strings.TrimSpace(branch)
	if branch == "" {
		return BranchProtection{}, errors.New("branch is required")
	}
	if requiredApprovals < 0 {
		return BranchProtection{}, errors.New("required approvals cannot be negative")
	}
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return BranchProtection{}, err
	}
	var rule BranchProtection
	checks := strings.Join(cleanList(requiredChecks), ",")
	err = s.db.QueryRow(context.Background(), `
		INSERT INTO branch_protections (repo_id, branch, require_pull_request, required_approvals, required_status_checks, block_on_change_requests, allow_force_pushes, updated_at)
		VALUES ($1, $2, $3, $4, string_to_array($5, ','), $6, $7, now())
		ON CONFLICT (repo_id, branch) DO UPDATE SET
			require_pull_request = EXCLUDED.require_pull_request,
			required_approvals = EXCLUDED.required_approvals,
			required_status_checks = EXCLUDED.required_status_checks,
			block_on_change_requests = EXCLUDED.block_on_change_requests,
			allow_force_pushes = EXCLUDED.allow_force_pushes,
			updated_at = now()
		RETURNING id, branch, require_pull_request, required_approvals, array_to_string(required_status_checks, ','), block_on_change_requests, allow_force_pushes, created_at, updated_at
	`, repo.ID, branch, requirePR, requiredApprovals, checks, blockChanges, allowForce).Scan(
		&rule.ID, &rule.Branch, &rule.RequirePullRequest, &rule.RequiredApprovals, &checks, &rule.BlockOnChangeRequests, &rule.AllowForcePushes, &rule.CreatedAt, &rule.UpdatedAt,
	)
	rule.RequiredStatusChecks = splitCSV(checks)
	return rule, err
}

func (s *Store) BranchProtections(owner, repoName string) []BranchProtection {
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return nil
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT id, branch, require_pull_request, required_approvals, array_to_string(required_status_checks, ','), block_on_change_requests, allow_force_pushes, created_at, updated_at
		FROM branch_protections
		WHERE repo_id = $1
		ORDER BY branch
	`, repo.ID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var rules []BranchProtection
	for rows.Next() {
		var rule BranchProtection
		var checks string
		if rows.Scan(&rule.ID, &rule.Branch, &rule.RequirePullRequest, &rule.RequiredApprovals, &checks, &rule.BlockOnChangeRequests, &rule.AllowForcePushes, &rule.CreatedAt, &rule.UpdatedAt) == nil {
			rule.RequiredStatusChecks = splitCSV(checks)
			rules = append(rules, rule)
		}
	}
	return rules
}

func (s *Store) BranchProtection(owner, repoName, branch string) (BranchProtection, bool) {
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return BranchProtection{}, false
	}
	var rule BranchProtection
	var checks string
	err = s.db.QueryRow(context.Background(), `
		SELECT id, branch, require_pull_request, required_approvals, array_to_string(required_status_checks, ','), block_on_change_requests, allow_force_pushes, created_at, updated_at
		FROM branch_protections
		WHERE repo_id = $1 AND branch = $2
	`, repo.ID, branch).Scan(&rule.ID, &rule.Branch, &rule.RequirePullRequest, &rule.RequiredApprovals, &checks, &rule.BlockOnChangeRequests, &rule.AllowForcePushes, &rule.CreatedAt, &rule.UpdatedAt)
	rule.RequiredStatusChecks = splitCSV(checks)
	return rule, err == nil
}

func (s *Store) MergeCheck(owner, repoName string, id int) MergeCheck {
	check := MergeCheck{Allowed: true}
	pr, ok := s.pullWithoutComments(owner, repoName, id)
	if !ok {
		return MergeCheck{Allowed: false, Reasons: []string{"pull request not found"}}
	}
	rule, ok := s.BranchProtection(owner, repoName, pr.Base)
	if !ok {
		return check
	}
	check.Protection = &rule
	check.RequiredApprovals = rule.RequiredApprovals

	latest := s.latestReviewStates(owner, repoName, id)
	for reviewer, state := range latest {
		if strings.EqualFold(reviewer, pr.Author) {
			continue
		}
		switch state {
		case "approved":
			check.Approvals++
		case "changes_requested":
			check.ChangeRequests++
		}
	}
	if rule.RequiredApprovals > check.Approvals {
		check.Allowed = false
		check.Reasons = append(check.Reasons, fmt.Sprintf("%d approval(s) required", rule.RequiredApprovals))
	}
	if rule.BlockOnChangeRequests && check.ChangeRequests > 0 {
		check.Allowed = false
		check.Reasons = append(check.Reasons, "changes requested")
	}
	return check
}

func (s *Store) MergeCheckForCommit(owner, repoName string, id int, sha string) MergeCheck {
	check := s.MergeCheck(owner, repoName, id)
	if check.Protection != nil {
		check.Approvals = 0
		check.ChangeRequests = 0
		latest := s.latestReviewStatesForCommit(owner, repoName, id, sha)
		for reviewer, state := range latest {
			pr, ok := s.pullWithoutComments(owner, repoName, id)
			if ok && strings.EqualFold(reviewer, pr.Author) {
				continue
			}
			switch state {
			case "approved":
				check.Approvals++
			case "changes_requested":
				check.ChangeRequests++
			}
		}
		check.StaleReviews = s.staleReviewCount(owner, repoName, id, sha)
		check.Allowed = true
		check.Reasons = nil
		if check.Protection.RequiredApprovals > check.Approvals {
			check.Allowed = false
			check.Reasons = append(check.Reasons, fmt.Sprintf("%d current approval(s) required", check.Protection.RequiredApprovals))
		}
		if check.Protection.BlockOnChangeRequests && check.ChangeRequests > 0 {
			check.Allowed = false
			check.Reasons = append(check.Reasons, "changes requested")
		}
		if check.StaleReviews > 0 {
			check.Reasons = append(check.Reasons, fmt.Sprintf("%d stale review(s) dismissed", check.StaleReviews))
		}
	}
	if check.Protection == nil || len(check.Protection.RequiredStatusChecks) == 0 {
		return check
	}
	check.Statuses = s.CommitStatuses(owner, repoName, sha)
	latest := map[string]string{}
	for _, status := range check.Statuses {
		if _, exists := latest[status.Context]; !exists {
			latest[status.Context] = status.State
		}
	}
	for _, context := range check.Protection.RequiredStatusChecks {
		state, exists := latest[context]
		if !exists {
			check.MissingChecks = append(check.MissingChecks, context)
			continue
		}
		if state != "success" {
			check.FailingChecks = append(check.FailingChecks, context)
		}
	}
	if len(check.MissingChecks) > 0 {
		check.Allowed = false
		check.Reasons = append(check.Reasons, "required checks missing: "+strings.Join(check.MissingChecks, ", "))
	}
	if len(check.FailingChecks) > 0 {
		check.Allowed = false
		check.Reasons = append(check.Reasons, "required checks not successful: "+strings.Join(check.FailingChecks, ", "))
	}
	return check
}

func (s *Store) CreateCommitStatus(owner, repoName, sha, contextName, state, description, targetURL, creator string) (CommitStatus, error) {
	sha = strings.TrimSpace(sha)
	contextName = strings.TrimSpace(contextName)
	state = strings.TrimSpace(state)
	description = strings.TrimSpace(description)
	targetURL = strings.TrimSpace(targetURL)
	if sha == "" || contextName == "" {
		return CommitStatus{}, errors.New("sha and context are required")
	}
	if state != "pending" && state != "success" && state != "failure" && state != "error" {
		return CommitStatus{}, errors.New("status state must be pending, success, failure, or error")
	}
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return CommitStatus{}, err
	}
	user, ok := s.User(creator)
	if !ok {
		return CommitStatus{}, errors.New("creator user not found")
	}
	var status CommitStatus
	err = s.db.QueryRow(context.Background(), `
		INSERT INTO commit_statuses (repo_id, sha, context, state, description, target_url, creator_user_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, sha, context, state, description, target_url, created_at
	`, repo.ID, sha, contextName, state, description, targetURL, user.ID).Scan(
		&status.ID, &status.SHA, &status.Context, &status.State, &status.Description, &status.TargetURL, &status.CreatedAt,
	)
	status.Creator = user.Username
	return status, err
}

func (s *Store) CommitStatuses(owner, repoName, sha string) []CommitStatus {
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return nil
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT cs.id, cs.sha, cs.context, cs.state, cs.description, cs.target_url, u.username, cs.created_at
		FROM commit_statuses cs
		JOIN users u ON u.id = cs.creator_user_id
		WHERE cs.repo_id = $1 AND cs.sha = $2
		ORDER BY cs.context, cs.created_at DESC, cs.id DESC
	`, repo.ID, strings.TrimSpace(sha))
	if err != nil {
		return nil
	}
	defer rows.Close()
	var statuses []CommitStatus
	for rows.Next() {
		var status CommitStatus
		if rows.Scan(&status.ID, &status.SHA, &status.Context, &status.State, &status.Description, &status.TargetURL, &status.Creator, &status.CreatedAt) == nil {
			statuses = append(statuses, status)
		}
	}
	return statuses
}

func (s *Store) CreateWorkflowRun(owner, repoName, workflowName, workflowPath, trigger, ref, sha string) (WorkflowRun, error) {
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return WorkflowRun{}, err
	}
	workflowName = strings.TrimSpace(workflowName)
	if workflowName == "" {
		workflowName = workflowPath
	}
	var run WorkflowRun
	err = s.db.QueryRow(context.Background(), `
		WITH next_number AS (
			SELECT COALESCE(MAX(number), 0) + 1 AS n FROM workflow_runs WHERE repo_id = $1
		)
		INSERT INTO workflow_runs (repo_id, number, workflow_name, workflow_path, trigger, ref, sha, status)
		SELECT $1, n, $2, $3, $4, $5, $6, 'queued' FROM next_number
		RETURNING id, number, workflow_name, workflow_path, trigger, ref, sha, status, conclusion, created_at, started_at, completed_at
	`, repo.ID, workflowName, workflowPath, trigger, ref, sha).Scan(
		&run.ID, &run.Number, &run.WorkflowName, &run.WorkflowPath, &run.Trigger, &run.Ref, &run.SHA, &run.Status, &run.Conclusion, &run.CreatedAt, &run.StartedAt, &run.CompletedAt,
	)
	run.Owner, run.Repo = repo.Owner, repo.Name
	return run, err
}

func (s *Store) UpdateWorkflowRun(id int64, status, conclusion string) error {
	if status == "running" {
		_, err := s.db.Exec(context.Background(), `UPDATE workflow_runs SET status = $1, conclusion = $2, started_at = COALESCE(started_at, now()) WHERE id = $3`, status, conclusion, id)
		return err
	}
	if status == "completed" {
		_, err := s.db.Exec(context.Background(), `UPDATE workflow_runs SET status = $1, conclusion = $2, completed_at = COALESCE(completed_at, now()) WHERE id = $3`, status, conclusion, id)
		return err
	}
	_, err := s.db.Exec(context.Background(), `UPDATE workflow_runs SET status = $1, conclusion = $2 WHERE id = $3`, status, conclusion, id)
	return err
}

func (s *Store) CreateWorkflowJob(runID int64, name string) (WorkflowJob, error) {
	return s.CreateWorkflowJobWithSteps(runID, name, "[]")
}

func (s *Store) CreateWorkflowJobWithSteps(runID int64, name, stepsJSON string, requiredLabels ...[]string) (WorkflowJob, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "job"
	}
	if strings.TrimSpace(stepsJSON) == "" {
		stepsJSON = "[]"
	}
	labels := []string(nil)
	if len(requiredLabels) > 0 {
		labels = cleanList(requiredLabels[0])
	}
	var job WorkflowJob
	var labelCSV string
	err := s.db.QueryRow(context.Background(), `
		INSERT INTO workflow_jobs (run_id, name, status, steps_json, required_labels)
		VALUES ($1, $2, 'queued', $3::jsonb, string_to_array($4, ','))
		RETURNING id, run_id, name, status, conclusion, log, steps_json::text, array_to_string(required_labels, ','), created_at, started_at, completed_at
	`, runID, name, stepsJSON, strings.Join(labels, ",")).Scan(&job.ID, &job.RunID, &job.Name, &job.Status, &job.Conclusion, &job.Log, &job.StepsJSON, &labelCSV, &job.CreatedAt, &job.StartedAt, &job.CompletedAt)
	job.Labels = splitCSV(labelCSV)
	return job, err
}

func (s *Store) UpdateWorkflowJob(id int64, status, conclusion, log string) error {
	if status == "running" {
		_, err := s.db.Exec(context.Background(), `UPDATE workflow_jobs SET status = $1, conclusion = $2, log = $3, started_at = COALESCE(started_at, now()) WHERE id = $4`, status, conclusion, log, id)
		return err
	}
	if status == "completed" {
		_, err := s.db.Exec(context.Background(), `UPDATE workflow_jobs SET status = $1, conclusion = $2, log = $3, completed_at = COALESCE(completed_at, now()) WHERE id = $4`, status, conclusion, log, id)
		return err
	}
	_, err := s.db.Exec(context.Background(), `UPDATE workflow_jobs SET status = $1, conclusion = $2, log = $3 WHERE id = $4`, status, conclusion, log, id)
	return err
}

func (s *Store) AppendWorkflowJobLog(id int64, chunk string) error {
	if chunk == "" {
		return nil
	}
	_, err := s.db.Exec(context.Background(), `
		UPDATE workflow_jobs
		SET log = log || $1
		WHERE id = $2 AND status <> 'completed'
	`, chunk, id)
	return err
}

func (s *Store) WorkflowRuns(owner, repoName string) []WorkflowRun {
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return nil
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT wr.id, wr.number, r.owner_name, r.name, wr.workflow_name, wr.workflow_path, wr.trigger, wr.ref, wr.sha, wr.status, wr.conclusion, wr.created_at, wr.started_at, wr.completed_at
		FROM workflow_runs wr
		JOIN repositories r ON r.id = wr.repo_id
		WHERE wr.repo_id = $1
		ORDER BY wr.number DESC
		LIMIT 100
	`, repo.ID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var runs []WorkflowRun
	for rows.Next() {
		var run WorkflowRun
		if rows.Scan(&run.ID, &run.Number, &run.Owner, &run.Repo, &run.WorkflowName, &run.WorkflowPath, &run.Trigger, &run.Ref, &run.SHA, &run.Status, &run.Conclusion, &run.CreatedAt, &run.StartedAt, &run.CompletedAt) == nil {
			runs = append(runs, run)
		}
	}
	return runs
}

func (s *Store) WorkflowRun(owner, repoName string, number int) (WorkflowRun, bool) {
	var run WorkflowRun
	err := s.db.QueryRow(context.Background(), `
		SELECT wr.id, wr.number, r.owner_name, r.name, wr.workflow_name, wr.workflow_path, wr.trigger, wr.ref, wr.sha, wr.status, wr.conclusion, wr.created_at, wr.started_at, wr.completed_at
		FROM workflow_runs wr
		JOIN repositories r ON r.id = wr.repo_id
		WHERE lower(r.owner_name) = lower($1) AND lower(r.name) = lower($2) AND wr.number = $3
	`, owner, repoName, number).Scan(&run.ID, &run.Number, &run.Owner, &run.Repo, &run.WorkflowName, &run.WorkflowPath, &run.Trigger, &run.Ref, &run.SHA, &run.Status, &run.Conclusion, &run.CreatedAt, &run.StartedAt, &run.CompletedAt)
	if err != nil {
		return WorkflowRun{}, false
	}
	run.Jobs = s.WorkflowJobs(run.ID)
	return run, true
}

func (s *Store) WorkflowJobs(runID int64) []WorkflowJob {
	rows, err := s.db.Query(context.Background(), `
		SELECT id, run_id, name, status, conclusion, log, steps_json::text, array_to_string(required_labels, ','), created_at, started_at, completed_at
		FROM workflow_jobs
		WHERE run_id = $1
		ORDER BY id
	`, runID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var jobs []WorkflowJob
	for rows.Next() {
		var job WorkflowJob
		var labelCSV string
		if rows.Scan(&job.ID, &job.RunID, &job.Name, &job.Status, &job.Conclusion, &job.Log, &job.StepsJSON, &labelCSV, &job.CreatedAt, &job.StartedAt, &job.CompletedAt) == nil {
			job.Labels = splitCSV(labelCSV)
			jobs = append(jobs, job)
		}
	}
	return jobs
}

func (s *Store) CreateRunnerRegistrationToken(owner, repoName, name string, labels []string, ttl time.Duration) (RunnerRegistrationToken, string, error) {
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return RunnerRegistrationToken{}, "", err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "self-hosted"
	}
	rawSuffix, err := randomToken()
	if err != nil {
		return RunnerRegistrationToken{}, "", err
	}
	raw := "gtr_" + rawSuffix
	hash := hashToken(raw)
	var expiresAt *time.Time
	if ttl > 0 {
		value := time.Now().Add(ttl)
		expiresAt = &value
	}
	cleanLabels := cleanList(labels)
	var token RunnerRegistrationToken
	var labelCSV string
	err = s.db.QueryRow(context.Background(), `
		INSERT INTO runner_registration_tokens (repo_id, name, token_hash, token_prefix, labels, expires_at)
		VALUES ($1, $2, $3, $4, string_to_array($5, ','), $6)
		RETURNING id, name, token_prefix, array_to_string(labels, ','), expires_at, used_at, created_at
	`, repo.ID, name, hash, tokenPrefix(raw), strings.Join(cleanLabels, ","), expiresAt).Scan(
		&token.ID, &token.Name, &token.Prefix, &labelCSV, &token.ExpiresAt, &token.UsedAt, &token.CreatedAt,
	)
	token.Labels = splitCSV(labelCSV)
	return token, raw, err
}

func (s *Store) RunnerRegistrationTokens(owner, repoName string) []RunnerRegistrationToken {
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return nil
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT id, name, token_prefix, array_to_string(labels, ','), expires_at, used_at, created_at
		FROM runner_registration_tokens
		WHERE repo_id = $1
		ORDER BY created_at DESC
	`, repo.ID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var tokens []RunnerRegistrationToken
	for rows.Next() {
		var token RunnerRegistrationToken
		var labelCSV string
		if rows.Scan(&token.ID, &token.Name, &token.Prefix, &labelCSV, &token.ExpiresAt, &token.UsedAt, &token.CreatedAt) == nil {
			token.Labels = splitCSV(labelCSV)
			tokens = append(tokens, token)
		}
	}
	return tokens
}

func (s *Store) RegisterRunner(rawToken, name string, labels []string) (RunnerAgent, string, error) {
	rawToken = strings.TrimSpace(rawToken)
	name = strings.TrimSpace(name)
	if rawToken == "" || name == "" {
		return RunnerAgent{}, "", errors.New("runner token and name are required")
	}
	tokenHash := hashToken(rawToken)
	var repoID int64
	var labelCSV string
	err := s.db.QueryRow(context.Background(), `
		SELECT repo_id, array_to_string(labels, ',')
		FROM runner_registration_tokens
		WHERE token_hash = $1 AND used_at IS NULL AND (expires_at IS NULL OR expires_at > now())
	`, tokenHash).Scan(&repoID, &labelCSV)
	if err != nil {
		return RunnerAgent{}, "", errors.New("runner registration token is invalid or expired")
	}
	tokenLabels := splitCSV(labelCSV)
	if len(labels) == 0 {
		labels = tokenLabels
	}
	labels = cleanList(labels)
	if len(labels) == 0 {
		labels = []string{"self-hosted"}
	}
	agentSuffix, err := randomToken()
	if err != nil {
		return RunnerAgent{}, "", err
	}
	agentRaw := "gta_" + agentSuffix
	agentHash := hashToken(agentRaw)
	var agent RunnerAgent
	tx, err := s.db.Begin(context.Background())
	if err != nil {
		return RunnerAgent{}, "", err
	}
	defer tx.Rollback(context.Background())
	err = tx.QueryRow(context.Background(), `
		INSERT INTO runner_agents (repo_id, name, token_hash, token_prefix, labels, status)
		VALUES ($1, $2, $3, $4, string_to_array($5, ','), 'online')
		RETURNING id, repo_id, name, token_prefix, array_to_string(labels, ','), status, last_seen_at, created_at
	`, repoID, name, agentHash, tokenPrefix(agentRaw), strings.Join(labels, ",")).Scan(
		&agent.ID, &agent.RepoID, &agent.Name, &agent.Prefix, &labelCSV, &agent.Status, &agent.LastSeenAt, &agent.CreatedAt,
	)
	agent.Labels = splitCSV(labelCSV)
	if err != nil {
		return RunnerAgent{}, "", err
	}
	if _, err := tx.Exec(context.Background(), `UPDATE runner_registration_tokens SET used_at = now() WHERE token_hash = $1`, tokenHash); err != nil {
		return RunnerAgent{}, "", err
	}
	if err := tx.Commit(context.Background()); err != nil {
		return RunnerAgent{}, "", err
	}
	agent = s.attachRunnerRepo(agent)
	return agent, agentRaw, nil
}

func (s *Store) RunnerByToken(rawToken string) (RunnerAgent, bool) {
	var agent RunnerAgent
	var labelCSV string
	err := s.db.QueryRow(context.Background(), `
		UPDATE runner_agents
		SET status = 'online', last_seen_at = now()
		WHERE token_hash = $1
		RETURNING id, repo_id, name, token_prefix, array_to_string(labels, ','), status, last_seen_at, created_at
	`, hashToken(strings.TrimSpace(rawToken))).Scan(
		&agent.ID, &agent.RepoID, &agent.Name, &agent.Prefix, &labelCSV, &agent.Status, &agent.LastSeenAt, &agent.CreatedAt,
	)
	agent.Labels = splitCSV(labelCSV)
	if err != nil {
		return RunnerAgent{}, false
	}
	return s.attachRunnerRepo(agent), true
}

func (s *Store) RunnerAgents(owner, repoName string) []RunnerAgent {
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return nil
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT id, repo_id, name, token_prefix, array_to_string(labels, ','), status, last_seen_at, created_at
		FROM runner_agents
		WHERE repo_id = $1
		ORDER BY last_seen_at DESC
	`, repo.ID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var agents []RunnerAgent
	for rows.Next() {
		var agent RunnerAgent
		var labelCSV string
		if rows.Scan(&agent.ID, &agent.RepoID, &agent.Name, &agent.Prefix, &labelCSV, &agent.Status, &agent.LastSeenAt, &agent.CreatedAt) == nil {
			agent.Labels = splitCSV(labelCSV)
			agents = append(agents, s.attachRunnerRepo(agent))
		}
	}
	return agents
}

func (s *Store) HasRunnerAgents(owner, repoName string) bool {
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return false
	}
	var count int
	err = s.db.QueryRow(context.Background(), `SELECT count(*) FROM runner_agents WHERE repo_id = $1`, repo.ID).Scan(&count)
	return err == nil && count > 0
}

func (s *Store) ClaimRunnerJob(agent RunnerAgent, lease time.Duration) (WorkflowRun, WorkflowJob, Repository, bool) {
	if lease <= 0 {
		lease = 10 * time.Minute
	}
	var run WorkflowRun
	var job WorkflowJob
	var repo Repository
	var labelCSV string
	err := s.db.QueryRow(context.Background(), `
		WITH candidate AS (
			SELECT wj.id
			FROM workflow_jobs wj
			JOIN workflow_runs wr ON wr.id = wj.run_id
			WHERE wr.repo_id = $1
				AND (wj.status = 'queued' OR (wj.status = 'running' AND wj.lease_expires_at < now()))
				AND NOT EXISTS (
					SELECT 1 FROM unnest(wj.required_labels) required_label
					WHERE required_label <> '' AND NOT (required_label = ANY(string_to_array($4, ',')))
				)
			ORDER BY wj.created_at, wj.id
			FOR UPDATE SKIP LOCKED
			LIMIT 1
		), claimed AS (
			UPDATE workflow_jobs wj
			SET status = 'running', runner_agent_id = $2, lease_expires_at = now() + $3::interval, started_at = COALESCE(started_at, now())
			FROM candidate
			WHERE wj.id = candidate.id
			RETURNING wj.id, wj.run_id, wj.name, wj.status, wj.conclusion, wj.log, wj.steps_json::text, array_to_string(wj.required_labels, ',') AS required_labels, wj.created_at, wj.started_at, wj.completed_at
		)
		SELECT c.id, c.run_id, c.name, c.status, c.conclusion, c.log, c.steps_json, c.required_labels, c.created_at, c.started_at, c.completed_at,
			wr.id, wr.number, r.owner_name, r.name, wr.workflow_name, wr.workflow_path, wr.trigger, wr.ref, wr.sha, wr.status, wr.conclusion, wr.created_at, wr.started_at, wr.completed_at,
			r.id, r.owner_user_id, r.owner_org_id, r.owner_type, r.owner_name, r.name, r.description, r.disk_path, r.visibility, r.created_at
		FROM claimed c
		JOIN workflow_runs wr ON wr.id = c.run_id
		JOIN repositories r ON r.id = wr.repo_id
	`, agent.RepoID, agent.ID, fmt.Sprintf("%d seconds", int(lease.Seconds())), strings.Join(agent.Labels, ",")).Scan(
		&job.ID, &job.RunID, &job.Name, &job.Status, &job.Conclusion, &job.Log, &job.StepsJSON, &labelCSV, &job.CreatedAt, &job.StartedAt, &job.CompletedAt,
		&run.ID, &run.Number, &run.Owner, &run.Repo, &run.WorkflowName, &run.WorkflowPath, &run.Trigger, &run.Ref, &run.SHA, &run.Status, &run.Conclusion, &run.CreatedAt, &run.StartedAt, &run.CompletedAt,
		&repo.ID, &repo.OwnerID, &repo.OwnerOrgID, &repo.OwnerType, &repo.Owner, &repo.Name, &repo.Description, &repo.DiskPath, &repo.Visibility, &repo.CreatedAt,
	)
	if err != nil {
		return WorkflowRun{}, WorkflowJob{}, Repository{}, false
	}
	job.Labels = splitCSV(labelCSV)
	_, _ = s.db.Exec(context.Background(), `UPDATE workflow_runs SET status = 'running', started_at = COALESCE(started_at, now()) WHERE id = $1`, run.ID)
	return run, job, repo, true
}

func (s *Store) CompleteRunnerJob(agent RunnerAgent, jobID int64, conclusion, log string, artifacts []WorkflowArtifact) error {
	if conclusion != "success" && conclusion != "failure" && conclusion != "cancelled" && conclusion != "skipped" {
		return errors.New("invalid job conclusion")
	}
	tx, err := s.db.Begin(context.Background())
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	var runID int64
	err = tx.QueryRow(context.Background(), `
		UPDATE workflow_jobs
		SET status = 'completed', conclusion = $1, log = $2, completed_at = COALESCE(completed_at, now()), lease_expires_at = NULL
		WHERE id = $3 AND runner_agent_id = $4 AND status = 'running'
		RETURNING run_id
	`, conclusion, log, jobID, agent.ID).Scan(&runID)
	if err != nil {
		if conclusion == "cancelled" {
			tag, updateErr := tx.Exec(context.Background(), `
				UPDATE workflow_jobs
				SET log = $1
				WHERE id = $2 AND runner_agent_id = $3 AND status = 'completed' AND conclusion = 'cancelled'
			`, log, jobID, agent.ID)
			if updateErr == nil && tag.RowsAffected() > 0 {
				return tx.Commit(context.Background())
			}
		}
		return err
	}
	for _, artifact := range artifacts {
		if _, err := tx.Exec(context.Background(), `
			INSERT INTO workflow_artifacts (run_id, job_id, name, disk_path, size_bytes)
			VALUES ($1, $2, $3, $4, $5)
		`, runID, jobID, artifact.Name, artifact.DiskPath, artifact.SizeBytes); err != nil {
			return err
		}
	}
	var total, completed, failed int
	if err := tx.QueryRow(context.Background(), `
		SELECT count(*), count(*) FILTER (WHERE status = 'completed'), count(*) FILTER (WHERE conclusion IN ('failure', 'cancelled'))
		FROM workflow_jobs
		WHERE run_id = $1
	`, runID).Scan(&total, &completed, &failed); err != nil {
		return err
	}
	if total > 0 && total == completed {
		runConclusion := "success"
		if failed > 0 {
			runConclusion = "failure"
		}
		if _, err := tx.Exec(context.Background(), `UPDATE workflow_runs SET status = 'completed', conclusion = $1, completed_at = COALESCE(completed_at, now()) WHERE id = $2`, runConclusion, runID); err != nil {
			return err
		}
	}
	return tx.Commit(context.Background())
}

func (s *Store) TouchRunnerJob(agent RunnerAgent, jobID int64, lease time.Duration) error {
	if lease <= 0 {
		lease = 10 * time.Minute
	}
	command, err := s.db.Exec(context.Background(), `
		UPDATE workflow_jobs
		SET lease_expires_at = now() + $1::interval
		WHERE id = $2 AND runner_agent_id = $3 AND status = 'running'
	`, fmt.Sprintf("%d seconds", int(lease.Seconds())), jobID, agent.ID)
	if err != nil {
		return err
	}
	if command.RowsAffected() == 0 {
		return errors.New("job is no longer running")
	}
	return nil
}

func (s *Store) RunnerJobStatus(agent RunnerAgent, jobID int64) (WorkflowJob, bool) {
	var job WorkflowJob
	var labelCSV string
	err := s.db.QueryRow(context.Background(), `
		SELECT id, run_id, name, status, conclusion, log, steps_json::text, array_to_string(required_labels, ','), created_at, started_at, completed_at
		FROM workflow_jobs
		WHERE id = $1 AND runner_agent_id = $2
	`, jobID, agent.ID).Scan(&job.ID, &job.RunID, &job.Name, &job.Status, &job.Conclusion, &job.Log, &job.StepsJSON, &labelCSV, &job.CreatedAt, &job.StartedAt, &job.CompletedAt)
	if err != nil {
		return WorkflowJob{}, false
	}
	job.Labels = splitCSV(labelCSV)
	return job, true
}

func (s *Store) CancelWorkflowRun(owner, repoName string, number int) (WorkflowRun, error) {
	run, ok := s.WorkflowRun(owner, repoName, number)
	if !ok {
		return WorkflowRun{}, errors.New("workflow run not found")
	}
	tx, err := s.db.Begin(context.Background())
	if err != nil {
		return WorkflowRun{}, err
	}
	defer tx.Rollback(context.Background())
	if _, err := tx.Exec(context.Background(), `
		UPDATE workflow_jobs
		SET status = 'completed', conclusion = 'cancelled', completed_at = COALESCE(completed_at, now()), lease_expires_at = NULL
		WHERE run_id = $1 AND status <> 'completed'
	`, run.ID); err != nil {
		return WorkflowRun{}, err
	}
	if _, err := tx.Exec(context.Background(), `
		UPDATE workflow_runs
		SET status = 'completed', conclusion = 'cancelled', completed_at = COALESCE(completed_at, now())
		WHERE id = $1 AND status <> 'completed'
	`, run.ID); err != nil {
		return WorkflowRun{}, err
	}
	if err := tx.Commit(context.Background()); err != nil {
		return WorkflowRun{}, err
	}
	cancelled, _ := s.WorkflowRun(owner, repoName, number)
	return cancelled, nil
}

func (s *Store) WorkflowJobContext(jobID int64) (WorkflowRun, WorkflowJob, Repository, bool) {
	var run WorkflowRun
	var job WorkflowJob
	var repo Repository
	var labelCSV string
	err := s.db.QueryRow(context.Background(), `
		SELECT wj.id, wj.run_id, wj.name, wj.status, wj.conclusion, wj.log, wj.steps_json::text, array_to_string(wj.required_labels, ','), wj.created_at, wj.started_at, wj.completed_at,
			wr.id, wr.number, r.owner_name, r.name, wr.workflow_name, wr.workflow_path, wr.trigger, wr.ref, wr.sha, wr.status, wr.conclusion, wr.created_at, wr.started_at, wr.completed_at,
			r.id, r.owner_user_id, r.owner_org_id, r.owner_type, r.owner_name, r.name, r.description, r.disk_path, r.visibility, r.created_at
		FROM workflow_jobs wj
		JOIN workflow_runs wr ON wr.id = wj.run_id
		JOIN repositories r ON r.id = wr.repo_id
		WHERE wj.id = $1
	`, jobID).Scan(
		&job.ID, &job.RunID, &job.Name, &job.Status, &job.Conclusion, &job.Log, &job.StepsJSON, &labelCSV, &job.CreatedAt, &job.StartedAt, &job.CompletedAt,
		&run.ID, &run.Number, &run.Owner, &run.Repo, &run.WorkflowName, &run.WorkflowPath, &run.Trigger, &run.Ref, &run.SHA, &run.Status, &run.Conclusion, &run.CreatedAt, &run.StartedAt, &run.CompletedAt,
		&repo.ID, &repo.OwnerID, &repo.OwnerOrgID, &repo.OwnerType, &repo.Owner, &repo.Name, &repo.Description, &repo.DiskPath, &repo.Visibility, &repo.CreatedAt,
	)
	if err != nil {
		return WorkflowRun{}, WorkflowJob{}, Repository{}, false
	}
	job.Labels = splitCSV(labelCSV)
	return run, job, repo, true
}

func (s *Store) SaveWorkflowSecret(owner, repoName, name, value string) (WorkflowSecret, error) {
	name = strings.TrimSpace(name)
	value = strings.TrimSpace(value)
	if name == "" || value == "" {
		return WorkflowSecret{}, errors.New("secret name and value are required")
	}
	if !regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`).MatchString(name) {
		return WorkflowSecret{}, errors.New("secret name must be a valid environment variable name")
	}
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return WorkflowSecret{}, err
	}
	var secret WorkflowSecret
	err = s.db.QueryRow(context.Background(), `
		INSERT INTO workflow_secrets (repo_id, name, secret_value)
		VALUES ($1, $2, $3)
		ON CONFLICT (repo_id, name) DO UPDATE
		SET secret_value = excluded.secret_value, updated_at = now()
		RETURNING id, name, created_at, updated_at
	`, repo.ID, name, value).Scan(&secret.ID, &secret.Name, &secret.CreatedAt, &secret.UpdatedAt)
	return secret, err
}

func (s *Store) WorkflowSecrets(owner, repoName string) []WorkflowSecret {
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return nil
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT id, name, created_at, updated_at
		FROM workflow_secrets
		WHERE repo_id = $1
		ORDER BY name
	`, repo.ID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var secrets []WorkflowSecret
	for rows.Next() {
		var secret WorkflowSecret
		if rows.Scan(&secret.ID, &secret.Name, &secret.CreatedAt, &secret.UpdatedAt) == nil {
			secrets = append(secrets, secret)
		}
	}
	return secrets
}

func (s *Store) WorkflowSecretValues(owner, repoName string) map[string]string {
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return nil
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT name, secret_value
		FROM workflow_secrets
		WHERE repo_id = $1
	`, repo.ID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	values := make(map[string]string)
	for rows.Next() {
		var name, value string
		if rows.Scan(&name, &value) == nil {
			values[name] = value
		}
	}
	return values
}

func (s *Store) CreateWorkflowArtifact(runID, jobID int64, name, diskPath string, sizeBytes int64) (WorkflowArtifact, error) {
	name = strings.TrimSpace(name)
	diskPath = strings.TrimSpace(diskPath)
	if name == "" || diskPath == "" {
		return WorkflowArtifact{}, errors.New("artifact name and path are required")
	}
	var artifact WorkflowArtifact
	err := s.db.QueryRow(context.Background(), `
		INSERT INTO workflow_artifacts (run_id, job_id, name, disk_path, size_bytes)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, run_id, job_id, name, disk_path, size_bytes, created_at
	`, runID, jobID, name, diskPath, sizeBytes).Scan(
		&artifact.ID, &artifact.RunID, &artifact.JobID, &artifact.Name, &artifact.DiskPath, &artifact.SizeBytes, &artifact.CreatedAt,
	)
	return artifact, err
}

func (s *Store) WorkflowArtifacts(runID int64) []WorkflowArtifact {
	rows, err := s.db.Query(context.Background(), `
		SELECT id, run_id, job_id, name, disk_path, size_bytes, created_at
		FROM workflow_artifacts
		WHERE run_id = $1
		ORDER BY id
	`, runID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var artifacts []WorkflowArtifact
	for rows.Next() {
		var artifact WorkflowArtifact
		if rows.Scan(&artifact.ID, &artifact.RunID, &artifact.JobID, &artifact.Name, &artifact.DiskPath, &artifact.SizeBytes, &artifact.CreatedAt) == nil {
			artifacts = append(artifacts, artifact)
		}
	}
	return artifacts
}

func (s *Store) WorkflowArtifact(runID int64, artifactID int64) (WorkflowArtifact, bool) {
	var artifact WorkflowArtifact
	err := s.db.QueryRow(context.Background(), `
		SELECT id, run_id, job_id, name, disk_path, size_bytes, created_at
		FROM workflow_artifacts
		WHERE run_id = $1 AND id = $2
	`, runID, artifactID).Scan(
		&artifact.ID, &artifact.RunID, &artifact.JobID, &artifact.Name, &artifact.DiskPath, &artifact.SizeBytes, &artifact.CreatedAt,
	)
	if err != nil {
		return WorkflowArtifact{}, false
	}
	return artifact, true
}

func (s *Store) CreateRelease(owner, repoName, author, tagName, title, notes string, draft, prerelease bool) (Release, error) {
	tagName = strings.TrimSpace(tagName)
	title = strings.TrimSpace(title)
	notes = strings.TrimSpace(notes)
	if tagName == "" || title == "" {
		return Release{}, errors.New("tag and title are required")
	}
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return Release{}, err
	}
	user, ok := s.User(author)
	if !ok {
		return Release{}, errors.New("author user not found")
	}
	var publishedAt any
	if !draft {
		publishedAt = time.Now().UTC()
	}
	var release Release
	err = s.db.QueryRow(context.Background(), `
		INSERT INTO releases (repo_id, tag_name, title, notes, is_draft, is_prerelease, author_user_id, published_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, tag_name, title, notes, is_draft, is_prerelease, created_at, published_at
	`, repo.ID, tagName, title, notes, draft, prerelease, user.ID, publishedAt).Scan(
		&release.ID, &release.TagName, &release.Title, &release.Notes, &release.Draft, &release.Prerelease, &release.CreatedAt, &release.PublishedAt,
	)
	if err != nil {
		return Release{}, mapConstraintError(err, "release tag already exists")
	}
	release.Owner, release.Repo, release.Author = repo.Owner, repo.Name, user.Username
	return release, nil
}

func (s *Store) Releases(owner, repoName string) []Release {
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return nil
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT rel.id, r.owner_name, r.name, rel.tag_name, rel.title, rel.notes, rel.is_draft, rel.is_prerelease, u.username, rel.created_at, rel.published_at
		FROM releases rel
		JOIN repositories r ON r.id = rel.repo_id
		JOIN users u ON u.id = rel.author_user_id
		WHERE rel.repo_id = $1
		ORDER BY rel.created_at DESC, rel.id DESC
	`, repo.ID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var releases []Release
	for rows.Next() {
		var release Release
		if rows.Scan(&release.ID, &release.Owner, &release.Repo, &release.TagName, &release.Title, &release.Notes, &release.Draft, &release.Prerelease, &release.Author, &release.CreatedAt, &release.PublishedAt) == nil {
			releases = append(releases, release)
		}
	}
	return releases
}

func (s *Store) MarkPullMerged(owner, repoName string, id int, mergeDetails ...string) (PullRequest, error) {
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return PullRequest{}, err
	}
	method := "fast_forward"
	mergedBy := ""
	if len(mergeDetails) > 0 && strings.TrimSpace(mergeDetails[0]) != "" {
		method = strings.TrimSpace(mergeDetails[0])
	}
	if len(mergeDetails) > 1 {
		mergedBy = strings.TrimSpace(mergeDetails[1])
	}
	var mergedByID any
	if mergedBy != "" {
		user, ok := s.User(mergedBy)
		if !ok {
			return PullRequest{}, errors.New("merging user not found")
		}
		mergedByID = user.ID
	}
	tag, err := s.db.Exec(context.Background(), `
		UPDATE pull_requests
		SET status = $1, merged_at = now(), updated_at = now(), merge_method = $2, merged_by_user_id = $3
		WHERE repo_id = $4 AND number = $5 AND status = $6
	`, StatusMerged, method, mergedByID, repo.ID, id, StatusOpen)
	if err != nil {
		return PullRequest{}, err
	}
	if tag.RowsAffected() == 0 {
		return PullRequest{}, errors.New("pull request is not open")
	}
	pr, _ := s.Pull(owner, repoName, id)
	return pr, nil
}

func (s *Store) CreateWebhook(owner, repoName, rawURL, secret, events string) (Webhook, error) {
	rawURL = strings.TrimSpace(rawURL)
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return Webhook{}, errors.New("webhook URL must be absolute")
	}
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return Webhook{}, err
	}
	eventList := splitCSV(events)
	if len(eventList) == 0 {
		eventList = []string{"repo.pushed", "issue.opened", "pull_request.opened", "pull_request.merged"}
	}
	var hook Webhook
	err = s.db.QueryRow(context.Background(), `
		INSERT INTO webhooks (repo_id, url, secret, events)
		VALUES ($1, $2, $3, string_to_array($4, ','))
		RETURNING id, url, secret, array_to_string(events, ','), created_at
	`, repo.ID, rawURL, strings.TrimSpace(secret), strings.Join(eventList, ",")).Scan(&hook.ID, &hook.URL, &hook.Secret, &events, &hook.CreatedAt)
	if err != nil {
		return Webhook{}, err
	}
	hook.Owner, hook.Repo, hook.Events = repo.Owner, repo.Name, splitCSV(events)
	return hook, nil
}

func (s *Store) Webhooks(owner, repoName string) []Webhook {
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return nil
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT w.id, r.owner_name, r.name, w.url, w.secret, array_to_string(w.events, ','), w.created_at
		FROM webhooks w
		JOIN repositories r ON r.id = w.repo_id
		WHERE w.repo_id = $1
		ORDER BY w.id
	`, repo.ID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var hooks []Webhook
	for rows.Next() {
		var hook Webhook
		var events string
		if rows.Scan(&hook.ID, &hook.Owner, &hook.Repo, &hook.URL, &hook.Secret, &events, &hook.CreatedAt) == nil {
			hook.Events = splitCSV(events)
			hooks = append(hooks, hook)
		}
	}
	return hooks
}

func (s *Store) RecordWebhookDelivery(hookID int, eventType string, statusCode int, success bool, errorMessage string, requestBody []byte, responseBody string) error {
	if len(requestBody) == 0 {
		requestBody = []byte("{}")
	}
	if len(responseBody) > 8192 {
		responseBody = responseBody[:8192]
	}
	if len(errorMessage) > 2048 {
		errorMessage = errorMessage[:2048]
	}
	_, err := s.db.Exec(context.Background(), `
		INSERT INTO webhook_deliveries (webhook_id, event_type, status_code, success, error, request_body, response_body)
		VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7)
	`, hookID, eventType, statusCode, success, errorMessage, string(requestBody), responseBody)
	return err
}

func (s *Store) RecordEmail(to, subject, text string) (EmailOutboxEntry, error) {
	var entry EmailOutboxEntry
	err := s.db.QueryRow(context.Background(), `
		INSERT INTO email_outbox (to_email, subject, text_body, provider, status)
		VALUES ($1, $2, $3, 'local', 'queued')
		RETURNING id, to_email, subject, text_body, provider, status, error_text, created_at
	`, strings.TrimSpace(to), strings.TrimSpace(subject), text).Scan(&entry.ID, &entry.To, &entry.Subject, &entry.Text, &entry.Provider, &entry.Status, &entry.Error, &entry.CreatedAt)
	return entry, err
}

func (s *Store) RecordEmailProviderResult(to, subject, text, provider, providerMessageID, status, errorText string) error {
	if len(errorText) > 2048 {
		errorText = errorText[:2048]
	}
	_, err := s.db.Exec(context.Background(), `
		INSERT INTO email_outbox (to_email, subject, text_body, provider, provider_message_id, status, error_text, sent_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, CASE WHEN $6 = 'sent' THEN now() ELSE NULL END)
	`, strings.TrimSpace(to), strings.TrimSpace(subject), text, provider, providerMessageID, status, errorText)
	return err
}

func (s *Store) Outbox() []EmailOutboxEntry {
	rows, err := s.db.Query(context.Background(), `
		SELECT id, to_email, subject, text_body, provider, status, error_text, created_at
		FROM email_outbox
		ORDER BY id DESC
		LIMIT 100
	`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var outbox []EmailOutboxEntry
	for rows.Next() {
		var entry EmailOutboxEntry
		if rows.Scan(&entry.ID, &entry.To, &entry.Subject, &entry.Text, &entry.Provider, &entry.Status, &entry.Error, &entry.CreatedAt) == nil {
			outbox = append(outbox, entry)
		}
	}
	return outbox
}

func (s *Store) RepoOwnerEmail(owner string) string {
	user, ok := s.User(owner)
	if !ok {
		return ""
	}
	return user.Email
}

func (s *Store) CreateOrganization(actor, name, displayName string) (Organization, error) {
	actorUser, ok := s.User(actor)
	if !ok {
		return Organization{}, errors.New("actor user not found")
	}
	name = strings.TrimSpace(name)
	displayName = strings.TrimSpace(displayName)
	if err := validateSlug("organization", name); err != nil {
		return Organization{}, err
	}
	if displayName == "" {
		displayName = name
	}

	tx, err := s.db.Begin(context.Background())
	if err != nil {
		return Organization{}, err
	}
	defer tx.Rollback(context.Background())

	var org Organization
	err = tx.QueryRow(context.Background(), `
		INSERT INTO organizations (name, display_name, created_by_user_id)
		VALUES ($1, $2, $3)
		RETURNING id, name, display_name, created_at
	`, name, displayName, actorUser.ID).Scan(&org.ID, &org.Name, &org.DisplayName, &org.CreatedAt)
	if err != nil {
		return Organization{}, mapConstraintError(err, "organization already exists")
	}
	if _, err := tx.Exec(context.Background(), `
		INSERT INTO organization_members (org_id, user_id, role)
		VALUES ($1, $2, 'owner')
	`, org.ID, actorUser.ID); err != nil {
		return Organization{}, err
	}
	if err := tx.Commit(context.Background()); err != nil {
		return Organization{}, err
	}
	s.RecordOrgAudit(org.Name, actorUser.Username, "org.created", org.Name, map[string]string{"display_name": org.DisplayName})
	org.Role = "owner"
	return org, nil
}

func (s *Store) Organization(name string) (Organization, bool) {
	var org Organization
	err := s.db.QueryRow(context.Background(), `
		SELECT id, name, display_name, created_at
		FROM organizations
		WHERE lower(name) = lower($1)
	`, strings.TrimSpace(name)).Scan(&org.ID, &org.Name, &org.DisplayName, &org.CreatedAt)
	return org, err == nil
}

func (s *Store) OrganizationsForUser(username string) []Organization {
	user, ok := s.User(username)
	if !ok {
		return nil
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT o.id, o.name, o.display_name, m.role, o.created_at, m.created_at
		FROM organizations o
		JOIN organization_members m ON m.org_id = o.id
		WHERE m.user_id = $1
		ORDER BY lower(o.name)
	`, user.ID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var orgs []Organization
	for rows.Next() {
		var org Organization
		if rows.Scan(&org.ID, &org.Name, &org.DisplayName, &org.Role, &org.CreatedAt, &org.JoinedAt) == nil {
			orgs = append(orgs, org)
		}
	}
	return orgs
}

func (s *Store) AddOrgMember(actor, orgName, username, role string) error {
	role = strings.TrimSpace(role)
	if role != "member" && role != "admin" && role != "owner" {
		return errors.New("organization role must be member, admin, or owner")
	}
	if !s.HasOrgRole(actor, orgName, "admin") {
		return errors.New("organization admin access required")
	}
	org, ok := s.Organization(orgName)
	if !ok {
		return errors.New("organization not found")
	}
	user, ok := s.User(username)
	if !ok {
		return errors.New("user not found")
	}
	_, err := s.db.Exec(context.Background(), `
		INSERT INTO organization_members (org_id, user_id, role)
		VALUES ($1, $2, $3)
		ON CONFLICT (org_id, user_id) DO UPDATE SET role = EXCLUDED.role
	`, org.ID, user.ID, role)
	if err == nil {
		s.RecordOrgAudit(org.Name, actor, "member.upserted", user.Username, map[string]string{"role": role})
	}
	return err
}

func (s *Store) CreateOrgInvitation(actor, orgName, email, role string, ttl time.Duration) (OrganizationInvitation, string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	role = strings.TrimSpace(role)
	if role != "member" && role != "admin" && role != "owner" {
		return OrganizationInvitation{}, "", errors.New("organization role must be member, admin, or owner")
	}
	if email == "" || !strings.Contains(email, "@") {
		return OrganizationInvitation{}, "", errors.New("valid email is required")
	}
	if ttl <= 0 {
		ttl = 7 * 24 * time.Hour
	}
	if !s.HasOrgRole(actor, orgName, "admin") {
		return OrganizationInvitation{}, "", errors.New("organization admin access required")
	}
	org, ok := s.Organization(orgName)
	if !ok {
		return OrganizationInvitation{}, "", errors.New("organization not found")
	}
	actorUser, ok := s.User(actor)
	if !ok {
		return OrganizationInvitation{}, "", errors.New("actor user not found")
	}
	suffix, err := randomToken()
	if err != nil {
		return OrganizationInvitation{}, "", err
	}
	raw := "gti_" + suffix
	inv := OrganizationInvitation{}
	err = s.db.QueryRow(context.Background(), `
		INSERT INTO organization_invitations (org_id, email, role, token_hash, token_prefix, invited_by_user_id, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, now() + $7::interval)
		RETURNING id, email, role, token_prefix, expires_at, created_at
	`, org.ID, email, role, hashToken(raw), tokenPrefix(raw), actorUser.ID, fmt.Sprintf("%d seconds", int(ttl.Seconds()))).Scan(
		&inv.ID, &inv.Email, &inv.Role, &inv.Prefix, &inv.ExpiresAt, &inv.CreatedAt,
	)
	if err != nil {
		return OrganizationInvitation{}, "", err
	}
	inv.Org, inv.InvitedBy = org.Name, actorUser.Username
	s.RecordOrgAudit(org.Name, actor, "invitation.created", email, map[string]string{"role": role})
	return inv, raw, nil
}

func (s *Store) OrgInvitations(orgName string) []OrganizationInvitation {
	org, ok := s.Organization(orgName)
	if !ok {
		return nil
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT i.id, o.name, i.email, i.role, i.token_prefix, inviter.username, COALESCE(accepted.username, ''), i.expires_at, i.accepted_at, i.created_at
		FROM organization_invitations i
		JOIN organizations o ON o.id = i.org_id
		JOIN users inviter ON inviter.id = i.invited_by_user_id
		LEFT JOIN users accepted ON accepted.id = i.accepted_by_user_id
		WHERE i.org_id = $1
		ORDER BY i.created_at DESC
	`, org.ID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var invitations []OrganizationInvitation
	for rows.Next() {
		var inv OrganizationInvitation
		if rows.Scan(&inv.ID, &inv.Org, &inv.Email, &inv.Role, &inv.Prefix, &inv.InvitedBy, &inv.AcceptedBy, &inv.ExpiresAt, &inv.AcceptedAt, &inv.CreatedAt) == nil {
			invitations = append(invitations, inv)
		}
	}
	return invitations
}

func (s *Store) AcceptOrgInvitation(username, rawToken string) error {
	user, ok := s.User(username)
	if !ok {
		return errors.New("user not found")
	}
	tx, err := s.db.Begin(context.Background())
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	var orgID int64
	var orgName, role, email string
	err = tx.QueryRow(context.Background(), `
		SELECT o.id, o.name, i.role, i.email
		FROM organization_invitations i
		JOIN organizations o ON o.id = i.org_id
		WHERE i.token_hash = $1 AND i.accepted_at IS NULL AND i.expires_at > now()
	`, hashToken(strings.TrimSpace(rawToken))).Scan(&orgID, &orgName, &role, &email)
	if err != nil {
		return errors.New("invitation is invalid or expired")
	}
	if !strings.EqualFold(email, user.Email) {
		return errors.New("invitation email does not match your account")
	}
	if _, err := tx.Exec(context.Background(), `
		INSERT INTO organization_members (org_id, user_id, role)
		VALUES ($1, $2, $3)
		ON CONFLICT (org_id, user_id) DO UPDATE SET role = EXCLUDED.role
	`, orgID, user.ID, role); err != nil {
		return err
	}
	if _, err := tx.Exec(context.Background(), `
		UPDATE organization_invitations SET accepted_by_user_id = $1, accepted_at = now()
		WHERE token_hash = $2
	`, user.ID, hashToken(strings.TrimSpace(rawToken))); err != nil {
		return err
	}
	if err := tx.Commit(context.Background()); err != nil {
		return err
	}
	s.RecordOrgAudit(orgName, username, "invitation.accepted", email, map[string]string{"role": role})
	return nil
}

func (s *Store) CreateOrgTeam(actor, orgName, name, description string) (OrganizationTeam, error) {
	name = strings.TrimSpace(name)
	description = strings.TrimSpace(description)
	if name == "" {
		return OrganizationTeam{}, errors.New("team name is required")
	}
	if !s.HasOrgRole(actor, orgName, "admin") {
		return OrganizationTeam{}, errors.New("organization admin access required")
	}
	org, ok := s.Organization(orgName)
	if !ok {
		return OrganizationTeam{}, errors.New("organization not found")
	}
	var team OrganizationTeam
	err := s.db.QueryRow(context.Background(), `
		INSERT INTO organization_teams (org_id, name, description)
		VALUES ($1, $2, $3)
		RETURNING id, name, description, created_at
	`, org.ID, name, description).Scan(&team.ID, &team.Name, &team.Description, &team.CreatedAt)
	if err != nil {
		return OrganizationTeam{}, mapConstraintError(err, "team already exists")
	}
	team.Org = org.Name
	s.RecordOrgAudit(org.Name, actor, "team.created", team.Name, nil)
	return team, nil
}

func (s *Store) AddOrgTeamMember(actor, orgName, teamName, username string) error {
	if !s.HasOrgRole(actor, orgName, "admin") {
		return errors.New("organization admin access required")
	}
	team, ok := s.orgTeam(orgName, teamName)
	if !ok {
		return errors.New("team not found")
	}
	user, ok := s.User(username)
	if !ok {
		return errors.New("user not found")
	}
	if !s.HasOrgRole(user.Username, orgName, "member") {
		return errors.New("user must be an organization member first")
	}
	_, err := s.db.Exec(context.Background(), `
		INSERT INTO organization_team_members (team_id, user_id)
		VALUES ($1, $2)
		ON CONFLICT DO NOTHING
	`, team.ID, user.ID)
	if err == nil {
		s.RecordOrgAudit(orgName, actor, "team.member_added", team.Name+":"+user.Username, nil)
	}
	return err
}

func (s *Store) GrantTeamRepoRole(actor, orgName, teamName, repoName, role string) error {
	role = strings.TrimSpace(role)
	if role != "read" && role != "write" && role != "admin" {
		return errors.New("repository role must be read, write, or admin")
	}
	if !s.HasOrgRole(actor, orgName, "admin") {
		return errors.New("organization admin access required")
	}
	team, ok := s.orgTeam(orgName, teamName)
	if !ok {
		return errors.New("team not found")
	}
	repo, err := s.requireRepo(orgName, repoName)
	if err != nil {
		return err
	}
	if repo.OwnerOrgID == nil || !strings.EqualFold(repo.Owner, orgName) {
		return errors.New("repository is not owned by this organization")
	}
	_, err = s.db.Exec(context.Background(), `
		INSERT INTO repo_team_permissions (repo_id, team_id, role)
		VALUES ($1, $2, $3)
		ON CONFLICT (repo_id, team_id) DO UPDATE SET role = EXCLUDED.role
	`, repo.ID, team.ID, role)
	if err == nil {
		s.RecordOrgAudit(orgName, actor, "team.repo_role_granted", team.Name+":"+repo.Name, map[string]string{"role": role})
	}
	return err
}

func (s *Store) OrgTeams(orgName string) []OrganizationTeam {
	org, ok := s.Organization(orgName)
	if !ok {
		return nil
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT id, name, description, created_at
		FROM organization_teams
		WHERE org_id = $1
		ORDER BY lower(name)
	`, org.ID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var teams []OrganizationTeam
	for rows.Next() {
		var team OrganizationTeam
		if rows.Scan(&team.ID, &team.Name, &team.Description, &team.CreatedAt) == nil {
			team.Org = org.Name
			team.Members = s.TeamMembers(org.Name, team.Name)
			team.Repos = s.TeamRepoPermissions(org.Name, team.Name)
			teams = append(teams, team)
		}
	}
	return teams
}

func (s *Store) TeamMembers(orgName, teamName string) []Collaborator {
	team, ok := s.orgTeam(orgName, teamName)
	if !ok {
		return nil
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT u.username, u.email, 'member', tm.created_at
		FROM organization_team_members tm
		JOIN users u ON u.id = tm.user_id
		WHERE tm.team_id = $1
		ORDER BY lower(u.username)
	`, team.ID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var members []Collaborator
	for rows.Next() {
		var member Collaborator
		if rows.Scan(&member.Username, &member.Email, &member.Role, &member.CreatedAt) == nil {
			members = append(members, member)
		}
	}
	return members
}

func (s *Store) TeamRepoPermissions(orgName, teamName string) []TeamRepoPermission {
	team, ok := s.orgTeam(orgName, teamName)
	if !ok {
		return nil
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT r.owner_name, r.name, p.role
		FROM repo_team_permissions p
		JOIN repositories r ON r.id = p.repo_id
		WHERE p.team_id = $1
		ORDER BY lower(r.name)
	`, team.ID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var repos []TeamRepoPermission
	for rows.Next() {
		var repo TeamRepoPermission
		if rows.Scan(&repo.Owner, &repo.Repo, &repo.Role) == nil {
			repos = append(repos, repo)
		}
	}
	return repos
}

func (s *Store) OrgAuditLog(orgName string) []AuditLogEntry {
	org, ok := s.Organization(orgName)
	if !ok {
		return nil
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT a.id, COALESCE(u.username, ''), a.action, a.subject, a.created_at
		FROM organization_audit_log a
		LEFT JOIN users u ON u.id = a.actor_user_id
		WHERE a.org_id = $1
		ORDER BY a.created_at DESC, a.id DESC
		LIMIT 100
	`, org.ID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var entries []AuditLogEntry
	for rows.Next() {
		var entry AuditLogEntry
		if rows.Scan(&entry.ID, &entry.Actor, &entry.Action, &entry.Subject, &entry.CreatedAt) == nil {
			entries = append(entries, entry)
		}
	}
	return entries
}

func (s *Store) RecordOrgAudit(orgName, actor, action, subject string, payload any) {
	org, ok := s.Organization(orgName)
	if !ok {
		return
	}
	var actorID *int64
	if actor != "" {
		if user, ok := s.User(actor); ok {
			actorID = &user.ID
		}
	}
	data, _ := json.Marshal(payload)
	if len(data) == 0 || string(data) == "null" {
		data = []byte("{}")
	}
	_, _ = s.db.Exec(context.Background(), `
		INSERT INTO organization_audit_log (org_id, actor_user_id, action, subject, payload)
		VALUES ($1, $2, $3, $4, $5)
	`, org.ID, actorID, strings.TrimSpace(action), strings.TrimSpace(subject), data)
}

func (s *Store) orgTeam(orgName, teamName string) (OrganizationTeam, bool) {
	var team OrganizationTeam
	err := s.db.QueryRow(context.Background(), `
		SELECT t.id, o.name, t.name, t.description, t.created_at
		FROM organization_teams t
		JOIN organizations o ON o.id = t.org_id
		WHERE lower(o.name) = lower($1) AND lower(t.name) = lower($2)
	`, orgName, strings.TrimSpace(teamName)).Scan(&team.ID, &team.Org, &team.Name, &team.Description, &team.CreatedAt)
	return team, err == nil
}

func (s *Store) OrgMembers(orgName string) []Collaborator {
	org, ok := s.Organization(orgName)
	if !ok {
		return nil
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT u.username, u.email, m.role, m.created_at
		FROM organization_members m
		JOIN users u ON u.id = m.user_id
		WHERE m.org_id = $1
		ORDER BY lower(u.username)
	`, org.ID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var members []Collaborator
	for rows.Next() {
		var member Collaborator
		if rows.Scan(&member.Username, &member.Email, &member.Role, &member.CreatedAt) == nil {
			members = append(members, member)
		}
	}
	return members
}

func (s *Store) HasOrgRole(username, orgName, required string) bool {
	var role string
	err := s.db.QueryRow(context.Background(), `
		SELECT m.role
		FROM organization_members m
		JOIN organizations o ON o.id = m.org_id
		JOIN users u ON u.id = m.user_id
		WHERE lower(o.name) = lower($1) AND lower(u.username) = lower($2)
	`, orgName, username).Scan(&role)
	return err == nil && orgRoleRank(role) >= orgRoleRank(required)
}

func (s *Store) CanCreateRepo(username, owner string) bool {
	if strings.EqualFold(username, owner) {
		return true
	}
	return s.HasOrgRole(username, owner, "admin")
}

func (s *Store) AddRepoCollaborator(actor, owner, repoName, username, role string) error {
	role = strings.TrimSpace(role)
	if role != "read" && role != "write" && role != "admin" {
		return errors.New("repository role must be read, write, or admin")
	}
	if !s.HasRepoRole(actor, owner, repoName, "admin") {
		return errors.New("repository admin access required")
	}
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return err
	}
	user, ok := s.User(username)
	if !ok {
		return errors.New("user not found")
	}
	_, err = s.db.Exec(context.Background(), `
		INSERT INTO repo_collaborators (repo_id, user_id, role)
		VALUES ($1, $2, $3)
		ON CONFLICT (repo_id, user_id) DO UPDATE SET role = EXCLUDED.role
	`, repo.ID, user.ID, role)
	return err
}

func (s *Store) RepoCollaborators(owner, repoName string) []Collaborator {
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return nil
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT u.username, u.email, c.role, c.created_at
		FROM repo_collaborators c
		JOIN users u ON u.id = c.user_id
		WHERE c.repo_id = $1
		ORDER BY lower(u.username)
	`, repo.ID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var collaborators []Collaborator
	for rows.Next() {
		var collaborator Collaborator
		if rows.Scan(&collaborator.Username, &collaborator.Email, &collaborator.Role, &collaborator.CreatedAt) == nil {
			collaborators = append(collaborators, collaborator)
		}
	}
	return collaborators
}

func (s *Store) HasRepoRole(username, owner, repoName, required string) bool {
	role := s.RepoRole(username, owner, repoName)
	return repoRoleRank(role) >= repoRoleRank(required)
}

func (s *Store) RepoRole(username, owner, repoName string) string {
	repo, ok := s.Get(owner, repoName)
	if !ok {
		return ""
	}
	best := ""
	if repo.Visibility == "public" {
		best = "read"
	}
	if repo.OwnerType == "" || repo.OwnerType == "user" {
		if strings.EqualFold(repo.Owner, username) {
			best = "admin"
		}
	} else if repo.OwnerType == "org" {
		if repo.OwnerOrgID == nil {
			return best
		}
		var orgRole string
		err := s.db.QueryRow(context.Background(), `
			SELECT m.role
			FROM organization_members m
			JOIN organizations o ON o.id = m.org_id
			JOIN users u ON u.id = m.user_id
			WHERE o.id = $1 AND lower(u.username) = lower($2)
		`, *repo.OwnerOrgID, username).Scan(&orgRole)
		if err == nil {
			switch orgRole {
			case "owner", "admin":
				best = maxRepoRole(best, "admin")
			case "member":
				best = maxRepoRole(best, "write")
			}
		}
	}
	var collaboratorRole string
	err := s.db.QueryRow(context.Background(), `
		SELECT c.role
		FROM repo_collaborators c
		JOIN users u ON u.id = c.user_id
		WHERE c.repo_id = $1 AND lower(u.username) = lower($2)
	`, repo.ID, username).Scan(&collaboratorRole)
	if err == nil {
		best = maxRepoRole(best, collaboratorRole)
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT p.role
		FROM repo_team_permissions p
		JOIN organization_team_members tm ON tm.team_id = p.team_id
		JOIN users u ON u.id = tm.user_id
		WHERE p.repo_id = $1 AND lower(u.username) = lower($2)
	`, repo.ID, username)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var teamRole string
			if rows.Scan(&teamRole) == nil {
				best = maxRepoRole(best, teamRole)
			}
		}
	}
	return best
}

func (s *Store) RecordRepoEvent(repo Repository, eventType, actor string, payload any) {
	var actorID *int64
	if actor != "" {
		if user, ok := s.User(actor); ok {
			actorID = &user.ID
		}
	}
	data, _ := json.Marshal(payload)
	_, _ = s.db.Exec(context.Background(), `
		INSERT INTO repo_events (repo_id, event_type, actor_user_id, payload)
		VALUES ($1, $2, $3, $4)
	`, repo.ID, eventType, actorID, data)
}

func (s *Store) WatchRepository(username, owner, repoName string) error {
	user, ok := s.User(username)
	if !ok {
		return errors.New("user not found")
	}
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(context.Background(), `
		INSERT INTO repo_watchers (repo_id, user_id)
		VALUES ($1, $2)
		ON CONFLICT DO NOTHING
	`, repo.ID, user.ID)
	return err
}

func (s *Store) UnwatchRepository(username, owner, repoName string) error {
	user, ok := s.User(username)
	if !ok {
		return errors.New("user not found")
	}
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(context.Background(), `DELETE FROM repo_watchers WHERE repo_id = $1 AND user_id = $2`, repo.ID, user.ID)
	return err
}

func (s *Store) IsWatching(username, owner, repoName string) bool {
	user, ok := s.User(username)
	if !ok {
		return false
	}
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return false
	}
	var exists bool
	err = s.db.QueryRow(context.Background(), `SELECT EXISTS (SELECT 1 FROM repo_watchers WHERE repo_id = $1 AND user_id = $2)`, repo.ID, user.ID).Scan(&exists)
	return err == nil && exists
}

func (s *Store) NotifyWatchers(repo Repository, eventType, actor, subject, url string) {
	var actorID *int64
	if actor != "" {
		if user, ok := s.User(actor); ok {
			actorID = &user.ID
		}
	}
	_, _ = s.db.Exec(context.Background(), `
		INSERT INTO notifications (user_id, repo_id, actor_user_id, event_type, subject, url)
		SELECT w.user_id, $1, $2, $3, $4, $5
		FROM repo_watchers w
		WHERE w.repo_id = $1
		  AND ($2::bigint IS NULL OR w.user_id <> $2)
	`, repo.ID, actorID, eventType, subject, url)
}

func (s *Store) NotifyUser(username string, repo Repository, eventType, actor, subject, url string) {
	user, ok := s.User(username)
	if !ok {
		return
	}
	var actorID *int64
	if actor != "" {
		if actorUser, ok := s.User(actor); ok {
			if actorUser.ID == user.ID {
				return
			}
			actorID = &actorUser.ID
		}
	}
	_, _ = s.db.Exec(context.Background(), `
		INSERT INTO notifications (user_id, repo_id, actor_user_id, event_type, subject, url)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, user.ID, repo.ID, actorID, eventType, subject, url)
}

func (s *Store) Notifications(username string) []Notification {
	user, ok := s.User(username)
	if !ok {
		return nil
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT n.id, COALESCE(r.owner_name || '/' || r.name, ''), COALESCE(actor.username, ''), n.event_type, n.subject, n.url, n.read_at, n.created_at
		FROM notifications n
		LEFT JOIN repositories r ON r.id = n.repo_id
		LEFT JOIN users actor ON actor.id = n.actor_user_id
		WHERE n.user_id = $1
		ORDER BY n.created_at DESC, n.id DESC
		LIMIT 100
	`, user.ID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var notifications []Notification
	for rows.Next() {
		var notification Notification
		if rows.Scan(&notification.ID, &notification.Repo, &notification.Actor, &notification.EventType, &notification.Subject, &notification.URL, &notification.ReadAt, &notification.CreatedAt) == nil {
			notifications = append(notifications, notification)
		}
	}
	return notifications
}

func (s *Store) CreatePersonalAccessToken(username, name string, ttl time.Duration) (PersonalAccessToken, string, error) {
	user, ok := s.User(username)
	if !ok {
		return PersonalAccessToken{}, "", errors.New("user not found")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "personal access token"
	}
	raw, err := randomToken()
	if err != nil {
		return PersonalAccessToken{}, "", err
	}
	raw = "gtp_" + raw
	prefix := raw
	if len(prefix) > 12 {
		prefix = prefix[:12]
	}
	var expiresAt any
	if ttl > 0 {
		expiresAt = time.Now().UTC().Add(ttl)
	}
	var token PersonalAccessToken
	err = s.db.QueryRow(context.Background(), `
		INSERT INTO personal_access_tokens (user_id, name, token_hash, token_prefix, expires_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, name, token_prefix, created_at, expires_at, last_used_at
	`, user.ID, name, hashToken(raw), prefix, expiresAt).Scan(&token.ID, &token.Name, &token.Prefix, &token.CreatedAt, &token.ExpiresAt, &token.LastUsedAt)
	return token, raw, err
}

func (s *Store) PersonalAccessTokens(username string) []PersonalAccessToken {
	user, ok := s.User(username)
	if !ok {
		return nil
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT id, name, token_prefix, created_at, expires_at, last_used_at
		FROM personal_access_tokens
		WHERE user_id = $1 AND revoked_at IS NULL
		ORDER BY created_at DESC
	`, user.ID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var tokens []PersonalAccessToken
	for rows.Next() {
		var token PersonalAccessToken
		if rows.Scan(&token.ID, &token.Name, &token.Prefix, &token.CreatedAt, &token.ExpiresAt, &token.LastUsedAt) == nil {
			tokens = append(tokens, token)
		}
	}
	return tokens
}

func (s *Store) UserByPersonalAccessToken(raw string) (User, bool) {
	hash := hashToken(strings.TrimSpace(raw))
	var user User
	err := s.db.QueryRow(context.Background(), `
		SELECT u.id, u.username, u.email, u.password_hash, u.email_verified_at, u.email_notifications_enabled, u.totp_secret, u.totp_enabled_at, u.profile_picture_url, u.created_at
		FROM personal_access_tokens t
		JOIN users u ON u.id = t.user_id
		WHERE t.token_hash = $1
		  AND t.revoked_at IS NULL
		  AND (t.expires_at IS NULL OR t.expires_at > now())
	`, hash).Scan(&user.ID, &user.Username, &user.Email, &user.PasswordHash, &user.EmailVerifiedAt, &user.EmailNotificationsEnabled, &user.TOTPSecret, &user.TOTPEnabledAt, &user.ProfilePictureURL, &user.CreatedAt)
	if err != nil {
		return User{}, false
	}
	_, _ = s.db.Exec(context.Background(), `UPDATE personal_access_tokens SET last_used_at = now() WHERE token_hash = $1`, hash)
	user, err = s.hydrateUserKeys(context.Background(), user)
	return user, err == nil
}

func (s *Store) Search(username, query string) []SearchResult {
	return s.SearchWithFilters(username, query, SearchFilters{})
}

func (s *Store) SearchWithFilters(username, query string, filters SearchFilters) []SearchResult {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil
	}
	filters.Type = strings.TrimSpace(filters.Type)
	filters.Repo = strings.TrimSpace(filters.Repo)
	filters.Status = strings.TrimSpace(filters.Status)
	filters.Author = strings.TrimSpace(filters.Author)
	var results []SearchResult
	for _, repo := range s.List() {
		if !s.HasRepoRole(username, repo.Owner, repo.Name, "read") {
			continue
		}
		fullName := repo.FullName()
		if filters.Repo != "" && !strings.EqualFold(filters.Repo, fullName) && !strings.EqualFold(filters.Repo, repo.Name) {
			continue
		}
		if searchTypeAllowed(filters.Type, "repo") && filters.Status == "" && filters.Author == "" && (containsFold(fullName, query) || containsFold(repo.Description, query)) {
			results = append(results, SearchResult{
				Type:      "repo",
				Title:     fullName,
				URL:       "/r/" + repo.Owner + "/" + repo.Name + "/",
				Repo:      fullName,
				Snippet:   repo.Description,
				CreatedAt: repo.CreatedAt,
			})
		}
		if searchTypeAllowed(filters.Type, "issue") {
			for _, issue := range s.Issues(repo.Owner, repo.Name) {
				if filters.Status != "" && !strings.EqualFold(filters.Status, issue.Status) {
					continue
				}
				if filters.Author != "" && !strings.EqualFold(filters.Author, issue.Author) {
					continue
				}
				if containsFold(issue.Title, query) || containsFold(issue.Body, query) {
					results = append(results, SearchResult{
						Type:      "issue",
						Title:     fmt.Sprintf("#%d %s", issue.ID, issue.Title),
						URL:       fmt.Sprintf("/r/%s/%s/issues/%d", repo.Owner, repo.Name, issue.ID),
						Repo:      fullName,
						Status:    issue.Status,
						Snippet:   issue.Body,
						CreatedAt: issue.CreatedAt,
					})
				}
			}
		}
		if searchTypeAllowed(filters.Type, "pull") {
			for _, pr := range s.Pulls(repo.Owner, repo.Name) {
				if filters.Status != "" && !strings.EqualFold(filters.Status, pr.Status) {
					continue
				}
				if filters.Author != "" && !strings.EqualFold(filters.Author, pr.Author) {
					continue
				}
				if containsFold(pr.Title, query) || containsFold(pr.Body, query) {
					results = append(results, SearchResult{
						Type:      "pull",
						Title:     fmt.Sprintf("#%d %s", pr.ID, pr.Title),
						URL:       fmt.Sprintf("/r/%s/%s/pulls/%d", repo.Owner, repo.Name, pr.ID),
						Repo:      fullName,
						Status:    pr.Status,
						Snippet:   pr.Body,
						CreatedAt: pr.CreatedAt,
					})
				}
			}
		}
	}
	return results
}

func searchTypeAllowed(filter, resultType string) bool {
	return filter == "" || strings.EqualFold(filter, "all") || strings.EqualFold(filter, resultType)
}

func (r Repository) Key() string {
	return keyFor(r.Owner, r.Name)
}

func (r Repository) FullName() string {
	return r.Owner + "/" + r.Name
}

func validateSlug(label, value string) error {
	if !slugPattern.MatchString(value) {
		return fmt.Errorf("%s must start with a letter or number and only contain letters, numbers, dots, underscores, or dashes", label)
	}
	return nil
}

func keyFor(owner, name string) string {
	return strings.ToLower(owner) + "/" + strings.ToLower(name)
}

func (s *Store) pathFor(owner, name string) string {
	return filepath.Join(s.reposDir, owner, name+".git")
}

func (s *Store) requireRepo(owner, repoName string) (Repository, error) {
	repo, ok := s.Get(owner, repoName)
	if !ok {
		return Repository{}, errors.New("repository not found")
	}
	return repo, nil
}

func (s *Store) hydrateUserKeys(ctx context.Context, user User) (User, error) {
	rows, err := s.db.Query(ctx, `
		SELECT name, authorized_key, fingerprint, created_at
		FROM ssh_keys
		WHERE user_id = $1
		ORDER BY created_at
	`, user.ID)
	if err != nil {
		return User{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var key SSHKey
		if err := rows.Scan(&key.Name, &key.Authorized, &key.Fingerprint, &key.CreatedAt); err != nil {
			return User{}, err
		}
		user.SSHKeys = append(user.SSHKeys, key)
	}
	return user, rows.Err()
}

func scanRepo(row pgx.Row) (Repository, error) {
	var repo Repository
	err := row.Scan(&repo.ID, &repo.OwnerID, &repo.OwnerOrgID, &repo.OwnerType, &repo.Owner, &repo.Name, &repo.Description, &repo.DiskPath, &repo.Visibility, &repo.CreatedAt)
	return repo, err
}

func (s *Store) issueWithoutComments(owner, repoName string, id int) (Issue, bool) {
	var issue Issue
	err := s.db.QueryRow(context.Background(), `
		SELECT i.number, r.owner_name, r.name, i.title, i.body, u.username, i.status, i.created_at, i.updated_at
		FROM issues i
		JOIN repositories r ON r.id = i.repo_id
		JOIN users u ON u.id = i.author_user_id
		WHERE lower(r.owner_name) = lower($1) AND lower(r.name) = lower($2) AND i.number = $3
	`, owner, repoName, id).Scan(&issue.ID, &issue.Owner, &issue.Repo, &issue.Title, &issue.Body, &issue.Author, &issue.Status, &issue.CreatedAt, &issue.UpdatedAt)
	return issue, err == nil
}

func (s *Store) issueComments(owner, repoName string, id int) []Comment {
	rows, err := s.db.Query(context.Background(), `
		SELECT c.number, u.username, c.body, c.created_at
		FROM issue_comments c
		JOIN issues i ON i.id = c.issue_id
		JOIN repositories r ON r.id = i.repo_id
		JOIN users u ON u.id = c.author_user_id
		WHERE lower(r.owner_name) = lower($1) AND lower(r.name) = lower($2) AND i.number = $3
		ORDER BY c.number
	`, owner, repoName, id)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var comments []Comment
	for rows.Next() {
		var comment Comment
		if rows.Scan(&comment.ID, &comment.Author, &comment.Body, &comment.CreatedAt) == nil {
			comments = append(comments, comment)
		}
	}
	return comments
}

func (s *Store) pullWithoutComments(owner, repoName string, id int) (PullRequest, bool) {
	var pr PullRequest
	err := s.db.QueryRow(context.Background(), `
		SELECT p.number, r.owner_name, r.name, p.title, p.body, u.username, p.base_ref, p.head_ref, p.status, p.created_at, p.updated_at, p.merged_at
		FROM pull_requests p
		JOIN repositories r ON r.id = p.repo_id
		JOIN users u ON u.id = p.author_user_id
		WHERE lower(r.owner_name) = lower($1) AND lower(r.name) = lower($2) AND p.number = $3
	`, owner, repoName, id).Scan(&pr.ID, &pr.Owner, &pr.Repo, &pr.Title, &pr.Body, &pr.Author, &pr.Base, &pr.Head, &pr.Status, &pr.CreatedAt, &pr.UpdatedAt, &pr.MergedAt)
	return pr, err == nil
}

func (s *Store) pullComments(owner, repoName string, id int) []Comment {
	rows, err := s.db.Query(context.Background(), `
		SELECT c.number, u.username, c.body, c.created_at
		FROM pull_request_comments c
		JOIN pull_requests p ON p.id = c.pull_request_id
		JOIN repositories r ON r.id = p.repo_id
		JOIN users u ON u.id = c.author_user_id
		WHERE lower(r.owner_name) = lower($1) AND lower(r.name) = lower($2) AND p.number = $3
		ORDER BY c.number
	`, owner, repoName, id)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var comments []Comment
	for rows.Next() {
		var comment Comment
		if rows.Scan(&comment.ID, &comment.Author, &comment.Body, &comment.CreatedAt) == nil {
			comments = append(comments, comment)
		}
	}
	return comments
}

func (s *Store) hydrateIssueMetadata(issue *Issue) {
	repo, err := s.requireRepo(issue.Owner, issue.Repo)
	if err != nil {
		return
	}
	var issueID int64
	if s.db.QueryRow(context.Background(), `SELECT id FROM issues WHERE repo_id = $1 AND number = $2`, repo.ID, issue.ID).Scan(&issueID) != nil {
		return
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT l.id, l.name, l.color, l.description, l.created_at
		FROM issue_labels il
		JOIN repo_labels l ON l.id = il.label_id
		WHERE il.issue_id = $1
		ORDER BY lower(l.name)
	`, issueID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var label Label
			if rows.Scan(&label.ID, &label.Name, &label.Color, &label.Description, &label.CreatedAt) == nil {
				issue.Labels = append(issue.Labels, label)
			}
		}
	}
	rows, err = s.db.Query(context.Background(), `
		SELECT u.username
		FROM issue_assignees ia
		JOIN users u ON u.id = ia.user_id
		WHERE ia.issue_id = $1
		ORDER BY lower(u.username)
	`, issueID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var username string
			if rows.Scan(&username) == nil {
				issue.Assignees = append(issue.Assignees, username)
			}
		}
	}
	var milestone Milestone
	err = s.db.QueryRow(context.Background(), `
		SELECT m.number, m.title, m.description, to_char(m.due_on, 'YYYY-MM-DD'), m.status, m.created_at, m.updated_at
		FROM issues i
		JOIN milestones m ON m.id = i.milestone_id
		WHERE i.id = $1
	`, issueID).Scan(&milestone.ID, &milestone.Title, &milestone.Description, &milestone.DueOn, &milestone.Status, &milestone.CreatedAt, &milestone.UpdatedAt)
	if err == nil {
		issue.Milestone = &milestone
	}
}

func (s *Store) latestReviewStates(owner, repoName string, id int) map[string]string {
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return nil
	}
	rows, err := s.db.Query(context.Background(), `
		SELECT DISTINCT ON (u.id) u.username, rv.state
		FROM pull_request_reviews rv
		JOIN pull_requests p ON p.id = rv.pull_request_id
		JOIN users u ON u.id = rv.reviewer_user_id
		WHERE p.repo_id = $1 AND p.number = $2
		ORDER BY u.id, rv.created_at DESC, rv.id DESC
	`, repo.ID, id)
	if err != nil {
		return nil
	}
	defer rows.Close()
	latest := make(map[string]string)
	for rows.Next() {
		var reviewer, state string
		if rows.Scan(&reviewer, &state) == nil {
			latest[reviewer] = state
		}
	}
	return latest
}

func (s *Store) latestReviewStatesForCommit(owner, repoName string, id int, sha string) map[string]string {
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return nil
	}
	sha = strings.TrimSpace(sha)
	rows, err := s.db.Query(context.Background(), `
		SELECT DISTINCT ON (u.id) u.username, rv.state
		FROM pull_request_reviews rv
		JOIN pull_requests p ON p.id = rv.pull_request_id
		JOIN users u ON u.id = rv.reviewer_user_id
		WHERE p.repo_id = $1 AND p.number = $2 AND (rv.commit_sha = $3 OR rv.commit_sha = '')
		ORDER BY u.id, rv.created_at DESC, rv.id DESC
	`, repo.ID, id, sha)
	if err != nil {
		return nil
	}
	defer rows.Close()
	latest := make(map[string]string)
	for rows.Next() {
		var reviewer, state string
		if rows.Scan(&reviewer, &state) == nil {
			latest[reviewer] = state
		}
	}
	return latest
}

func (s *Store) staleReviewCount(owner, repoName string, id int, sha string) int {
	repo, err := s.requireRepo(owner, repoName)
	if err != nil {
		return 0
	}
	var count int
	_ = s.db.QueryRow(context.Background(), `
		SELECT count(*)
		FROM pull_request_reviews rv
		JOIN pull_requests p ON p.id = rv.pull_request_id
		WHERE p.repo_id = $1 AND p.number = $2 AND rv.commit_sha <> '' AND rv.commit_sha <> $3 AND rv.state IN ('approved', 'changes_requested')
	`, repo.ID, id, strings.TrimSpace(sha)).Scan(&count)
	return count
}

func randomToken() (string, error) {
	var data [32]byte
	if _, err := rand.Read(data[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(data[:]), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func tokenPrefix(token string) string {
	if len(token) > 12 {
		return token[:12]
	}
	return token
}

func (s *Store) attachRunnerRepo(agent RunnerAgent) RunnerAgent {
	var owner, name string
	if s.db.QueryRow(context.Background(), `SELECT owner_name, name FROM repositories WHERE id = $1`, agent.RepoID).Scan(&owner, &name) == nil {
		agent.Owner = owner
		agent.Repo = name
	}
	return agent
}

func mapConstraintError(err error, message string) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return errors.New(message)
	}
	return err
}

func splitCSV(value string) []string {
	raw := strings.Split(value, ",")
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		item = strings.TrimSpace(item)
		if item != "" {
			out = append(out, item)
		}
	}
	return out
}

func containsFold(value, query string) bool {
	return strings.Contains(strings.ToLower(value), strings.ToLower(query))
}

func cleanList(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			out = append(out, value)
		}
	}
	return out
}

func repoRoleRank(role string) int {
	switch role {
	case "read":
		return 1
	case "write":
		return 2
	case "admin":
		return 3
	default:
		return 0
	}
}

func orgRoleRank(role string) int {
	switch role {
	case "member":
		return 1
	case "admin":
		return 2
	case "owner":
		return 3
	default:
		return 0
	}
}

func maxRepoRole(a, b string) string {
	if repoRoleRank(b) > repoRoleRank(a) {
		return b
	}
	return a
}

func fetchMirror(repoPath, remote string) error {
	if _, err := exec.Command("git", "--git-dir", repoPath, "remote", "remove", "import").CombinedOutput(); err != nil {
		// The remote usually does not exist on first import.
	}
	if out, err := exec.Command("git", "--git-dir", repoPath, "remote", "add", "import", remote).CombinedOutput(); err != nil {
		return fmt.Errorf("git remote add failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	if out, err := exec.Command("git", "--git-dir", repoPath, "fetch", "--prune", "import", "+refs/*:refs/*").CombinedOutput(); err != nil {
		return fmt.Errorf("git fetch failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	_, _ = exec.Command("git", "--git-dir", repoPath, "remote", "remove", "import").CombinedOutput()
	return nil
}

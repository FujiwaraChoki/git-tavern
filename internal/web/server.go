package web

import (
	"bytes"
	"context"
	"crypto/rand"
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gittavern/gittavern/internal/ci"
	"github.com/gittavern/gittavern/internal/gitrepo"
	"github.com/gittavern/gittavern/internal/notify"
	"github.com/gittavern/gittavern/internal/store"
)

//go:embed static
var staticFS embed.FS

const maxProfilePictureBytes = 5 << 20

type Config struct {
	DataDir  string
	HTTPAddr string
	SSHAddr  string
}

type Server struct {
	store     *store.Store
	config    Config
	templates *template.Template
	emailer   *notify.Emailer
	limiter   *rateLimiter
}

type rateLimiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

func New(repoStore *store.Store, config Config) http.Handler {
	server := &Server{
		store:   repoStore,
		config:  config,
		emailer: notify.NewEmailer(repoStore),
		limiter: &rateLimiter{hits: make(map[string][]time.Time)},
		templates: template.Must(template.New("gittavern").Funcs(template.FuncMap{
			"repoPathURL": repoPathURL,
			"repoRefURL":  repoRefURL,
			"repoSHAURL":  repoSHAURL,
			"inc":         func(i int) int { return i + 1 },
			"json": func(v any) template.JS {
				data, err := json.Marshal(v)
				if err != nil {
					return "null"
				}
				return template.JS(data)
			},
		}).Parse(templates)),
	}

	mux := http.NewServeMux()
	staticSub, _ := fs.Sub(staticFS, "static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticSub))))
	mux.Handle("GET /uploads/", http.StripPrefix("/uploads/", http.FileServer(http.Dir(filepath.Join(repoStore.DataDir(), "uploads")))))
	mux.HandleFunc("GET /favicon.png", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		data, err := fs.ReadFile(staticFS, "static/logo.png")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(data)
	})
	mux.HandleFunc("GET /", server.home)
	mux.HandleFunc("GET /signup", server.signupForm)
	mux.HandleFunc("POST /signup", server.signup)
	mux.HandleFunc("GET /login", server.loginForm)
	mux.HandleFunc("POST /login", server.login)
	mux.HandleFunc("GET /forgot-password", server.forgotPasswordForm)
	mux.HandleFunc("POST /forgot-password", server.sendPasswordReset)
	mux.HandleFunc("GET /reset-password", server.resetPasswordForm)
	mux.HandleFunc("POST /reset-password", server.resetPassword)
	mux.HandleFunc("GET /verify-email", server.verifyEmail)
	mux.HandleFunc("POST /logout", server.logout)
	mux.HandleFunc("GET /settings", server.settings)
	mux.HandleFunc("POST /settings/profile", server.saveProfile)
	mux.HandleFunc("POST /settings/security/verify-email", server.sendVerificationEmail)
	mux.HandleFunc("POST /settings/security/totp/setup", server.setupTOTP)
	mux.HandleFunc("POST /settings/security/totp", server.saveTOTP)
	mux.HandleFunc("POST /settings/notifications", server.saveNotificationPrefs)
	mux.HandleFunc("POST /settings/sessions/revoke", server.revokeSession)
	mux.HandleFunc("GET /settings/keys", server.keysForm)
	mux.HandleFunc("POST /settings/keys", server.addKey)
	mux.HandleFunc("GET /settings/tokens", server.tokensForm)
	mux.HandleFunc("POST /settings/tokens", server.createToken)
	mux.HandleFunc("GET /notifications", server.notifications)
	mux.HandleFunc("GET /search", server.search)
	mux.HandleFunc("GET /git/", server.gitHTTP)
	mux.HandleFunc("POST /git/", server.gitHTTP)
	mux.HandleFunc("GET /api/user", server.apiCurrentUser)
	mux.HandleFunc("GET /api/repos", server.apiRepos)
	mux.HandleFunc("GET /api/repos/{owner}/{repo}", server.apiRepo)
	mux.HandleFunc("GET /api/repos/{owner}/{repo}/issues", server.apiIssues)
	mux.HandleFunc("POST /api/repos/{owner}/{repo}/issues", server.apiCreateIssue)
	mux.HandleFunc("GET /api/repos/{owner}/{repo}/pulls", server.apiPulls)
	mux.HandleFunc("POST /api/repos/{owner}/{repo}/statuses/{sha}", server.apiCreateStatus)
	mux.HandleFunc("POST /api/runners/register", server.apiRegisterRunner)
	mux.HandleFunc("POST /api/runners/jobs/claim", server.apiClaimRunnerJob)
	mux.HandleFunc("GET /api/runners/jobs/{id}", server.apiRunnerJobStatus)
	mux.HandleFunc("POST /api/runners/jobs/{id}/heartbeat", server.apiHeartbeatRunnerJob)
	mux.HandleFunc("POST /api/runners/jobs/{id}/logs", server.apiAppendRunnerJobLog)
	mux.HandleFunc("POST /api/runners/jobs/{id}/complete", server.apiCompleteRunnerJob)
	mux.HandleFunc("GET /orgs/new", server.newOrgForm)
	mux.HandleFunc("POST /orgs", server.createOrg)
	mux.HandleFunc("POST /org-invitations/accept", server.acceptOrgInvitation)
	mux.HandleFunc("GET /o/{org}", server.orgProfile)
	mux.HandleFunc("POST /o/{org}/members", server.addOrgMember)
	mux.HandleFunc("POST /o/{org}/invitations", server.createOrgInvitation)
	mux.HandleFunc("POST /o/{org}/teams", server.createOrgTeam)
	mux.HandleFunc("POST /o/{org}/teams/members", server.addOrgTeamMember)
	mux.HandleFunc("POST /o/{org}/teams/repos", server.grantTeamRepoRole)
	mux.HandleFunc("GET /new", server.newRepoForm)
	mux.HandleFunc("POST /repos", server.createRepo)
	mux.HandleFunc("GET /import", server.importForm)
	mux.HandleFunc("POST /import", server.importRepo)
	mux.HandleFunc("GET /u/{username}", server.profile)
	mux.HandleFunc("GET /r/", server.repoRoute)
	mux.HandleFunc("POST /r/", server.repoRoute)
	return server.guard(mux)
}

func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			if !sameOrigin(r) {
				http.Error(w, "cross-site request rejected", http.StatusForbidden)
				return
			}
			if s.limiter.blocked(clientIP(r), r.URL.Path) {
				http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func sameOrigin(r *http.Request) bool {
	host := r.Host
	for _, value := range []string{r.Header.Get("Origin"), r.Header.Get("Referer")} {
		if strings.TrimSpace(value) == "" {
			continue
		}
		parsed, err := url.Parse(value)
		if err != nil || parsed.Host == "" {
			return false
		}
		if !strings.EqualFold(parsed.Host, host) {
			return false
		}
	}
	return true
}

func (l *rateLimiter) blocked(ip, path string) bool {
	if strings.HasPrefix(path, "/api/runners/") {
		return false
	}
	window, limit := time.Minute, 120
	if path == "/login" || path == "/signup" || strings.Contains(path, "password") {
		window, limit = 5*time.Minute, 25
	}
	key := ip + "|" + path
	now := time.Now()
	cutoff := now.Add(-window)
	l.mu.Lock()
	defer l.mu.Unlock()
	hits := l.hits[key]
	kept := hits[:0]
	for _, hit := range hits {
		if hit.After(cutoff) {
			kept = append(kept, hit)
		}
	}
	if len(kept) >= limit {
		l.hits[key] = kept
		return true
	}
	l.hits[key] = append(kept, now)
	return false
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	currentUser, ok := s.currentUser(r)
	var recent []store.Repository
	var totalRepos int
	if ok {
		owned := visibleReposByOwner(s.store, currentUser.Username, currentUser.Username)
		totalRepos = len(owned)
		if len(owned) > 4 {
			recent = owned[:4]
		} else {
			recent = owned
		}
	}
	s.render(w, r, "home", map[string]any{
		"Title":       "GitTavern",
		"Recent":      recent,
		"TotalRepos":  totalRepos,
		"SSHAddr":     s.config.SSHAddr,
		"CurrentUser": currentUser,
		"SignedIn":    ok,
	})
}

func (s *Server) settings(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	s.render(w, r, "settings", map[string]any{
		"Title":            "Settings",
		"CurrentUser":      user,
		"SignedIn":         true,
		"Notice":           r.URL.Query().Get("notice"),
		"Error":            r.URL.Query().Get("error"),
		"VerificationSent": r.URL.Query().Get("verification_sent") == "1",
		"Orgs":             s.store.OrganizationsForUser(user.Username),
		"Tokens":           s.store.PersonalAccessTokens(user.Username),
		"InvitationToken":  r.URL.Query().Get("invitation_token"),
		"Sessions":         s.store.Sessions(user.Username, sessionToken(r)),
	})
}

func (s *Server) saveProfile(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		r.Body = http.MaxBytesReader(w, r.Body, maxProfilePictureBytes+1024)
		if err := r.ParseMultipartForm(maxProfilePictureBytes + 1024); err != nil {
			http.Redirect(w, r, "/settings?error="+url.QueryEscape("Profile picture was not uploaded: "+err.Error()), http.StatusSeeOther)
			return
		}
		redirectPath := safeLocalRedirect(r.FormValue("redirect"), "/settings")
		file, _, err := r.FormFile("profile_picture")
		if err != nil {
			http.Redirect(w, r, redirectPath+"?error="+url.QueryEscape("Choose an image to upload."), http.StatusSeeOther)
			return
		}
		defer file.Close()
		pictureURL, err := s.saveProfilePictureUpload(user.Username, file)
		if err != nil {
			http.Redirect(w, r, redirectPath+"?error="+url.QueryEscape(err.Error()), http.StatusSeeOther)
			return
		}
		if err := s.store.SetProfilePicture(user.Username, pictureURL); err != nil {
			http.Redirect(w, r, redirectPath+"?error="+url.QueryEscape("Profile was not saved: "+err.Error()), http.StatusSeeOther)
			return
		}
		s.removeUploadedProfilePicture(user.ProfilePictureURL)
		http.Redirect(w, r, redirectPath+"?notice="+url.QueryEscape("Profile picture updated."), http.StatusSeeOther)
		return
	}

	redirectPath := safeLocalRedirect(r.FormValue("redirect"), "/settings")
	pictureURL := strings.TrimSpace(r.FormValue("profile_picture_url"))
	if err := validateProfilePictureURL(pictureURL); err != nil {
		http.Redirect(w, r, redirectPath+"?error="+url.QueryEscape(err.Error()), http.StatusSeeOther)
		return
	}
	if err := s.store.SetProfilePicture(user.Username, pictureURL); err != nil {
		http.Redirect(w, r, redirectPath+"?error="+url.QueryEscape("Profile was not saved: "+err.Error()), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, redirectPath+"?notice="+url.QueryEscape("Profile updated."), http.StatusSeeOther)
}

func (s *Server) saveProfilePictureUpload(username string, file io.Reader) (string, error) {
	var buf bytes.Buffer
	written, err := io.Copy(&buf, io.LimitReader(file, maxProfilePictureBytes+1))
	if err != nil {
		return "", fmt.Errorf("Profile picture was not uploaded: %w", err)
	}
	if written == 0 {
		return "", fmt.Errorf("Choose an image to upload.")
	}
	if written > maxProfilePictureBytes {
		return "", fmt.Errorf("Profile picture must be 5 MB or smaller.")
	}
	contentType := http.DetectContentType(buf.Bytes())
	ext, ok := map[string]string{
		"image/gif":  ".gif",
		"image/jpeg": ".jpg",
		"image/png":  ".png",
		"image/webp": ".webp",
	}[contentType]
	if !ok {
		return "", fmt.Errorf("Profile picture must be a PNG, JPG, GIF, or WebP image.")
	}
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return "", fmt.Errorf("Profile picture was not uploaded: %w", err)
	}
	filename := username + "-" + base64.RawURLEncoding.EncodeToString(token[:]) + ext
	dir := filepath.Join(s.store.DataDir(), "uploads", "avatars")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("Profile picture was not uploaded: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, filename), buf.Bytes(), 0o644); err != nil {
		return "", fmt.Errorf("Profile picture was not uploaded: %w", err)
	}
	return "/uploads/avatars/" + url.PathEscape(filename), nil
}

func (s *Server) removeUploadedProfilePicture(pictureURL string) {
	parsed, err := url.Parse(pictureURL)
	if err != nil || !strings.HasPrefix(parsed.Path, "/uploads/avatars/") {
		return
	}
	_ = os.Remove(filepath.Join(s.store.DataDir(), "uploads", "avatars", path.Base(parsed.Path)))
}

func safeLocalRedirect(raw, fallback string) string {
	if raw == "" || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") {
		return fallback
	}
	return raw
}

func validateProfilePictureURL(raw string) error {
	if raw == "" {
		return nil
	}
	if len(raw) > 2048 {
		return fmt.Errorf("profile picture URL is too long")
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return fmt.Errorf("profile picture must be an http or https URL")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("profile picture must be an http or https URL")
	}
	return nil
}

func (s *Server) newRepoForm(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	s.render(w, r, "new_repo", map[string]any{
		"Title":       "New repository",
		"CurrentUser": user,
		"SignedIn":    true,
		"Orgs":        s.store.OrganizationsForUser(user.Username),
	})
}

func (s *Server) newOrgForm(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	s.render(w, r, "new_org", map[string]any{
		"Title":       "New organization",
		"CurrentUser": user,
		"SignedIn":    true,
	})
}

func (s *Server) createOrg(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	org, err := s.store.CreateOrganization(user.Username, r.FormValue("name"), r.FormValue("display_name"))
	if err != nil {
		s.error(w, r, http.StatusBadRequest, "Organization was not created", err.Error())
		return
	}
	http.Redirect(w, r, "/o/"+url.PathEscape(org.Name), http.StatusSeeOther)
}

func (s *Server) orgProfile(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	orgName := r.PathValue("org")
	org, exists := s.store.Organization(orgName)
	if !exists {
		s.error(w, r, http.StatusNotFound, "Organization not found", "@"+orgName+" does not exist.")
		return
	}
	repos := visibleReposByOwner(s.store, user.Username, org.Name)
	s.render(w, r, "org", map[string]any{
		"Title":       org.Name,
		"CurrentUser": user,
		"SignedIn":    true,
		"Org":         org,
		"Members":     s.store.OrgMembers(org.Name),
		"Invitations": s.store.OrgInvitations(org.Name),
		"Teams":       s.store.OrgTeams(org.Name),
		"AuditLog":    s.store.OrgAuditLog(org.Name),
		"Repos":       repos,
		"CanAdmin":    s.store.HasOrgRole(user.Username, org.Name, "admin"),
	})
}

func (s *Server) addOrgMember(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	orgName := r.PathValue("org")
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	if err := s.store.AddOrgMember(user.Username, orgName, r.FormValue("username"), r.FormValue("role")); err != nil {
		s.error(w, r, http.StatusBadRequest, "Member was not added", err.Error())
		return
	}
	http.Redirect(w, r, "/o/"+url.PathEscape(orgName), http.StatusSeeOther)
}

func (s *Server) createOrgInvitation(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	orgName := r.PathValue("org")
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	inv, raw, err := s.store.CreateOrgInvitation(user.Username, orgName, r.FormValue("email"), r.FormValue("role"), 7*24*time.Hour)
	if err != nil {
		s.error(w, r, http.StatusBadRequest, "Invitation was not created", err.Error())
		return
	}
	acceptURL := s.emailer.URL("/settings?invitation_token=" + url.QueryEscape(raw))
	_ = s.emailer.Send(r.Context(), notify.Email{
		To:      inv.Email,
		Subject: "Invitation to join " + inv.Org + " on GitTavern",
		Text:    fmt.Sprintf("%s invited you to join %s as %s.\n\nAccept: %s", user.Username, inv.Org, inv.Role, acceptURL),
	})
	http.Redirect(w, r, "/o/"+url.PathEscape(orgName), http.StatusSeeOther)
}

func (s *Server) acceptOrgInvitation(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	if err := s.store.AcceptOrgInvitation(user.Username, r.FormValue("token")); err != nil {
		s.error(w, r, http.StatusBadRequest, "Invitation was not accepted", err.Error())
		return
	}
	http.Redirect(w, r, "/settings", http.StatusSeeOther)
}

func (s *Server) createOrgTeam(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	orgName := r.PathValue("org")
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	if _, err := s.store.CreateOrgTeam(user.Username, orgName, r.FormValue("name"), r.FormValue("description")); err != nil {
		s.error(w, r, http.StatusBadRequest, "Team was not created", err.Error())
		return
	}
	http.Redirect(w, r, "/o/"+url.PathEscape(orgName), http.StatusSeeOther)
}

func (s *Server) addOrgTeamMember(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	orgName := r.PathValue("org")
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	if err := s.store.AddOrgTeamMember(user.Username, orgName, r.FormValue("team"), r.FormValue("username")); err != nil {
		s.error(w, r, http.StatusBadRequest, "Team member was not added", err.Error())
		return
	}
	http.Redirect(w, r, "/o/"+url.PathEscape(orgName), http.StatusSeeOther)
}

func (s *Server) grantTeamRepoRole(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	orgName := r.PathValue("org")
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	if err := s.store.GrantTeamRepoRole(user.Username, orgName, r.FormValue("team"), r.FormValue("repo"), r.FormValue("role")); err != nil {
		s.error(w, r, http.StatusBadRequest, "Team repository access was not saved", err.Error())
		return
	}
	http.Redirect(w, r, "/o/"+url.PathEscape(orgName), http.StatusSeeOther)
}

func (s *Server) profile(w http.ResponseWriter, r *http.Request) {
	currentUser, signedIn := s.currentUser(r)
	if !signedIn {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	username := r.PathValue("username")
	user, ok := s.store.User(username)
	if !ok {
		s.error(w, r, http.StatusNotFound, "User not found", "@"+username+" does not exist.")
		return
	}
	repos := visibleReposByOwner(s.store, currentUser.Username, user.Username)
	tab := r.URL.Query().Get("tab")
	if tab == "" {
		tab = "overview"
	}
	template := "profile_overview"
	if tab == "repositories" {
		template = "profile_repos"
	}
	preview := repos
	if len(preview) > 6 {
		preview = preview[:6]
	}
	s.render(w, r, template, map[string]any{
		"Title":       "@" + user.Username,
		"User":        user,
		"Repos":       repos,
		"Preview":     preview,
		"RepoCount":   len(repos),
		"KeyCount":    len(user.SSHKeys),
		"SSHAddr":     s.config.SSHAddr,
		"CurrentUser": currentUser,
		"SignedIn":    true,
		"Tab":         tab,
		"IsSelf":      strings.EqualFold(currentUser.Username, user.Username),
		"ProfileURL":  "/u/" + url.PathEscape(user.Username),
	})
}

func reposByOwner(all []store.Repository, owner string) []store.Repository {
	out := make([]store.Repository, 0, len(all))
	for _, r := range all {
		if strings.EqualFold(r.Owner, owner) {
			out = append(out, r)
		}
	}
	return out
}

func visibleReposByOwner(repoStore *store.Store, viewer, owner string) []store.Repository {
	all := reposByOwner(repoStore.List(), owner)
	out := make([]store.Repository, 0, len(all))
	for _, repo := range all {
		if repoStore.HasRepoRole(viewer, repo.Owner, repo.Name, "read") {
			out = append(out, repo)
		}
	}
	return out
}

func (s *Server) signupForm(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "signup", map[string]any{"Title": "Create account"})
}

func (s *Server) signup(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	user, err := s.store.RegisterUser(r.FormValue("username"), r.FormValue("email"), r.FormValue("password"))
	if err != nil {
		s.error(w, r, http.StatusBadRequest, "Account was not created", err.Error())
		return
	}
	if err := s.signIn(w, r, user.Username); err != nil {
		s.error(w, r, http.StatusInternalServerError, "Could not sign in", err.Error())
		return
	}
	_ = s.sendVerification(user, r)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) loginForm(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "login", map[string]any{"Title": "Sign in"})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	user, ok := s.store.AuthenticateUser(r.FormValue("username"), r.FormValue("password"))
	if !ok {
		s.error(w, r, http.StatusUnauthorized, "Sign in failed", "That username and password did not match.")
		return
	}
	if user.TOTPEnabledAt != nil && !store.VerifyTOTP(user.TOTPSecret, r.FormValue("totp_code"), time.Now()) {
		s.error(w, r, http.StatusUnauthorized, "Two-factor code required", "Enter a valid authenticator code for this account.")
		return
	}
	if err := s.signIn(w, r, user.Username); err != nil {
		s.error(w, r, http.StatusInternalServerError, "Could not sign in", err.Error())
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) forgotPasswordForm(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "forgot_password", map[string]any{"Title": "Reset password"})
}

func (s *Server) sendPasswordReset(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	raw, user, err := s.store.CreatePasswordResetToken(r.FormValue("email"), time.Hour)
	if err == nil {
		resetURL := s.emailer.URL("/reset-password?token=" + url.QueryEscape(raw))
		_ = s.emailer.Send(r.Context(), notify.Email{To: user.Email, Subject: "Reset your GitTavern password", Text: "Reset your password:\n\n" + resetURL})
	}
	s.render(w, r, "forgot_password_sent", map[string]any{"Title": "Reset sent"})
}

func (s *Server) resetPasswordForm(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "reset_password", map[string]any{"Title": "New password", "Token": r.URL.Query().Get("token")})
}

func (s *Server) resetPassword(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	if err := s.store.ResetPassword(r.FormValue("token"), r.FormValue("password")); err != nil {
		s.error(w, r, http.StatusBadRequest, "Password was not reset", err.Error())
		return
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (s *Server) verifyEmail(w http.ResponseWriter, r *http.Request) {
	if err := s.store.VerifyEmail(r.URL.Query().Get("token")); err != nil {
		s.error(w, r, http.StatusBadRequest, "Email was not verified", err.Error())
		return
	}
	http.Redirect(w, r, "/settings", http.StatusSeeOther)
}

func (s *Server) sendVerificationEmail(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	if err := s.sendVerification(user, r); err != nil {
		http.Redirect(w, r, "/settings?error="+url.QueryEscape("Verification email was not sent: "+err.Error()), http.StatusSeeOther)
		return
	}
	values := url.Values{}
	values.Set("verification_sent", "1")
	values.Set("notice", "Verification email sent to "+user.Email+".")
	http.Redirect(w, r, "/settings?"+values.Encode(), http.StatusSeeOther)
}

func (s *Server) setupTOTP(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	if _, err := s.store.EnsureTOTPSecret(user.Username); err != nil {
		s.error(w, r, http.StatusBadRequest, "Authenticator setup failed", err.Error())
		return
	}
	http.Redirect(w, r, "/settings", http.StatusSeeOther)
}

func (s *Server) saveTOTP(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	enable := r.FormValue("enabled") == "on"
	if err := s.store.SetTOTPEnabled(user.Username, r.FormValue("code"), enable); err != nil {
		s.error(w, r, http.StatusBadRequest, "Authenticator setting was not saved", err.Error())
		return
	}
	http.Redirect(w, r, "/settings", http.StatusSeeOther)
}

func (s *Server) revokeSession(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	id, _ := strconv.ParseInt(r.FormValue("id"), 10, 64)
	if id > 0 {
		_ = s.store.DeleteSessionByID(user.Username, id)
	}
	http.Redirect(w, r, "/settings", http.StatusSeeOther)
}

func (s *Server) saveNotificationPrefs(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	if err := s.store.SetEmailNotifications(user.Username, r.FormValue("email_notifications") == "on"); err != nil {
		s.error(w, r, http.StatusBadRequest, "Notification preferences were not saved", err.Error())
		return
	}
	http.Redirect(w, r, "/settings", http.StatusSeeOther)
}

func (s *Server) sendVerification(user store.User, r *http.Request) error {
	if user.EmailVerifiedAt != nil {
		return nil
	}
	raw, err := s.store.CreateEmailVerificationToken(user.Username, 24*time.Hour)
	if err != nil {
		return err
	}
	verifyURL := s.emailer.URL("/verify-email?token=" + url.QueryEscape(raw))
	return s.emailer.Send(r.Context(), notify.Email{To: user.Email, Subject: "Verify your GitTavern email", Text: "Verify your email:\n\n" + verifyURL})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie("gittavern_session"); err == nil {
		s.store.DeleteSession(cookie.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "gittavern_session",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (s *Server) keysForm(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	s.render(w, r, "keys", map[string]any{
		"Title":       "SSH keys",
		"CurrentUser": user,
		"SignedIn":    true,
	})
}

func (s *Server) addKey(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	if _, err := s.store.AddSSHKey(user.Username, r.FormValue("name"), r.FormValue("key")); err != nil {
		s.error(w, r, http.StatusBadRequest, "SSH key was not added", err.Error())
		return
	}
	http.Redirect(w, r, "/settings/keys", http.StatusSeeOther)
}

func (s *Server) tokensForm(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	s.render(w, r, "tokens", map[string]any{
		"Title":       "Personal access tokens",
		"CurrentUser": user,
		"SignedIn":    true,
		"Tokens":      s.store.PersonalAccessTokens(user.Username),
	})
}

func (s *Server) createToken(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	days, _ := strconv.Atoi(strings.TrimSpace(r.FormValue("days")))
	var ttl time.Duration
	if days > 0 {
		ttl = time.Duration(days) * 24 * time.Hour
	}
	token, raw, err := s.store.CreatePersonalAccessToken(user.Username, r.FormValue("name"), ttl)
	if err != nil {
		s.error(w, r, http.StatusBadRequest, "Token was not created", err.Error())
		return
	}
	s.render(w, r, "token_created", map[string]any{
		"Title":       "Token created",
		"CurrentUser": user,
		"SignedIn":    true,
		"Token":       token,
		"RawToken":    raw,
	})
}

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	filters := store.SearchFilters{
		Type:   r.URL.Query().Get("type"),
		Repo:   r.URL.Query().Get("repo"),
		Status: r.URL.Query().Get("status"),
		Author: r.URL.Query().Get("author"),
	}
	results := s.store.SearchWithFilters(user.Username, query, filters)
	if filters.Type == "" || filters.Type == "all" || filters.Type == "code" {
		results = append(results, s.codeSearch(user.Username, query, filters)...)
	}
	s.render(w, r, "search", map[string]any{
		"Title":       "Search",
		"CurrentUser": user,
		"SignedIn":    true,
		"Query":       query,
		"Filters":     filters,
		"Results":     results,
	})
}

func (s *Server) codeSearch(username, query string, filters store.SearchFilters) []store.SearchResult {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var results []store.SearchResult
	for _, repo := range s.store.List() {
		if len(results) >= 100 {
			break
		}
		if !s.store.HasRepoRole(username, repo.Owner, repo.Name, "read") {
			continue
		}
		if filters.Repo != "" && !strings.EqualFold(filters.Repo, repo.FullName()) && !strings.EqualFold(filters.Repo, repo.Name) {
			continue
		}
		if filters.Status != "" || filters.Author != "" {
			continue
		}
		repoPath, err := s.store.Path(repo.Owner, repo.Name)
		if err != nil || gitrepo.IsEmpty(ctx, repoPath) {
			continue
		}
		ref := gitrepo.DefaultBranch(ctx, repoPath)
		matches, err := gitrepo.Grep(ctx, repoPath, ref, query, 20)
		if err != nil {
			continue
		}
		for _, match := range matches {
			values := url.Values{}
			values.Set("ref", ref)
			values.Set("path", match.Path)
			results = append(results, store.SearchResult{
				Type:    "code",
				Title:   match.Path + ":" + match.Line,
				URL:     "/r/" + repo.Owner + "/" + repo.Name + "/blob?" + values.Encode(),
				Repo:    repo.FullName(),
				Snippet: match.Text,
			})
			if len(results) >= 100 {
				break
			}
		}
	}
	return results
}

func (s *Server) notifications(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	s.render(w, r, "notifications", map[string]any{
		"Title":         "Notifications",
		"CurrentUser":   user,
		"SignedIn":      true,
		"Notifications": s.store.Notifications(user.Username),
	})
}

func (s *Server) gitHTTP(w http.ResponseWriter, r *http.Request) {
	owner, name, pathInfo, ok := parseGitHTTPPath(r.URL.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}
	service := gitHTTPService(r)
	if service == "" {
		http.Error(w, "unsupported Git HTTP request", http.StatusBadRequest)
		return
	}
	user, ok := s.gitHTTPUser(r)
	if !ok {
		w.Header().Set("WWW-Authenticate", `Basic realm="GitTavern Git"`)
		http.Error(w, "authentication required", http.StatusUnauthorized)
		return
	}
	if !s.store.CanGitAccess(user.Username, owner, name, service) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if _, err := s.store.Path(owner, name); err != nil {
		http.NotFound(w, r)
		return
	}
	receiveUpdate := service == "git-receive-pack" && r.Method == http.MethodPost

	cmd := exec.CommandContext(r.Context(), "git", "http-backend")
	cmd.Env = append(os.Environ(),
		"GIT_PROJECT_ROOT="+s.store.RepositoriesDir(),
		"GIT_HTTP_EXPORT_ALL=1",
		"PATH_INFO="+pathInfo,
		"REQUEST_METHOD="+r.Method,
		"QUERY_STRING="+r.URL.RawQuery,
		"CONTENT_TYPE="+r.Header.Get("Content-Type"),
		"REMOTE_USER="+user.Username,
		"REMOTE_ADDR="+r.RemoteAddr,
		"HTTP_USER_AGENT="+r.UserAgent(),
	)
	if receiveUpdate {
		cmd.Env = append(cmd.Env, gitHTTPBranchProtectionEnv(s.store, owner, name)...)
		if repoPath, err := s.store.Path(owner, name); err == nil {
			_ = ensureGitHTTPPreReceiveHook(repoPath)
		}
	}
	pushEventFile := ""
	if receiveUpdate {
		file, err := os.CreateTemp("", "gittavern-push-events-*")
		if err == nil {
			pushEventFile = file.Name()
			_ = file.Close()
			cmd.Env = append(cmd.Env, "GITTAVERN_PUSH_EVENT_FILE="+pushEventFile)
		}
	}
	cmd.Stdin = r.Body
	out, err := cmd.Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			http.Error(w, strings.TrimSpace(string(exit.Stderr)), http.StatusInternalServerError)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeGitHTTPBackendResponse(w, out)
	if receiveUpdate {
		if repo, ok := s.store.Get(owner, name); ok {
			go func() {
				if pushEventFile != "" {
					defer os.Remove(pushEventFile)
				}
				_ = ci.RunPushEventFile(context.Background(), s.store, repo, user.Username, pushEventFile)
			}()
		}
	}
}

func (s *Server) gitHTTPUser(r *http.Request) (store.User, bool) {
	if strings.HasPrefix(strings.ToLower(r.Header.Get("Authorization")), "bearer ") {
		return s.store.UserByPersonalAccessToken(strings.TrimSpace(r.Header.Get("Authorization")[7:]))
	}
	_, password, ok := r.BasicAuth()
	if !ok || password == "" {
		return store.User{}, false
	}
	return s.store.UserByPersonalAccessToken(password)
}

func (s *Server) apiUser(w http.ResponseWriter, r *http.Request) (store.User, bool) {
	if strings.HasPrefix(strings.ToLower(r.Header.Get("Authorization")), "bearer ") {
		if user, ok := s.store.UserByPersonalAccessToken(strings.TrimSpace(r.Header.Get("Authorization")[7:])); ok {
			return user, true
		}
	}
	if user, ok := s.currentUser(r); ok {
		return user, true
	}
	w.Header().Set("WWW-Authenticate", `Bearer realm="GitTavern API"`)
	writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "authentication required"})
	return store.User{}, false
}

func (s *Server) apiCreateStatus(w http.ResponseWriter, r *http.Request) {
	user, ok := s.apiUser(w, r)
	if !ok {
		return
	}
	owner := r.PathValue("owner")
	repoName := r.PathValue("repo")
	if !s.store.HasRepoRole(user.Username, owner, repoName, "write") {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "write access required"})
		return
	}
	var payload struct {
		State       string `json:"state"`
		Context     string `json:"context"`
		Description string `json:"description"`
		TargetURL   string `json:"target_url"`
	}
	if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
			return
		}
	} else {
		if err := r.ParseForm(); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid form"})
			return
		}
		payload.State = r.FormValue("state")
		payload.Context = r.FormValue("context")
		payload.Description = r.FormValue("description")
		payload.TargetURL = r.FormValue("target_url")
	}
	status, err := s.store.CreateCommitStatus(owner, repoName, r.PathValue("sha"), payload.Context, payload.State, payload.Description, payload.TargetURL, user.Username)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, status)
}

func (s *Server) apiCurrentUser(w http.ResponseWriter, r *http.Request) {
	user, ok := s.apiUser(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, apiUserPayload(user))
}

func (s *Server) apiRepos(w http.ResponseWriter, r *http.Request) {
	user, ok := s.apiUser(w, r)
	if !ok {
		return
	}
	repos := make([]map[string]any, 0)
	for _, repo := range s.store.List() {
		if s.store.HasRepoRole(user.Username, repo.Owner, repo.Name, "read") {
			repos = append(repos, apiRepoPayload(repo, s.store.RepoRole(user.Username, repo.Owner, repo.Name)))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"repositories": repos})
}

func (s *Server) apiRepo(w http.ResponseWriter, r *http.Request) {
	user, repo, ok := s.apiReadableRepo(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, apiRepoPayload(repo, s.store.RepoRole(user.Username, repo.Owner, repo.Name)))
}

func (s *Server) apiIssues(w http.ResponseWriter, r *http.Request) {
	_, repo, ok := s.apiReadableRepo(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"issues": s.store.Issues(repo.Owner, repo.Name)})
}

func (s *Server) apiCreateIssue(w http.ResponseWriter, r *http.Request) {
	user, repo, ok := s.apiReadableRepo(w, r)
	if !ok {
		return
	}
	var payload struct {
		Title string `json:"title"`
		Body  string `json:"body"`
	}
	if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
			return
		}
	} else {
		if err := r.ParseForm(); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid form"})
			return
		}
		payload.Title = r.FormValue("title")
		payload.Body = r.FormValue("body")
	}
	issue, err := s.store.CreateIssue(repo.Owner, repo.Name, user.Username, payload.Title, payload.Body)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, issue)
}

func (s *Server) apiPulls(w http.ResponseWriter, r *http.Request) {
	_, repo, ok := s.apiReadableRepo(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"pulls": s.store.Pulls(repo.Owner, repo.Name)})
}

func (s *Server) apiRegisterRunner(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		Token  string   `json:"token"`
		Name   string   `json:"name"`
		Labels []string `json:"labels"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	agent, rawAgentToken, err := s.store.RegisterRunner(payload.Token, payload.Name, payload.Labels)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"runner": agent, "runner_token": rawAgentToken})
}

func (s *Server) apiClaimRunnerJob(w http.ResponseWriter, r *http.Request) {
	agent, ok := s.apiRunner(w, r)
	if !ok {
		return
	}
	run, job, repo, ok := s.store.ClaimRunnerJob(agent, 10*time.Minute)
	if !ok {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var steps []ci.Step
	_ = json.Unmarshal([]byte(job.StepsJSON), &steps)
	writeJSON(w, http.StatusOK, map[string]any{
		"job_id":        job.ID,
		"run_number":    run.Number,
		"workflow_name": run.WorkflowName,
		"job_name":      job.Name,
		"owner":         repo.Owner,
		"repo":          repo.Name,
		"repo_path":     repo.DiskPath,
		"ref":           run.Ref,
		"sha":           run.SHA,
		"steps":         steps,
		"secrets":       s.store.WorkflowSecretValues(repo.Owner, repo.Name),
	})
}

func (s *Server) apiHeartbeatRunnerJob(w http.ResponseWriter, r *http.Request) {
	agent, ok := s.apiRunner(w, r)
	if !ok {
		return
	}
	jobID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || jobID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid job id"})
		return
	}
	if err := s.store.TouchRunnerJob(agent, jobID, 10*time.Minute); err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) apiRunnerJobStatus(w http.ResponseWriter, r *http.Request) {
	agent, ok := s.apiRunner(w, r)
	if !ok {
		return
	}
	jobID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || jobID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid job id"})
		return
	}
	job, ok := s.store.RunnerJobStatus(agent, jobID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "job not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": job.Status, "conclusion": job.Conclusion})
}

func (s *Server) apiAppendRunnerJobLog(w http.ResponseWriter, r *http.Request) {
	agent, ok := s.apiRunner(w, r)
	if !ok {
		return
	}
	jobID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || jobID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid job id"})
		return
	}
	if err := s.store.TouchRunnerJob(agent, jobID, 10*time.Minute); err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	var payload struct {
		Chunk string `json:"chunk"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 256*1024)).Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if err := s.store.AppendWorkflowJobLog(jobID, payload.Chunk); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) apiCompleteRunnerJob(w http.ResponseWriter, r *http.Request) {
	agent, ok := s.apiRunner(w, r)
	if !ok {
		return
	}
	jobID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || jobID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid job id"})
		return
	}
	run, job, repo, ok := s.store.WorkflowJobContext(jobID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "job not found"})
		return
	}
	var payload struct {
		Conclusion string `json:"conclusion"`
		Log        string `json:"log"`
		Artifacts  []struct {
			Name          string `json:"name"`
			ContentBase64 string `json:"content_base64"`
		} `json:"artifacts"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	artifacts, err := s.writeRunnerArtifacts(repo, run, job, payload.Artifacts)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := s.store.CompleteRunnerJob(agent, jobID, payload.Conclusion, payload.Log, artifacts); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	state := "success"
	description := "workflow passed"
	if payload.Conclusion != "success" {
		state = "failure"
		description = "workflow failed"
	}
	targetURL := fmt.Sprintf("/r/%s/%s/actions/%d", repo.Owner, repo.Name, run.Number)
	_, _ = s.store.CreateCommitStatus(repo.Owner, repo.Name, run.SHA, run.WorkflowName+"/"+job.Name, state, description, targetURL, repoStatusCreator(repo))
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) apiRunner(w http.ResponseWriter, r *http.Request) (store.RunnerAgent, bool) {
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(strings.ToLower(header), "bearer ") {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "runner token required"})
		return store.RunnerAgent{}, false
	}
	agent, ok := s.store.RunnerByToken(strings.TrimSpace(header[7:]))
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid runner token"})
		return store.RunnerAgent{}, false
	}
	return agent, true
}

func (s *Server) writeRunnerArtifacts(repo store.Repository, run store.WorkflowRun, job store.WorkflowJob, uploads []struct {
	Name          string `json:"name"`
	ContentBase64 string `json:"content_base64"`
}) ([]store.WorkflowArtifact, error) {
	var artifacts []store.WorkflowArtifact
	for _, upload := range uploads {
		name := filepath.ToSlash(filepath.Clean(strings.TrimSpace(upload.Name)))
		name = strings.TrimPrefix(name, "../")
		name = strings.TrimPrefix(name, "/")
		if name == "" || strings.Contains(name, "..") {
			return nil, fmt.Errorf("invalid artifact name %q", upload.Name)
		}
		data, err := base64.StdEncoding.DecodeString(upload.ContentBase64)
		if err != nil {
			return nil, fmt.Errorf("invalid artifact %s: %w", name, err)
		}
		dest := filepath.Join(s.store.DataDir(), "artifacts", repo.Owner, repo.Name, fmt.Sprint(run.Number), fmt.Sprint(job.ID), name)
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(dest, data, 0o644); err != nil {
			return nil, err
		}
		artifacts = append(artifacts, store.WorkflowArtifact{Name: name, DiskPath: dest, SizeBytes: int64(len(data))})
	}
	return artifacts, nil
}

func (s *Server) apiReadableRepo(w http.ResponseWriter, r *http.Request) (store.User, store.Repository, bool) {
	user, ok := s.apiUser(w, r)
	if !ok {
		return store.User{}, store.Repository{}, false
	}
	owner := r.PathValue("owner")
	repoName := r.PathValue("repo")
	repo, exists := s.store.Get(owner, repoName)
	if !exists {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "repository not found"})
		return store.User{}, store.Repository{}, false
	}
	if !s.store.HasRepoRole(user.Username, repo.Owner, repo.Name, "read") {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "repository access required"})
		return store.User{}, store.Repository{}, false
	}
	return user, repo, true
}

func (s *Server) createRepo(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	owner := r.FormValue("owner")
	if owner == "" {
		owner = user.Username
	}
	if !s.store.CanCreateRepo(user.Username, owner) {
		s.error(w, r, http.StatusForbidden, "Cannot create repository", "You do not have admin access to "+owner+".")
		return
	}
	repo, err := s.store.Create(owner, r.FormValue("name"), r.FormValue("description"))
	if err != nil {
		s.error(w, r, http.StatusBadRequest, "Repository was not created", err.Error())
		return
	}
	http.Redirect(w, r, repoURL(repo)+"/", http.StatusSeeOther)
}

func (s *Server) importForm(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	s.render(w, r, "import_repo", map[string]any{
		"Title":       "Import repository",
		"CurrentUser": user,
		"SignedIn":    true,
		"Orgs":        s.store.OrganizationsForUser(user.Username),
	})
}

func (s *Server) importRepo(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	owner := r.FormValue("owner")
	if owner == "" {
		owner = user.Username
	}
	if !s.store.CanCreateRepo(user.Username, owner) {
		s.error(w, r, http.StatusForbidden, "Cannot import repository", "You do not have admin access to "+owner+".")
		return
	}
	repo, err := s.store.ImportGitRepository(owner, r.FormValue("name"), r.FormValue("description"), r.FormValue("remote"))
	if err != nil {
		s.error(w, r, http.StatusBadRequest, "Repository was not imported", err.Error())
		return
	}
	report := s.importGitHubMetadata(r.Context(), repo, user.Username, r.FormValue("remote"))
	s.store.RecordRepoEvent(repo, "import.github", user.Username, map[string]any{"report": report})
	http.Redirect(w, r, repoURL(repo)+"/", http.StatusSeeOther)
}

type githubImportReport struct {
	Labels     int      `json:"labels"`
	Milestones int      `json:"milestones"`
	Issues     int      `json:"issues"`
	Pulls      int      `json:"pulls"`
	Releases   int      `json:"releases"`
	Errors     []string `json:"errors,omitempty"`
}

type githubUser struct {
	Login string `json:"login"`
}

type githubLabel struct {
	Name        string `json:"name"`
	Color       string `json:"color"`
	Description string `json:"description"`
}

type githubMilestone struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	DueOn       string `json:"due_on"`
}

type githubIssue struct {
	Number      int             `json:"number"`
	Title       string          `json:"title"`
	Body        string          `json:"body"`
	State       string          `json:"state"`
	User        githubUser      `json:"user"`
	PullRequest json.RawMessage `json:"pull_request"`
}

type githubPull struct {
	Number int        `json:"number"`
	Title  string     `json:"title"`
	Body   string     `json:"body"`
	State  string     `json:"state"`
	User   githubUser `json:"user"`
	Base   struct {
		Ref string `json:"ref"`
	} `json:"base"`
	Head struct {
		Ref string `json:"ref"`
	} `json:"head"`
}

type githubRelease struct {
	TagName    string     `json:"tag_name"`
	Name       string     `json:"name"`
	Body       string     `json:"body"`
	Draft      bool       `json:"draft"`
	Prerelease bool       `json:"prerelease"`
	Author     githubUser `json:"author"`
}

func (s *Server) importGitHubMetadata(ctx context.Context, repo store.Repository, actor, remote string) githubImportReport {
	report := githubImportReport{}
	ghOwner, ghRepo, ok := parseGitHubRemote(remote)
	if !ok {
		return report
	}
	client := &http.Client{Timeout: 15 * time.Second}
	for _, label := range githubGetAll[githubLabel](ctx, client, fmt.Sprintf("https://api.github.com/repos/%s/%s/labels?per_page=100", ghOwner, ghRepo), &report) {
		if _, err := s.store.CreateLabel(repo.Owner, repo.Name, label.Name, label.Color, label.Description); err != nil {
			report.Errors = append(report.Errors, "label "+label.Name+": "+err.Error())
			continue
		}
		report.Labels++
	}
	for _, milestone := range githubGetAll[githubMilestone](ctx, client, fmt.Sprintf("https://api.github.com/repos/%s/%s/milestones?state=all&per_page=100", ghOwner, ghRepo), &report) {
		due := ""
		if len(milestone.DueOn) >= 10 {
			due = milestone.DueOn[:10]
		}
		if _, err := s.store.CreateMilestone(repo.Owner, repo.Name, milestone.Title, milestone.Description, due); err != nil {
			report.Errors = append(report.Errors, "milestone "+milestone.Title+": "+err.Error())
			continue
		}
		report.Milestones++
	}
	for _, issue := range githubGetAll[githubIssue](ctx, client, fmt.Sprintf("https://api.github.com/repos/%s/%s/issues?state=all&per_page=100", ghOwner, ghRepo), &report) {
		if len(issue.PullRequest) > 0 {
			continue
		}
		body := githubAttribution(issue.User.Login, issue.Body)
		created, err := s.store.CreateIssue(repo.Owner, repo.Name, actor, issue.Title, body)
		if err != nil {
			report.Errors = append(report.Errors, fmt.Sprintf("issue #%d: %s", issue.Number, err.Error()))
			continue
		}
		if issue.State == "closed" {
			_, _ = s.store.SetIssueStatus(repo.Owner, repo.Name, created.ID, store.StatusClosed)
		}
		report.Issues++
	}
	for _, pull := range githubGetAll[githubPull](ctx, client, fmt.Sprintf("https://api.github.com/repos/%s/%s/pulls?state=all&per_page=100", ghOwner, ghRepo), &report) {
		body := githubAttribution(pull.User.Login, pull.Body)
		created, err := s.store.CreatePull(repo.Owner, repo.Name, actor, pull.Title, body, pull.Base.Ref, pull.Head.Ref)
		if err != nil {
			report.Errors = append(report.Errors, fmt.Sprintf("pull #%d: %s", pull.Number, err.Error()))
			continue
		}
		if pull.State == "closed" {
			_, _ = s.store.MarkPullMerged(repo.Owner, repo.Name, created.ID, "fast_forward", actor)
		}
		report.Pulls++
	}
	for _, release := range githubGetAll[githubRelease](ctx, client, fmt.Sprintf("https://api.github.com/repos/%s/%s/releases?per_page=100", ghOwner, ghRepo), &report) {
		title := release.Name
		if title == "" {
			title = release.TagName
		}
		if _, err := s.store.CreateRelease(repo.Owner, repo.Name, actor, release.TagName, title, githubAttribution(release.Author.Login, release.Body), release.Draft, release.Prerelease); err != nil {
			report.Errors = append(report.Errors, "release "+release.TagName+": "+err.Error())
			continue
		}
		report.Releases++
	}
	return report
}

func githubGetAll[T any](ctx context.Context, client *http.Client, firstURL string, report *githubImportReport) []T {
	var all []T
	for nextURL := firstURL; nextURL != ""; {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, nextURL, nil)
		if err != nil {
			report.Errors = append(report.Errors, err.Error())
			return all
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		if token := strings.TrimSpace(os.Getenv("GITHUB_TOKEN")); token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := client.Do(req)
		if err != nil {
			report.Errors = append(report.Errors, err.Error())
			return all
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			report.Errors = append(report.Errors, fmt.Sprintf("github import %s returned %s", nextURL, resp.Status))
			_ = resp.Body.Close()
			return all
		}
		var page []T
		if err := json.NewDecoder(resp.Body).Decode(&page); err != nil {
			report.Errors = append(report.Errors, err.Error())
			_ = resp.Body.Close()
			return all
		}
		link := resp.Header.Get("Link")
		_ = resp.Body.Close()
		all = append(all, page...)
		nextURL = githubNextLink(link)
	}
	return all
}

func parseGitHubRemote(remote string) (string, string, bool) {
	remote = strings.TrimSuffix(strings.TrimSpace(remote), ".git")
	if strings.HasPrefix(remote, "git@github.com:") {
		parts := strings.Split(strings.TrimPrefix(remote, "git@github.com:"), "/")
		return githubParts(parts)
	}
	parsed, err := url.Parse(remote)
	if err != nil || !strings.EqualFold(parsed.Host, "github.com") {
		return "", "", false
	}
	return githubParts(strings.Split(strings.Trim(parsed.Path, "/"), "/"))
}

func githubParts(parts []string) (string, string, bool) {
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func githubNextLink(link string) string {
	for _, part := range strings.Split(link, ",") {
		section := strings.Split(part, ";")
		if len(section) < 2 || !strings.Contains(section[1], `rel="next"`) {
			continue
		}
		return strings.Trim(strings.TrimSpace(section[0]), "<>")
	}
	return ""
}

func githubAttribution(author, body string) string {
	body = strings.TrimSpace(body)
	if author == "" {
		return body
	}
	if body == "" {
		return "Imported from GitHub author @" + author + "."
	}
	return "Imported from GitHub author @" + author + ".\n\n" + body
}

func (s *Server) repoRoute(w http.ResponseWriter, r *http.Request) {
	currentUser, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	owner, name, action, ok := parseRepoRoute(r.URL.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}

	repo, exists := s.store.Get(owner, name)
	if !exists {
		s.repoNotFound(w, r)
		return
	}
	if !s.store.HasRepoRole(currentUser.Username, repo.Owner, repo.Name, "read") {
		s.repoNotFound(w, r)
		return
	}

	switch action {
	case "", "/":
		s.repoOverview(w, r, repo)
	case "/tree":
		s.repoTree(w, r, repo)
	case "/blob":
		s.repoBlob(w, r, repo)
	case "/commits":
		s.repoCommits(w, r, repo)
	case "/commit":
		s.repoCommit(w, r, repo)
	case "/issues":
		if r.Method == http.MethodPost {
			s.createIssue(w, r, repo, currentUser)
		} else {
			s.repoIssues(w, r, repo)
		}
	case "/pulls":
		if r.Method == http.MethodPost {
			s.createPull(w, r, repo, currentUser)
		} else {
			s.repoPulls(w, r, repo)
		}
	case "/releases":
		if r.Method == http.MethodPost {
			s.createRelease(w, r, repo, currentUser)
		} else {
			s.repoReleases(w, r, repo)
		}
	case "/actions":
		s.repoActions(w, r, repo)
	case "/settings/hooks":
		if !s.store.HasRepoRole(currentUser.Username, repo.Owner, repo.Name, "admin") {
			s.error(w, r, http.StatusForbidden, "Admin access required", "You need repository admin access.")
			return
		}
		if r.Method == http.MethodPost {
			s.createWebhook(w, r, repo)
		} else {
			s.repoHooks(w, r, repo)
		}
	case "/settings/secrets":
		if !s.store.HasRepoRole(currentUser.Username, repo.Owner, repo.Name, "admin") {
			s.error(w, r, http.StatusForbidden, "Admin access required", "You need repository admin access.")
			return
		}
		if r.Method == http.MethodPost {
			s.saveWorkflowSecret(w, r, repo)
		} else {
			s.repoSecrets(w, r, repo)
		}
	case "/settings/runners":
		if !s.store.HasRepoRole(currentUser.Username, repo.Owner, repo.Name, "admin") {
			s.error(w, r, http.StatusForbidden, "Admin access required", "You need repository admin access.")
			return
		}
		if r.Method == http.MethodPost {
			s.createRunnerToken(w, r, repo)
		} else {
			s.repoRunners(w, r, repo)
		}
	case "/settings/collaborators":
		if !s.store.HasRepoRole(currentUser.Username, repo.Owner, repo.Name, "admin") {
			s.error(w, r, http.StatusForbidden, "Admin access required", "You need repository admin access.")
			return
		}
		if r.Method == http.MethodPost {
			s.addRepoCollaborator(w, r, repo, currentUser)
		} else {
			s.repoCollaborators(w, r, repo, currentUser)
		}
	case "/settings/rules":
		if !s.store.HasRepoRole(currentUser.Username, repo.Owner, repo.Name, "admin") {
			s.error(w, r, http.StatusForbidden, "Admin access required", "You need repository admin access.")
			return
		}
		if r.Method == http.MethodPost {
			s.saveBranchProtection(w, r, repo)
		} else {
			s.repoRules(w, r, repo)
		}
	case "/settings/labels":
		if !s.store.HasRepoRole(currentUser.Username, repo.Owner, repo.Name, "write") {
			s.error(w, r, http.StatusForbidden, "Write access required", "You need repository write access.")
			return
		}
		if r.Method == http.MethodPost {
			s.createLabel(w, r, repo)
		} else {
			s.repoLabels(w, r, repo)
		}
	case "/settings/milestones":
		if !s.store.HasRepoRole(currentUser.Username, repo.Owner, repo.Name, "write") {
			s.error(w, r, http.StatusForbidden, "Write access required", "You need repository write access.")
			return
		}
		if r.Method == http.MethodPost {
			s.createMilestone(w, r, repo)
		} else {
			s.repoMilestones(w, r, repo)
		}
	case "/watch":
		if r.Method == http.MethodPost {
			s.watchRepo(w, r, repo, currentUser)
		} else {
			http.NotFound(w, r)
		}
	default:
		if strings.HasPrefix(action, "/issues/") {
			s.issueRoute(w, r, repo, currentUser, strings.TrimPrefix(action, "/issues/"))
			return
		}
		if strings.HasPrefix(action, "/pulls/") {
			s.pullRoute(w, r, repo, currentUser, strings.TrimPrefix(action, "/pulls/"))
			return
		}
		if strings.HasPrefix(action, "/actions/") {
			s.workflowRunDetail(w, r, repo, strings.TrimPrefix(action, "/actions/"))
			return
		}
		http.NotFound(w, r)
	}
}

func (s *Server) repoOverview(w http.ResponseWriter, r *http.Request, repo store.Repository) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	repoPath, _ := s.store.Path(repo.Owner, repo.Name)
	empty := gitrepo.IsEmpty(ctx, repoPath)
	ref := gitrepo.DefaultBranch(ctx, repoPath)

	var commits []gitrepo.Commit
	var entries []gitrepo.TreeEntry
	var readme gitrepo.FileContent
	var hasReadme bool
	var branches []gitrepo.Branch
	var lastUpdated string
	if !empty {
		commits, _ = gitrepo.Commits(ctx, repoPath, ref, 6)
		entries, _ = gitrepo.Tree(ctx, repoPath, ref, "")
		readme, hasReadme = gitrepo.Readme(ctx, repoPath, ref)
		branches, _ = gitrepo.Branches(ctx, repoPath)
		lastUpdated = gitrepo.LastUpdated(ctx, repoPath, ref)
	}

	s.render(w, r, "repo", map[string]any{
		"Title":       repo.FullName(),
		"Repo":        repo,
		"RepoURL":     repoURL(repo),
		"Tab":         "code",
		"CloneURL":    "ssh://git@" + s.config.SSHAddr + "/" + repo.FullName() + ".git",
		"HTTPGitURL":  "http://" + s.config.HTTPAddr + "/git/" + repo.FullName() + ".git",
		"Empty":       empty,
		"Ref":         ref,
		"Branches":    branches,
		"Commits":     commits,
		"Entries":     entries,
		"Readme":      readme,
		"HasReadme":   hasReadme,
		"LastUpdated": lastUpdated,
		"Watching":    s.store.IsWatching(currentUsername(r, s.store), repo.Owner, repo.Name),
		"IssueCount":  len(s.store.Issues(repo.Owner, repo.Name)),
		"PullCount":   len(s.store.Pulls(repo.Owner, repo.Name)),
	})
}

func (s *Server) repoTree(w http.ResponseWriter, r *http.Request, repo store.Repository) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	repoPath, _ := s.store.Path(repo.Owner, repo.Name)
	ref := queryOr(r, "ref", gitrepo.DefaultBranch(ctx, repoPath))
	dir := cleanGitPath(r.URL.Query().Get("path"))
	entries, err := gitrepo.Tree(ctx, repoPath, ref, dir)
	if err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not load tree", err.Error())
		return
	}

	s.render(w, r, "tree", map[string]any{
		"Title":   repo.FullName() + " tree",
		"Repo":    repo,
		"RepoURL": repoURL(repo),
		"Tab":     "tree",
		"Ref":     ref,
		"Dir":     dir,
		"Parent":  parentPath(dir),
		"Entries": entries,
	})
}

func (s *Server) repoBlob(w http.ResponseWriter, r *http.Request, repo store.Repository) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	repoPath, _ := s.store.Path(repo.Owner, repo.Name)
	ref := queryOr(r, "ref", gitrepo.DefaultBranch(ctx, repoPath))
	filePath := cleanGitPath(r.URL.Query().Get("path"))
	content, err := gitrepo.Blob(ctx, repoPath, ref, filePath)
	if err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not load file", err.Error())
		return
	}

	s.render(w, r, "blob", map[string]any{
		"Title":   path.Base(filePath),
		"Repo":    repo,
		"RepoURL": repoURL(repo),
		"Tab":     "tree",
		"Ref":     ref,
		"File":    content,
		"Parent":  parentPath(filePath),
	})
}

func (s *Server) repoCommits(w http.ResponseWriter, r *http.Request, repo store.Repository) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	repoPath, _ := s.store.Path(repo.Owner, repo.Name)
	ref := queryOr(r, "ref", gitrepo.DefaultBranch(ctx, repoPath))
	commits, err := gitrepo.Commits(ctx, repoPath, ref, 50)
	if err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not load commits", err.Error())
		return
	}

	s.render(w, r, "commits", map[string]any{
		"Title":   repo.FullName() + " commits",
		"Repo":    repo,
		"RepoURL": repoURL(repo),
		"Tab":     "commits",
		"Ref":     ref,
		"Commits": commits,
	})
}

func (s *Server) repoCommit(w http.ResponseWriter, r *http.Request, repo store.Repository) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	hash := strings.TrimSpace(r.URL.Query().Get("sha"))
	if hash == "" {
		s.error(w, r, http.StatusBadRequest, "Missing commit", "A commit sha is required.")
		return
	}
	repoPath, _ := s.store.Path(repo.Owner, repo.Name)
	patch, err := gitrepo.CommitPatch(ctx, repoPath, hash)
	if err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not load commit", err.Error())
		return
	}

	s.render(w, r, "commit", map[string]any{
		"Title":   repo.FullName() + " commit",
		"Repo":    repo,
		"RepoURL": repoURL(repo),
		"Hash":    hash,
		"Patch":   patch,
	})
}

func (s *Server) repoIssues(w http.ResponseWriter, r *http.Request, repo store.Repository) {
	s.render(w, r, "issues", map[string]any{
		"Title":      repo.FullName() + " issues",
		"Repo":       repo,
		"RepoURL":    repoURL(repo),
		"Tab":        "issues",
		"Ref":        defaultRepoRef(r.Context(), s.store, repo),
		"Issues":     s.store.Issues(repo.Owner, repo.Name),
		"IssueCount": len(s.store.Issues(repo.Owner, repo.Name)),
		"PullCount":  len(s.store.Pulls(repo.Owner, repo.Name)),
	})
}

func (s *Server) createIssue(w http.ResponseWriter, r *http.Request, repo store.Repository, user store.User) {
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	issue, err := s.store.CreateIssue(repo.Owner, repo.Name, user.Username, r.FormValue("title"), r.FormValue("body"))
	if err != nil {
		s.error(w, r, http.StatusBadRequest, "Issue was not created", err.Error())
		return
	}
	s.emitRepoEvent(r.Context(), repo, "issue.opened", user.Username, map[string]any{"issue": issue})
	s.emailRepoOwner(r.Context(), repo, "New issue in "+repo.FullName(), fmt.Sprintf("%s opened issue #%d: %s\n\n%s", user.Username, issue.ID, issue.Title, s.emailer.URL(repoURL(repo)+"/issues/"+strconv.Itoa(issue.ID))))
	http.Redirect(w, r, repoURL(repo)+"/issues/"+strconv.Itoa(issue.ID), http.StatusSeeOther)
}

func (s *Server) issueRoute(w http.ResponseWriter, r *http.Request, repo store.Repository, user store.User, tail string) {
	id, suffix, ok := parseIDTail(tail)
	if !ok {
		http.NotFound(w, r)
		return
	}
	switch {
	case suffix == "" && r.Method == http.MethodGet:
		s.issueDetail(w, r, repo, id)
	case suffix == "/comments" && r.Method == http.MethodPost:
		s.addIssueComment(w, r, repo, user, id)
	case suffix == "/status" && r.Method == http.MethodPost:
		s.setIssueStatus(w, r, repo, user, id)
	case suffix == "/metadata" && r.Method == http.MethodPost:
		s.setIssueMetadata(w, r, repo, user, id)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) issueDetail(w http.ResponseWriter, r *http.Request, repo store.Repository, id int) {
	issue, ok := s.store.Issue(repo.Owner, repo.Name, id)
	if !ok {
		s.error(w, r, http.StatusNotFound, "Issue not found", "That issue does not exist.")
		return
	}
	s.render(w, r, "issue", map[string]any{
		"Title":      fmt.Sprintf("%s issue #%d", repo.FullName(), issue.ID),
		"Repo":       repo,
		"RepoURL":    repoURL(repo),
		"Tab":        "issues",
		"Ref":        defaultRepoRef(r.Context(), s.store, repo),
		"Issue":      issue,
		"Labels":     s.store.Labels(repo.Owner, repo.Name),
		"Milestones": s.store.Milestones(repo.Owner, repo.Name),
		"IssueCount": len(s.store.Issues(repo.Owner, repo.Name)),
		"PullCount":  len(s.store.Pulls(repo.Owner, repo.Name)),
	})
}

func (s *Server) addIssueComment(w http.ResponseWriter, r *http.Request, repo store.Repository, user store.User, id int) {
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	issue, err := s.store.AddIssueComment(repo.Owner, repo.Name, id, user.Username, r.FormValue("body"))
	if err != nil {
		s.error(w, r, http.StatusBadRequest, "Comment was not added", err.Error())
		return
	}
	s.emitRepoEvent(r.Context(), repo, "issue.commented", user.Username, map[string]any{"issue": issue})
	s.notifyMentions(repo, "mention", user.Username, r.FormValue("body"), fmt.Sprintf("%s mentioned you on issue #%d", user.Username, id), repoURL(repo)+"/issues/"+strconv.Itoa(id))
	http.Redirect(w, r, repoURL(repo)+"/issues/"+strconv.Itoa(id), http.StatusSeeOther)
}

func (s *Server) setIssueStatus(w http.ResponseWriter, r *http.Request, repo store.Repository, user store.User, id int) {
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	issue, err := s.store.SetIssueStatus(repo.Owner, repo.Name, id, r.FormValue("status"))
	if err != nil {
		s.error(w, r, http.StatusBadRequest, "Issue was not updated", err.Error())
		return
	}
	s.emitRepoEvent(r.Context(), repo, "issue."+issue.Status, user.Username, map[string]any{"issue": issue})
	http.Redirect(w, r, repoURL(repo)+"/issues/"+strconv.Itoa(id), http.StatusSeeOther)
}

func (s *Server) setIssueMetadata(w http.ResponseWriter, r *http.Request, repo store.Repository, user store.User, id int) {
	if !s.store.HasRepoRole(user.Username, repo.Owner, repo.Name, "write") {
		s.error(w, r, http.StatusForbidden, "Write access required", "You need repository write access.")
		return
	}
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	issue, err := s.store.SetIssueMetadata(repo.Owner, repo.Name, id, r.FormValue("labels"), r.FormValue("assignees"), r.FormValue("milestone"))
	if err != nil {
		s.error(w, r, http.StatusBadRequest, "Issue metadata was not updated", err.Error())
		return
	}
	s.emitRepoEvent(r.Context(), repo, "issue.metadata_updated", user.Username, map[string]any{"issue": issue})
	for _, assignee := range issue.Assignees {
		s.store.NotifyUser(assignee, repo, "issue.assigned", user.Username, fmt.Sprintf("Assigned to issue #%d: %s", issue.ID, issue.Title), repoURL(repo)+"/issues/"+strconv.Itoa(id))
	}
	http.Redirect(w, r, repoURL(repo)+"/issues/"+strconv.Itoa(id), http.StatusSeeOther)
}

func (s *Server) repoPulls(w http.ResponseWriter, r *http.Request, repo store.Repository) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	repoPath, _ := s.store.Path(repo.Owner, repo.Name)
	branches, _ := gitrepo.Branches(ctx, repoPath)
	s.render(w, r, "pulls", map[string]any{
		"Title":      repo.FullName() + " pull requests",
		"Repo":       repo,
		"RepoURL":    repoURL(repo),
		"Tab":        "pulls",
		"Ref":        gitrepo.DefaultBranch(ctx, repoPath),
		"Pulls":      s.store.Pulls(repo.Owner, repo.Name),
		"Branches":   branches,
		"IssueCount": len(s.store.Issues(repo.Owner, repo.Name)),
		"PullCount":  len(s.store.Pulls(repo.Owner, repo.Name)),
	})
}

func (s *Server) createPull(w http.ResponseWriter, r *http.Request, repo store.Repository, user store.User) {
	if !s.store.HasRepoRole(user.Username, repo.Owner, repo.Name, "write") {
		s.error(w, r, http.StatusForbidden, "Write access required", "You need repository write access to open pull requests.")
		return
	}
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	repoPath, _ := s.store.Path(repo.Owner, repo.Name)
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if _, err := gitrepo.CompareRefs(ctx, repoPath, r.FormValue("base"), r.FormValue("head")); err != nil {
		s.error(w, r, http.StatusBadRequest, "Branches could not be compared", err.Error())
		return
	}
	pr, err := s.store.CreatePull(repo.Owner, repo.Name, user.Username, r.FormValue("title"), r.FormValue("body"), r.FormValue("base"), r.FormValue("head"))
	if err != nil {
		s.error(w, r, http.StatusBadRequest, "Pull request was not created", err.Error())
		return
	}
	s.emitRepoEvent(r.Context(), repo, "pull_request.opened", user.Username, map[string]any{"pull_request": pr})
	for _, reviewer := range splitFormCSV(r.FormValue("reviewers")) {
		s.store.NotifyUser(reviewer, repo, "pull_request.review_requested", user.Username, fmt.Sprintf("Review requested on PR #%d: %s", pr.ID, pr.Title), repoURL(repo)+"/pulls/"+strconv.Itoa(pr.ID))
	}
	s.notifyMentions(repo, "mention", user.Username, r.FormValue("body"), fmt.Sprintf("%s mentioned you on PR #%d", user.Username, pr.ID), repoURL(repo)+"/pulls/"+strconv.Itoa(pr.ID))
	s.emailRepoOwner(r.Context(), repo, "New pull request in "+repo.FullName(), fmt.Sprintf("%s opened PR #%d: %s\n\n%s", user.Username, pr.ID, pr.Title, s.emailer.URL(repoURL(repo)+"/pulls/"+strconv.Itoa(pr.ID))))
	http.Redirect(w, r, repoURL(repo)+"/pulls/"+strconv.Itoa(pr.ID), http.StatusSeeOther)
}

func (s *Server) repoReleases(w http.ResponseWriter, r *http.Request, repo store.Repository) {
	s.render(w, r, "releases", map[string]any{
		"Title":      repo.FullName() + " releases",
		"Repo":       repo,
		"RepoURL":    repoURL(repo),
		"Tab":        "releases",
		"Ref":        defaultRepoRef(r.Context(), s.store, repo),
		"Releases":   s.store.Releases(repo.Owner, repo.Name),
		"IssueCount": len(s.store.Issues(repo.Owner, repo.Name)),
		"PullCount":  len(s.store.Pulls(repo.Owner, repo.Name)),
	})
}

func (s *Server) repoActions(w http.ResponseWriter, r *http.Request, repo store.Repository) {
	if r.Method == http.MethodPost {
		s.dispatchWorkflow(w, r, repo)
		return
	}
	ref := defaultRepoRef(r.Context(), s.store, repo)
	s.render(w, r, "actions", map[string]any{
		"Title":         repo.FullName() + " actions",
		"Repo":          repo,
		"RepoURL":       repoURL(repo),
		"Tab":           "actions",
		"Ref":           ref,
		"WorkflowFiles": workflowFilesForRef(r.Context(), s.store, repo, ref),
		"Runs":          s.store.WorkflowRuns(repo.Owner, repo.Name),
		"IssueCount":    len(s.store.Issues(repo.Owner, repo.Name)),
		"PullCount":     len(s.store.Pulls(repo.Owner, repo.Name)),
	})
}

func (s *Server) dispatchWorkflow(w http.ResponseWriter, r *http.Request, repo store.Repository) {
	user, ok := s.requireUser(w, r)
	if !ok {
		return
	}
	if !s.store.HasRepoRole(user.Username, repo.Owner, repo.Name, "write") {
		s.error(w, r, http.StatusForbidden, "Write access required", "You need repository write access to run workflows.")
		return
	}
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	workflowPath := strings.TrimSpace(r.FormValue("workflow_path"))
	if workflowPath == "" {
		s.error(w, r, http.StatusBadRequest, "Workflow was not run", "Choose a workflow file.")
		return
	}
	ref := strings.TrimSpace(r.FormValue("ref"))
	if ref == "" {
		ref = defaultRepoRef(r.Context(), s.store, repo)
	}
	repoPath, err := s.store.Path(repo.Owner, repo.Name)
	if err != nil {
		s.error(w, r, http.StatusBadRequest, "Workflow was not run", err.Error())
		return
	}
	sha, err := gitrepo.RevParse(r.Context(), repoPath, ref)
	if err != nil {
		s.error(w, r, http.StatusBadRequest, "Workflow was not run", err.Error())
		return
	}
	if err := ci.RunWorkflowFile(r.Context(), s.store, repo, user.Username, ref, sha, workflowPath); err != nil {
		s.error(w, r, http.StatusBadRequest, "Workflow was not run", err.Error())
		return
	}
	http.Redirect(w, r, repoURL(repo)+"/actions", http.StatusSeeOther)
}

func workflowFilesForRef(ctx context.Context, repoStore *store.Store, repo store.Repository, ref string) []string {
	if ref == "" {
		return nil
	}
	repoPath, err := repoStore.Path(repo.Owner, repo.Name)
	if err != nil || gitrepo.IsEmpty(ctx, repoPath) {
		return nil
	}
	files, err := gitrepo.ListFiles(ctx, repoPath, ref, ".gittavern/workflows", ".github/workflows")
	if err != nil {
		return nil
	}
	var workflows []string
	for _, file := range files {
		if strings.HasSuffix(file, ".yml") || strings.HasSuffix(file, ".yaml") {
			workflows = append(workflows, file)
		}
	}
	return workflows
}

func (s *Server) workflowRunDetail(w http.ResponseWriter, r *http.Request, repo store.Repository, tail string) {
	number, suffix, ok := parseIDTail(tail)
	if !ok {
		http.NotFound(w, r)
		return
	}
	run, ok := s.store.WorkflowRun(repo.Owner, repo.Name, number)
	if !ok {
		s.error(w, r, http.StatusNotFound, "Workflow run not found", "That workflow run does not exist.")
		return
	}
	if suffix == "/rerun" && r.Method == http.MethodPost {
		actor := currentUsername(r, s.store)
		go func() {
			_ = ci.RunRef(context.Background(), s.store, repo, actor, run.Ref, run.SHA)
		}()
		http.Redirect(w, r, repoURL(repo)+"/actions", http.StatusSeeOther)
		return
	}
	if suffix == "/cancel" && r.Method == http.MethodPost {
		cancelled, err := s.store.CancelWorkflowRun(repo.Owner, repo.Name, number)
		if err != nil {
			s.error(w, r, http.StatusBadRequest, "Workflow run was not cancelled", err.Error())
			return
		}
		for _, job := range cancelled.Jobs {
			_, _ = s.store.CreateCommitStatus(repo.Owner, repo.Name, cancelled.SHA, cancelled.WorkflowName+"/"+job.Name, "error", "workflow cancelled", repoURL(repo)+"/actions/"+strconv.Itoa(cancelled.Number), currentUsername(r, s.store))
		}
		http.Redirect(w, r, repoURL(repo)+"/actions/"+strconv.Itoa(number), http.StatusSeeOther)
		return
	}
	if strings.HasPrefix(suffix, "/artifacts/") && r.Method == http.MethodGet {
		artifactID, err := strconv.ParseInt(strings.TrimPrefix(suffix, "/artifacts/"), 10, 64)
		if err != nil || artifactID <= 0 {
			http.NotFound(w, r)
			return
		}
		artifact, ok := s.store.WorkflowArtifact(run.ID, artifactID)
		if !ok {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, artifact.DiskPath)
		return
	}
	if suffix != "" || r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	s.render(w, r, "action", map[string]any{
		"Title":      fmt.Sprintf("%s action #%d", repo.FullName(), run.Number),
		"Repo":       repo,
		"RepoURL":    repoURL(repo),
		"Tab":        "actions",
		"Ref":        defaultRepoRef(r.Context(), s.store, repo),
		"Run":        run,
		"Artifacts":  s.store.WorkflowArtifacts(run.ID),
		"IssueCount": len(s.store.Issues(repo.Owner, repo.Name)),
		"PullCount":  len(s.store.Pulls(repo.Owner, repo.Name)),
	})
}

func (s *Server) createRelease(w http.ResponseWriter, r *http.Request, repo store.Repository, user store.User) {
	if !s.store.HasRepoRole(user.Username, repo.Owner, repo.Name, "write") {
		s.error(w, r, http.StatusForbidden, "Write access required", "You need repository write access to create releases.")
		return
	}
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	release, err := s.store.CreateRelease(repo.Owner, repo.Name, user.Username, r.FormValue("tag"), r.FormValue("title"), r.FormValue("notes"), r.FormValue("draft") == "on", r.FormValue("prerelease") == "on")
	if err != nil {
		s.error(w, r, http.StatusBadRequest, "Release was not created", err.Error())
		return
	}
	s.emitRepoEvent(r.Context(), repo, "release.created", user.Username, map[string]any{"release": release})
	http.Redirect(w, r, repoURL(repo)+"/releases", http.StatusSeeOther)
}

func (s *Server) pullRoute(w http.ResponseWriter, r *http.Request, repo store.Repository, user store.User, tail string) {
	id, suffix, ok := parseIDTail(tail)
	if !ok {
		http.NotFound(w, r)
		return
	}
	switch {
	case suffix == "" && r.Method == http.MethodGet:
		s.pullDetail(w, r, repo, id)
	case suffix == "/comments" && r.Method == http.MethodPost:
		s.addPullComment(w, r, repo, user, id)
	case suffix == "/reviews" && r.Method == http.MethodPost:
		s.addPullReview(w, r, repo, user, id)
	case suffix == "/inline-comments" && r.Method == http.MethodPost:
		s.addPullInlineComment(w, r, repo, user, id)
	case suffix == "/merge" && r.Method == http.MethodPost:
		s.mergePull(w, r, repo, user, id)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) pullDetail(w http.ResponseWriter, r *http.Request, repo store.Repository, id int) {
	pr, ok := s.store.Pull(repo.Owner, repo.Name, id)
	if !ok {
		s.error(w, r, http.StatusNotFound, "Pull request not found", "That pull request does not exist.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	repoPath, _ := s.store.Path(repo.Owner, repo.Name)
	compare, err := gitrepo.CompareRefs(ctx, repoPath, pr.Base, pr.Head)
	if err != nil {
		s.error(w, r, http.StatusBadRequest, "Pull request could not be compared", err.Error())
		return
	}
	canMergeCleanly := gitrepo.CanMergeCleanly(ctx, repoPath, pr.Base, pr.Head)
	s.render(w, r, "pull", map[string]any{
		"Title":           fmt.Sprintf("%s pull #%d", repo.FullName(), pr.ID),
		"Repo":            repo,
		"RepoURL":         repoURL(repo),
		"Tab":             "pulls",
		"Ref":             pr.Base,
		"Pull":            pr,
		"Compare":         compare,
		"CanMergeCleanly": canMergeCleanly,
		"MergeCheck":      s.store.MergeCheckForCommit(repo.Owner, repo.Name, id, compare.HeadHash),
		"IssueCount":      len(s.store.Issues(repo.Owner, repo.Name)),
		"PullCount":       len(s.store.Pulls(repo.Owner, repo.Name)),
	})
}

func (s *Server) addPullComment(w http.ResponseWriter, r *http.Request, repo store.Repository, user store.User, id int) {
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	pr, err := s.store.AddPullComment(repo.Owner, repo.Name, id, user.Username, r.FormValue("body"))
	if err != nil {
		s.error(w, r, http.StatusBadRequest, "Comment was not added", err.Error())
		return
	}
	s.emitRepoEvent(r.Context(), repo, "pull_request.commented", user.Username, map[string]any{"pull_request": pr})
	s.notifyMentions(repo, "mention", user.Username, r.FormValue("body"), fmt.Sprintf("%s mentioned you on PR #%d", user.Username, id), repoURL(repo)+"/pulls/"+strconv.Itoa(id))
	http.Redirect(w, r, repoURL(repo)+"/pulls/"+strconv.Itoa(id), http.StatusSeeOther)
}

func (s *Server) addPullReview(w http.ResponseWriter, r *http.Request, repo store.Repository, user store.User, id int) {
	if !s.store.HasRepoRole(user.Username, repo.Owner, repo.Name, "write") {
		s.error(w, r, http.StatusForbidden, "Write access required", "You need repository write access to review pull requests.")
		return
	}
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	review, err := s.store.AddPullReview(repo.Owner, repo.Name, id, user.Username, r.FormValue("state"), r.FormValue("body"), r.FormValue("commit_sha"))
	if err != nil {
		s.error(w, r, http.StatusBadRequest, "Review was not submitted", err.Error())
		return
	}
	s.emitRepoEvent(r.Context(), repo, "pull_request.reviewed", user.Username, map[string]any{"review": review})
	s.notifyMentions(repo, "mention", user.Username, r.FormValue("body"), fmt.Sprintf("%s mentioned you in a review on PR #%d", user.Username, id), repoURL(repo)+"/pulls/"+strconv.Itoa(id))
	http.Redirect(w, r, repoURL(repo)+"/pulls/"+strconv.Itoa(id), http.StatusSeeOther)
}

func (s *Server) addPullInlineComment(w http.ResponseWriter, r *http.Request, repo store.Repository, user store.User, id int) {
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	line, _ := strconv.Atoi(strings.TrimSpace(r.FormValue("line")))
	comment, err := s.store.AddPullInlineComment(repo.Owner, repo.Name, id, user.Username, r.FormValue("commit_sha"), r.FormValue("path"), line, r.FormValue("side"), r.FormValue("body"))
	if err != nil {
		s.error(w, r, http.StatusBadRequest, "Inline comment was not added", err.Error())
		return
	}
	s.emitRepoEvent(r.Context(), repo, "pull_request.inline_commented", user.Username, map[string]any{"inline_comment": comment})
	s.notifyMentions(repo, "mention", user.Username, r.FormValue("body"), fmt.Sprintf("%s mentioned you inline on PR #%d", user.Username, id), repoURL(repo)+"/pulls/"+strconv.Itoa(id))
	http.Redirect(w, r, repoURL(repo)+"/pulls/"+strconv.Itoa(id), http.StatusSeeOther)
}

func (s *Server) mergePull(w http.ResponseWriter, r *http.Request, repo store.Repository, user store.User, id int) {
	if !s.store.HasRepoRole(user.Username, repo.Owner, repo.Name, "write") {
		s.error(w, r, http.StatusForbidden, "Write access required", "You need repository write access to merge pull requests.")
		return
	}
	pr, ok := s.store.Pull(repo.Owner, repo.Name, id)
	if !ok {
		s.error(w, r, http.StatusNotFound, "Pull request not found", "That pull request does not exist.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	repoPath, _ := s.store.Path(repo.Owner, repo.Name)
	compare, err := gitrepo.CompareRefs(ctx, repoPath, pr.Base, pr.Head)
	if err != nil {
		s.error(w, r, http.StatusBadRequest, "Pull request could not be compared", err.Error())
		return
	}
	check := s.store.MergeCheckForCommit(repo.Owner, repo.Name, id, compare.HeadHash)
	if !check.Allowed {
		s.error(w, r, http.StatusConflict, "Pull request is blocked", strings.Join(check.Reasons, ", "))
		return
	}
	method := strings.TrimSpace(r.FormValue("method"))
	if method == "" {
		method = "fast_forward"
	}
	if method != "fast_forward" && !gitrepo.CanMergeCleanly(ctx, repoPath, pr.Base, pr.Head) {
		s.error(w, r, http.StatusConflict, "Pull request has conflicts", "Resolve conflicts before using "+method+" merge.")
		return
	}
	var mergeErr error
	switch method {
	case "fast_forward":
		mergeErr = gitrepo.FastForward(ctx, repoPath, pr.Base, pr.Head)
	case "squash":
		mergeErr = gitrepo.SquashMerge(ctx, repoPath, pr.Base, pr.Head, pr.Title, pr.Body, user.Username, user.Email)
	case "rebase":
		mergeErr = gitrepo.RebaseMerge(ctx, repoPath, pr.Base, pr.Head)
	default:
		s.error(w, r, http.StatusBadRequest, "Unknown merge method", "Choose fast-forward, squash, or rebase.")
		return
	}
	if mergeErr != nil {
		s.error(w, r, http.StatusConflict, "Pull request cannot be merged", mergeErr.Error())
		return
	}
	merged, err := s.store.MarkPullMerged(repo.Owner, repo.Name, id, method, user.Username)
	if err != nil {
		s.error(w, r, http.StatusBadRequest, "Pull request was not updated", err.Error())
		return
	}
	s.emitRepoEvent(r.Context(), repo, "pull_request.merged", user.Username, map[string]any{"pull_request": merged})
	s.emailRepoOwner(r.Context(), repo, "Pull request merged in "+repo.FullName(), fmt.Sprintf("%s merged PR #%d: %s\n\n%s", user.Username, merged.ID, merged.Title, s.emailer.URL(repoURL(repo)+"/pulls/"+strconv.Itoa(merged.ID))))
	http.Redirect(w, r, repoURL(repo)+"/pulls/"+strconv.Itoa(id), http.StatusSeeOther)
}

func (s *Server) repoHooks(w http.ResponseWriter, r *http.Request, repo store.Repository) {
	s.render(w, r, "hooks", map[string]any{
		"Title":      repo.FullName() + " webhooks",
		"Repo":       repo,
		"RepoURL":    repoURL(repo),
		"Tab":        "hooks",
		"Ref":        defaultRepoRef(r.Context(), s.store, repo),
		"Hooks":      s.store.Webhooks(repo.Owner, repo.Name),
		"Outbox":     s.store.Outbox(),
		"IssueCount": len(s.store.Issues(repo.Owner, repo.Name)),
		"PullCount":  len(s.store.Pulls(repo.Owner, repo.Name)),
	})
}

func (s *Server) repoSecrets(w http.ResponseWriter, r *http.Request, repo store.Repository) {
	s.render(w, r, "secrets", map[string]any{
		"Title":      repo.FullName() + " secrets",
		"Repo":       repo,
		"RepoURL":    repoURL(repo),
		"Tab":        "secrets",
		"Ref":        defaultRepoRef(r.Context(), s.store, repo),
		"Secrets":    s.store.WorkflowSecrets(repo.Owner, repo.Name),
		"IssueCount": len(s.store.Issues(repo.Owner, repo.Name)),
		"PullCount":  len(s.store.Pulls(repo.Owner, repo.Name)),
	})
}

func (s *Server) saveWorkflowSecret(w http.ResponseWriter, r *http.Request, repo store.Repository) {
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	if _, err := s.store.SaveWorkflowSecret(repo.Owner, repo.Name, r.FormValue("name"), r.FormValue("value")); err != nil {
		s.error(w, r, http.StatusBadRequest, "Secret was not saved", err.Error())
		return
	}
	http.Redirect(w, r, repoURL(repo)+"/settings/secrets", http.StatusSeeOther)
}

func (s *Server) repoRunners(w http.ResponseWriter, r *http.Request, repo store.Repository) {
	s.render(w, r, "runners", map[string]any{
		"Title":        repo.FullName() + " runners",
		"Repo":         repo,
		"RepoURL":      repoURL(repo),
		"Tab":          "runners",
		"Ref":          defaultRepoRef(r.Context(), s.store, repo),
		"Agents":       s.store.RunnerAgents(repo.Owner, repo.Name),
		"RunnerTokens": s.store.RunnerRegistrationTokens(repo.Owner, repo.Name),
		"IssueCount":   len(s.store.Issues(repo.Owner, repo.Name)),
		"PullCount":    len(s.store.Pulls(repo.Owner, repo.Name)),
	})
}

func (s *Server) createRunnerToken(w http.ResponseWriter, r *http.Request, repo store.Repository) {
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	token, raw, err := s.store.CreateRunnerRegistrationToken(repo.Owner, repo.Name, r.FormValue("name"), splitFormCSV(r.FormValue("labels")), 24*time.Hour)
	if err != nil {
		s.error(w, r, http.StatusBadRequest, "Runner token was not created", err.Error())
		return
	}
	s.render(w, r, "runner_token_created", map[string]any{
		"Title":    repo.FullName() + " runner token",
		"Repo":     repo,
		"RepoURL":  repoURL(repo),
		"Tab":      "runners",
		"Ref":      defaultRepoRef(r.Context(), s.store, repo),
		"Token":    token,
		"RawToken": raw,
	})
}

func (s *Server) repoRules(w http.ResponseWriter, r *http.Request, repo store.Repository) {
	s.render(w, r, "rules", map[string]any{
		"Title":      repo.FullName() + " branch rules",
		"Repo":       repo,
		"RepoURL":    repoURL(repo),
		"Tab":        "rules",
		"Ref":        defaultRepoRef(r.Context(), s.store, repo),
		"Rules":      s.store.BranchProtections(repo.Owner, repo.Name),
		"IssueCount": len(s.store.Issues(repo.Owner, repo.Name)),
		"PullCount":  len(s.store.Pulls(repo.Owner, repo.Name)),
	})
}

func (s *Server) saveBranchProtection(w http.ResponseWriter, r *http.Request, repo store.Repository) {
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	requiredApprovals, _ := strconv.Atoi(strings.TrimSpace(r.FormValue("required_approvals")))
	if _, err := s.store.SaveBranchProtection(
		repo.Owner,
		repo.Name,
		r.FormValue("branch"),
		r.FormValue("require_pull_request") == "on",
		requiredApprovals,
		splitFormCSV(r.FormValue("required_status_checks")),
		r.FormValue("block_on_change_requests") == "on",
		r.FormValue("allow_force_pushes") == "on",
	); err != nil {
		s.error(w, r, http.StatusBadRequest, "Branch rule was not saved", err.Error())
		return
	}
	http.Redirect(w, r, repoURL(repo)+"/settings/rules", http.StatusSeeOther)
}

func (s *Server) repoLabels(w http.ResponseWriter, r *http.Request, repo store.Repository) {
	s.render(w, r, "labels", map[string]any{
		"Title":      repo.FullName() + " labels",
		"Repo":       repo,
		"RepoURL":    repoURL(repo),
		"Tab":        "labels",
		"Ref":        defaultRepoRef(r.Context(), s.store, repo),
		"Labels":     s.store.Labels(repo.Owner, repo.Name),
		"IssueCount": len(s.store.Issues(repo.Owner, repo.Name)),
		"PullCount":  len(s.store.Pulls(repo.Owner, repo.Name)),
	})
}

func (s *Server) createLabel(w http.ResponseWriter, r *http.Request, repo store.Repository) {
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	if _, err := s.store.CreateLabel(repo.Owner, repo.Name, r.FormValue("name"), r.FormValue("color"), r.FormValue("description")); err != nil {
		s.error(w, r, http.StatusBadRequest, "Label was not created", err.Error())
		return
	}
	http.Redirect(w, r, repoURL(repo)+"/settings/labels", http.StatusSeeOther)
}

func (s *Server) repoMilestones(w http.ResponseWriter, r *http.Request, repo store.Repository) {
	s.render(w, r, "milestones", map[string]any{
		"Title":      repo.FullName() + " milestones",
		"Repo":       repo,
		"RepoURL":    repoURL(repo),
		"Tab":        "milestones",
		"Ref":        defaultRepoRef(r.Context(), s.store, repo),
		"Milestones": s.store.Milestones(repo.Owner, repo.Name),
		"IssueCount": len(s.store.Issues(repo.Owner, repo.Name)),
		"PullCount":  len(s.store.Pulls(repo.Owner, repo.Name)),
	})
}

func (s *Server) createMilestone(w http.ResponseWriter, r *http.Request, repo store.Repository) {
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	if _, err := s.store.CreateMilestone(repo.Owner, repo.Name, r.FormValue("title"), r.FormValue("description"), r.FormValue("due_on")); err != nil {
		s.error(w, r, http.StatusBadRequest, "Milestone was not created", err.Error())
		return
	}
	http.Redirect(w, r, repoURL(repo)+"/settings/milestones", http.StatusSeeOther)
}

func (s *Server) createWebhook(w http.ResponseWriter, r *http.Request, repo store.Repository) {
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	if _, err := s.store.CreateWebhook(repo.Owner, repo.Name, r.FormValue("url"), r.FormValue("secret"), r.FormValue("events")); err != nil {
		s.error(w, r, http.StatusBadRequest, "Webhook was not created", err.Error())
		return
	}
	http.Redirect(w, r, repoURL(repo)+"/settings/hooks", http.StatusSeeOther)
}

func (s *Server) repoCollaborators(w http.ResponseWriter, r *http.Request, repo store.Repository, user store.User) {
	s.render(w, r, "collaborators", map[string]any{
		"Title":         repo.FullName() + " collaborators",
		"Repo":          repo,
		"RepoURL":       repoURL(repo),
		"Tab":           "collaborators",
		"Ref":           defaultRepoRef(r.Context(), s.store, repo),
		"Collaborators": s.store.RepoCollaborators(repo.Owner, repo.Name),
		"CurrentRole":   s.store.RepoRole(user.Username, repo.Owner, repo.Name),
		"IssueCount":    len(s.store.Issues(repo.Owner, repo.Name)),
		"PullCount":     len(s.store.Pulls(repo.Owner, repo.Name)),
	})
}

func (s *Server) addRepoCollaborator(w http.ResponseWriter, r *http.Request, repo store.Repository, user store.User) {
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	if err := s.store.AddRepoCollaborator(user.Username, repo.Owner, repo.Name, r.FormValue("username"), r.FormValue("role")); err != nil {
		s.error(w, r, http.StatusBadRequest, "Collaborator was not added", err.Error())
		return
	}
	http.Redirect(w, r, repoURL(repo)+"/settings/collaborators", http.StatusSeeOther)
}

func (s *Server) watchRepo(w http.ResponseWriter, r *http.Request, repo store.Repository, user store.User) {
	if err := r.ParseForm(); err != nil {
		s.error(w, r, http.StatusBadRequest, "Could not read form", err.Error())
		return
	}
	var err error
	if r.FormValue("watching") == "on" {
		err = s.store.WatchRepository(user.Username, repo.Owner, repo.Name)
	} else {
		err = s.store.UnwatchRepository(user.Username, repo.Owner, repo.Name)
	}
	if err != nil {
		s.error(w, r, http.StatusBadRequest, "Watch setting was not saved", err.Error())
		return
	}
	http.Redirect(w, r, repoURL(repo)+"/", http.StatusSeeOther)
}

func (s *Server) emitRepoEvent(ctx context.Context, repo store.Repository, eventType, actor string, payload map[string]any) {
	s.store.RecordRepoEvent(repo, eventType, actor, payload)
	subject := eventSubject(eventType, repo, payload)
	url := eventURL(repo, payload)
	s.store.NotifyWatchers(repo, eventType, actor, subject, url)
	notify.DeliverWebhooks(ctx, s.store, s.store.Webhooks(repo.Owner, repo.Name), notify.Event{
		Type:       eventType,
		Repository: repo.FullName(),
		Actor:      actor,
		Payload:    payload,
		CreatedAt:  time.Now().UTC(),
	})
}

var mentionPattern = regexp.MustCompile(`(^|[^A-Za-z0-9_])@([A-Za-z0-9][A-Za-z0-9._-]{0,62})`)

func (s *Server) notifyMentions(repo store.Repository, eventType, actor, text, subject, targetURL string) {
	seen := map[string]bool{}
	for _, match := range mentionPattern.FindAllStringSubmatch(text, -1) {
		if len(match) < 3 {
			continue
		}
		username := match[2]
		key := strings.ToLower(username)
		if seen[key] {
			continue
		}
		seen[key] = true
		s.store.NotifyUser(username, repo, eventType, actor, subject, targetURL)
	}
}

func (s *Server) emailRepoOwner(ctx context.Context, repo store.Repository, subject, text string) {
	to := s.store.RepoOwnerEmail(repo.Owner)
	if to == "" {
		return
	}
	if owner, ok := s.store.User(repo.Owner); ok && !owner.EmailNotificationsEnabled {
		return
	}
	go func() {
		_ = s.emailer.Send(ctx, notify.Email{To: to, Subject: subject, Text: text})
	}()
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, name string, data map[string]any) {
	if _, ok := data["SignedIn"]; !ok {
		if user, signedIn := s.currentUser(r); signedIn {
			data["CurrentUser"] = user
			data["SignedIn"] = true
		} else {
			data["SignedIn"] = false
		}
	}
	if _, ok := data["Notice"]; !ok {
		data["Notice"] = r.URL.Query().Get("notice")
	}
	if _, ok := data["Error"]; !ok {
		data["Error"] = r.URL.Query().Get("error")
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.templates.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) repoNotFound(w http.ResponseWriter, r *http.Request) {
	s.error(w, r, http.StatusNotFound, "Repository not found", "Didn't find it. Maybe wrong account?")
}

func (s *Server) error(w http.ResponseWriter, r *http.Request, status int, title, message string) {
	w.WriteHeader(status)
	s.render(w, r, "error", map[string]any{
		"Title":   title,
		"Message": message,
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func currentUsername(r *http.Request, repoStore *store.Store) string {
	if cookie, err := r.Cookie("gittavern_session"); err == nil {
		if user, ok := repoStore.UserBySessionToken(cookie.Value); ok {
			return user.Username
		}
	}
	return ""
}

func eventSubject(eventType string, repo store.Repository, payload map[string]any) string {
	switch value := payload["issue"].(type) {
	case store.Issue:
		return fmt.Sprintf("%s issue #%d: %s", eventType, value.ID, value.Title)
	}
	switch value := payload["pull_request"].(type) {
	case store.PullRequest:
		return fmt.Sprintf("%s PR #%d: %s", eventType, value.ID, value.Title)
	}
	switch value := payload["review"].(type) {
	case store.PullReview:
		return fmt.Sprintf("%s review by @%s", eventType, value.Reviewer)
	}
	return eventType + " in " + repo.FullName()
}

func eventURL(repo store.Repository, payload map[string]any) string {
	switch value := payload["issue"].(type) {
	case store.Issue:
		return repoURL(repo) + "/issues/" + strconv.Itoa(value.ID)
	}
	switch value := payload["pull_request"].(type) {
	case store.PullRequest:
		return repoURL(repo) + "/pulls/" + strconv.Itoa(value.ID)
	}
	return repoURL(repo) + "/"
}

func apiUserPayload(user store.User) map[string]any {
	return map[string]any{
		"username":            user.Username,
		"email":               user.Email,
		"profile_picture_url": user.ProfilePictureURL,
		"created_at":          user.CreatedAt,
	}
}

func apiRepoPayload(repo store.Repository, role string) map[string]any {
	return map[string]any{
		"owner":       repo.Owner,
		"name":        repo.Name,
		"full_name":   repo.FullName(),
		"description": repo.Description,
		"visibility":  repo.Visibility,
		"owner_type":  repo.OwnerType,
		"role":        role,
		"created_at":  repo.CreatedAt,
	}
}

func repoStatusCreator(repo store.Repository) string {
	return repo.Owner
}

func (s *Server) currentUser(r *http.Request) (store.User, bool) {
	cookie, err := r.Cookie("gittavern_session")
	if err != nil || cookie.Value == "" {
		return store.User{}, false
	}
	return s.store.UserBySessionToken(cookie.Value)
}

func (s *Server) requireUser(w http.ResponseWriter, r *http.Request) (store.User, bool) {
	user, ok := s.currentUser(r)
	if ok {
		return user, true
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
	return store.User{}, false
}

func (s *Server) signIn(w http.ResponseWriter, r *http.Request, username string) error {
	token, err := s.store.CreateSession(username, 30*24*time.Hour, r.UserAgent(), clientIP(r))
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "gittavern_session",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Now().Add(30 * 24 * time.Hour),
	})
	return nil
}

func sessionToken(r *http.Request) string {
	cookie, err := r.Cookie("gittavern_session")
	if err != nil {
		return ""
	}
	return cookie.Value
}

func clientIP(r *http.Request) string {
	if forwarded := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); forwarded != "" {
		return strings.TrimSpace(strings.Split(forwarded, ",")[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

func parseRepoRoute(value string) (owner, name, action string, ok bool) {
	trimmed := strings.TrimPrefix(value, "/r/")
	parts := strings.SplitN(trimmed, "/", 3)
	if len(parts) < 2 {
		return "", "", "", false
	}
	owner = parts[0]
	name = strings.TrimSuffix(parts[1], ".git")
	if owner == "" || name == "" {
		return "", "", "", false
	}
	if len(parts) == 3 {
		action = "/" + strings.Trim(parts[2], "/")
	}
	return owner, name, action, true
}

func parseGitHTTPPath(value string) (owner, name, pathInfo string, ok bool) {
	trimmed := strings.TrimPrefix(value, "/git/")
	parts := strings.SplitN(trimmed, "/", 3)
	if len(parts) < 2 {
		return "", "", "", false
	}
	owner = parts[0]
	name = strings.TrimSuffix(parts[1], ".git")
	if owner == "" || name == "" || parts[1] != name+".git" {
		return "", "", "", false
	}
	pathInfo = "/" + owner + "/" + name + ".git"
	if len(parts) == 3 && parts[2] != "" {
		pathInfo += "/" + parts[2]
	}
	return owner, name, pathInfo, true
}

func gitHTTPService(r *http.Request) string {
	if service := r.URL.Query().Get("service"); service == "git-upload-pack" || service == "git-receive-pack" {
		return service
	}
	if strings.HasSuffix(r.URL.Path, "/git-upload-pack") || strings.Contains(r.Header.Get("Content-Type"), "git-upload-pack") {
		return "git-upload-pack"
	}
	if strings.HasSuffix(r.URL.Path, "/git-receive-pack") || strings.Contains(r.Header.Get("Content-Type"), "git-receive-pack") {
		return "git-receive-pack"
	}
	return "git-upload-pack"
}

func writeGitHTTPBackendResponse(w http.ResponseWriter, out []byte) {
	header, body, ok := bytes.Cut(out, []byte("\r\n\r\n"))
	if !ok {
		header, body, ok = bytes.Cut(out, []byte("\n\n"))
	}
	if !ok {
		_, _ = w.Write(out)
		return
	}
	for _, line := range strings.Split(strings.ReplaceAll(string(header), "\r\n", "\n"), "\n") {
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if strings.EqualFold(key, "Status") {
			code, _ := strconv.Atoi(strings.Fields(value)[0])
			if code >= 100 {
				w.WriteHeader(code)
			}
			continue
		}
		w.Header().Add(key, value)
	}
	_, _ = io.Copy(w, bytes.NewReader(body))
}

func gitHTTPBranchProtectionEnv(repoStore *store.Store, owner, name string) []string {
	rules := repoStore.BranchProtections(owner, strings.TrimSuffix(name, ".git"))
	requirePR := make([]string, 0, len(rules))
	noForce := make([]string, 0, len(rules))
	for _, rule := range rules {
		if rule.RequirePullRequest {
			requirePR = append(requirePR, rule.Branch)
		}
		if !rule.AllowForcePushes {
			noForce = append(noForce, rule.Branch)
		}
	}
	return []string{
		"GITTAVERN_REQUIRE_PR_BRANCHES=" + strings.Join(requirePR, ":"),
		"GITTAVERN_NO_FORCE_BRANCHES=" + strings.Join(noForce, ":"),
	}
}

func ensureGitHTTPPreReceiveHook(repoPath string) error {
	hookPath := path.Join(repoPath, "hooks", "pre-receive")
	if err := os.MkdirAll(path.Dir(hookPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(hookPath, []byte(gitHTTPPreReceiveHook), 0o755)
}

const gitHTTPPreReceiveHook = `#!/bin/sh
set -eu
is_listed() {
  branch="$1"
  list="$2"
  case ":$list:" in
    *":$branch:"*) return 0 ;;
    *) return 1 ;;
  esac
}
zero="0000000000000000000000000000000000000000"
while read old new ref; do
  case "$ref" in
    refs/heads/*) branch="${ref#refs/heads/}" ;;
    *) continue ;;
  esac
  if is_listed "$branch" "${GITTAVERN_REQUIRE_PR_BRANCHES:-}"; then
    echo "GitTavern: protected branch '$branch' requires pull requests" >&2
    exit 1
  fi
  if is_listed "$branch" "${GITTAVERN_NO_FORCE_BRANCHES:-}" && [ "$old" != "$zero" ] && [ "$new" != "$zero" ]; then
    if ! git merge-base --is-ancestor "$old" "$new"; then
      echo "GitTavern: protected branch '$branch' does not allow force pushes" >&2
      exit 1
    fi
  fi
  if [ -n "${GITTAVERN_PUSH_EVENT_FILE:-}" ]; then
    printf '%s %s %s\n' "$old" "$new" "$ref" >> "$GITTAVERN_PUSH_EVENT_FILE"
  fi
done
exit 0
`

func queryOr(r *http.Request, key, fallback string) string {
	if value := strings.TrimSpace(r.URL.Query().Get(key)); value != "" {
		return value
	}
	return fallback
}

func splitFormCSV(value string) []string {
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

func repoRefURL(base, action, ref string) template.URL {
	values := url.Values{}
	values.Set("ref", ref)
	return template.URL(base + "/" + strings.TrimPrefix(action, "/") + "?" + values.Encode())
}

func repoPathURL(base, action, ref, gitPath string) template.URL {
	values := url.Values{}
	values.Set("ref", ref)
	if gitPath != "" {
		values.Set("path", gitPath)
	}
	return template.URL(base + "/" + strings.TrimPrefix(action, "/") + "?" + values.Encode())
}

func repoSHAURL(base, sha string) template.URL {
	values := url.Values{}
	values.Set("sha", sha)
	return template.URL(base + "/commit?" + values.Encode())
}

func repoURL(repo store.Repository) string {
	return "/r/" + url.PathEscape(repo.Owner) + "/" + url.PathEscape(repo.Name)
}

func cleanGitPath(value string) string {
	value = strings.Trim(value, "/")
	for strings.Contains(value, "%2F") || strings.Contains(value, "%2f") {
		decoded, err := url.PathUnescape(value)
		if err != nil || decoded == value {
			break
		}
		value = strings.Trim(decoded, "/")
	}
	return value
}

func parentPath(value string) string {
	value = strings.Trim(value, "/")
	if value == "" {
		return ""
	}
	parent := path.Dir(value)
	if parent == "." {
		return ""
	}
	return parent
}

func parseIDTail(tail string) (int, string, bool) {
	parts := strings.SplitN(strings.Trim(tail, "/"), "/", 2)
	if len(parts) == 0 || parts[0] == "" {
		return 0, "", false
	}
	id, err := strconv.Atoi(parts[0])
	if err != nil || id <= 0 {
		return 0, "", false
	}
	if len(parts) == 1 {
		return id, "", true
	}
	return id, "/" + parts[1], true
}

func defaultRepoRef(ctx context.Context, repoStore *store.Store, repo store.Repository) string {
	childCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	repoPath, err := repoStore.Path(repo.Owner, repo.Name)
	if err != nil {
		return "main"
	}
	return gitrepo.DefaultBranch(childCtx, repoPath)
}

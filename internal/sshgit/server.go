package sshgit

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"

	"github.com/gittavern/gittavern/internal/ci"
	"github.com/gittavern/gittavern/internal/store"
)

type Server struct {
	store  *store.Store
	addr   string
	logger *slog.Logger
	config *ssh.ServerConfig

	listener net.Listener
	mu       sync.Mutex
}

func NewServer(repoStore *store.Store, addr string, logger *slog.Logger) (*Server, error) {
	signer, err := loadOrCreateHostKey(filepath.Join(repoStore.DataDir(), "ssh_host_ed25519_key"))
	if err != nil {
		return nil, err
	}

	config := &ssh.ServerConfig{
		ServerVersion: "SSH-2.0-GitTavern_0.1",
		PublicKeyCallback: func(conn ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			user, ok := repoStore.UserByPublicKey(key)
			if !ok {
				return nil, fmt.Errorf("unrecognized SSH key for %s", conn.User())
			}
			return &ssh.Permissions{
				Extensions: map[string]string{"gittavern-user": user.Username},
			}, nil
		},
	}
	config.AddHostKey(signer)

	return &Server{
		store:  repoStore,
		addr:   addr,
		logger: logger,
		config: config,
	}, nil
}

func (s *Server) ListenAndServe() error {
	listener, err := net.Listen("tcp", s.addr)
	if err != nil {
		return err
	}

	s.mu.Lock()
	s.listener = listener
	s.mu.Unlock()

	for {
		conn, err := listener.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			s.logger.Warn("ssh accept failed", "error", err)
			continue
		}
		go s.handleConn(conn)
	}
}

func (s *Server) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener == nil {
		return nil
	}
	return s.listener.Close()
}

func (s *Server) handleConn(conn net.Conn) {
	sshConn, channels, requests, err := ssh.NewServerConn(conn, s.config)
	if err != nil {
		s.logger.Warn("ssh handshake failed", "remote", conn.RemoteAddr().String(), "error", err)
		return
	}
	defer sshConn.Close()
	username := sshConn.Permissions.Extensions["gittavern-user"]

	go ssh.DiscardRequests(requests)
	for channel := range channels {
		if channel.ChannelType() != "session" {
			_ = channel.Reject(ssh.UnknownChannelType, "only session channels are supported")
			continue
		}
		accepted, requests, err := channel.Accept()
		if err != nil {
			s.logger.Warn("ssh channel accept failed", "error", err)
			continue
		}
		go s.handleSession(username, accepted, requests)
	}
}

func (s *Server) handleSession(username string, channel ssh.Channel, requests <-chan *ssh.Request) {
	defer channel.Close()

	for request := range requests {
		switch request.Type {
		case "exec":
			var payload struct {
				Command string
			}
			if err := ssh.Unmarshal(request.Payload, &payload); err != nil {
				_ = request.Reply(false, nil)
				return
			}
			_ = request.Reply(true, nil)
			status := s.runGitCommand(username, channel, payload.Command)
			sendExitStatus(channel, status)
			return
		case "env":
			_ = request.Reply(true, nil)
		default:
			_ = request.Reply(false, nil)
		}
	}
}

func (s *Server) runGitCommand(username string, channel ssh.Channel, command string) uint32 {
	service, repoArg, err := parseGitCommand(command)
	if err != nil {
		_, _ = fmt.Fprintf(channel.Stderr(), "GitTavern: %v\n", err)
		return 1
	}

	owner, name, err := parseRepoPath(repoArg)
	if err != nil {
		_, _ = fmt.Fprintf(channel.Stderr(), "GitTavern: %v\n", err)
		return 1
	}
	if !s.store.CanGitAccess(username, owner, name, service) {
		_, _ = fmt.Fprintf(channel.Stderr(), "GitTavern: %s does not have access to %s/%s\n", username, owner, name)
		return 1
	}

	repoPath, err := s.store.Path(owner, name)
	if err != nil {
		_, _ = fmt.Fprintf(channel.Stderr(), "GitTavern: repository %s/%s does not exist\n", owner, name)
		return 1
	}

	gitSubcommand := strings.TrimPrefix(service, "git-")
	if service == "git-receive-pack" {
		if err := ensurePreReceiveHook(repoPath); err != nil {
			_, _ = fmt.Fprintf(channel.Stderr(), "GitTavern: failed to install branch protection hook: %v\n", err)
			return 1
		}
	}
	pushEventFile := ""
	if service == "git-receive-pack" {
		file, err := os.CreateTemp("", "gittavern-push-events-*")
		if err == nil {
			pushEventFile = file.Name()
			_ = file.Close()
		}
	}
	cmd := exec.Command("git", gitSubcommand, repoPath)
	cmd.Stdin = channel
	cmd.Stdout = channel
	cmd.Stderr = channel.Stderr()
	cmd.Env = append(os.Environ(), branchProtectionEnv(s.store, owner, name)...)
	if pushEventFile != "" {
		cmd.Env = append(cmd.Env, "GITTAVERN_PUSH_EVENT_FILE="+pushEventFile)
	}

	if err := cmd.Start(); err != nil {
		_, _ = fmt.Fprintf(channel.Stderr(), "GitTavern: failed to start git %s: %v\n", gitSubcommand, err)
		return 1
	}
	if err := cmd.Wait(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return uint32(exit.ExitCode())
		}
		_, _ = fmt.Fprintf(channel.Stderr(), "GitTavern: git %s failed: %v\n", gitSubcommand, err)
		return 1
	}
	if service == "git-receive-pack" {
		if repo, ok := s.store.Get(owner, name); ok {
			go func() {
				if pushEventFile != "" {
					defer os.Remove(pushEventFile)
				}
				if err := ci.RunPushEventFile(context.Background(), s.store, repo, username, pushEventFile); err != nil {
					s.logger.Warn("ci runner failed", "repo", repo.FullName(), "error", err)
				}
			}()
		}
	}
	return 0
}

func branchProtectionEnv(repoStore *store.Store, owner, name string) []string {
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

func ensurePreReceiveHook(repoPath string) error {
	hookPath := filepath.Join(repoPath, "hooks", "pre-receive")
	if err := os.MkdirAll(filepath.Dir(hookPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(hookPath, []byte(preReceiveHook), 0o755)
}

const preReceiveHook = `#!/bin/sh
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

func parseGitCommand(command string) (string, string, error) {
	command = strings.TrimSpace(command)
	for _, service := range []string{"git-upload-pack", "git-receive-pack"} {
		if command == service {
			return "", "", errors.New("repository path is required")
		}
		if strings.HasPrefix(command, service+" ") {
			repo := strings.TrimSpace(strings.TrimPrefix(command, service+" "))
			repo = strings.Trim(repo, `"'`)
			return service, repo, nil
		}
	}
	return "", "", fmt.Errorf("unsupported git command %q", command)
}

func parseRepoPath(repoArg string) (string, string, error) {
	cleaned := strings.Trim(strings.TrimSpace(repoArg), "/")
	cleaned = strings.TrimSuffix(cleaned, ".git")
	parts := strings.Split(cleaned, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("repository path must look like owner/name.git, got %q", repoArg)
	}
	return parts[0], parts[1], nil
}

func sendExitStatus(channel ssh.Channel, status uint32) {
	_, _ = channel.SendRequest("exit-status", false, ssh.Marshal(struct {
		Status uint32
	}{Status: status}))
}

func loadOrCreateHostKey(path string) (ssh.Signer, error) {
	data, err := os.ReadFile(path)
	if err == nil {
		return ssh.ParsePrivateKey(data)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}

	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		return nil, err
	}
	block := &pem.Block{Type: "PRIVATE KEY", Bytes: der}
	data = pem.EncodeToMemory(block)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return nil, err
	}
	return ssh.ParsePrivateKey(data)
}

var _ io.Writer = ssh.Channel(nil)

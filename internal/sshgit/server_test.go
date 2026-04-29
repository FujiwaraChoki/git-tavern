package sshgit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseGitCommand(t *testing.T) {
	tests := []struct {
		name        string
		command     string
		wantService string
		wantRepo    string
		wantErr     bool
	}{
		{
			name:        "upload pack with quoted absolute path",
			command:     "git-upload-pack '/acme/demo.git'",
			wantService: "git-upload-pack",
			wantRepo:    "/acme/demo.git",
		},
		{
			name:        "receive pack with relative path",
			command:     "git-receive-pack acme/demo.git",
			wantService: "git-receive-pack",
			wantRepo:    "acme/demo.git",
		},
		{
			name:    "unsupported command",
			command: "whoami",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, repo, err := parseGitCommand(tt.command)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if service != tt.wantService || repo != tt.wantRepo {
				t.Fatalf("parseGitCommand() = (%q, %q), want (%q, %q)", service, repo, tt.wantService, tt.wantRepo)
			}
		})
	}
}

func TestParseRepoPath(t *testing.T) {
	owner, name, err := parseRepoPath("/acme/demo.git")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if owner != "acme" || name != "demo" {
		t.Fatalf("parseRepoPath() = (%q, %q), want (acme, demo)", owner, name)
	}
}

func TestEnsurePreReceiveHook(t *testing.T) {
	repoPath := t.TempDir()
	if err := ensurePreReceiveHook(repoPath); err != nil {
		t.Fatalf("ensurePreReceiveHook() error = %v", err)
	}
	hookPath := filepath.Join(repoPath, "hooks", "pre-receive")
	data, err := os.ReadFile(hookPath)
	if err != nil {
		t.Fatalf("read hook: %v", err)
	}
	if !strings.Contains(string(data), "requires pull requests") {
		t.Fatalf("hook does not contain protected branch rejection: %s", string(data))
	}
	info, err := os.Stat(hookPath)
	if err != nil {
		t.Fatalf("stat hook: %v", err)
	}
	if info.Mode()&0o111 == 0 {
		t.Fatalf("hook is not executable: %v", info.Mode())
	}
}

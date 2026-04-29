package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (s *Store) ImportJSON(ctx context.Context) error {
	var imported bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM json_imports WHERE name = 'prototype-json')`).Scan(&imported); err != nil {
		return err
	}
	if imported {
		return nil
	}
	if err := s.importUsers(ctx); err != nil {
		return err
	}
	if err := s.importRepos(ctx); err != nil {
		return err
	}
	if err := s.importIssues(ctx); err != nil {
		return err
	}
	if err := s.importPulls(ctx); err != nil {
		return err
	}
	if err := s.importWebhooks(ctx); err != nil {
		return err
	}
	if err := s.importOutbox(ctx); err != nil {
		return err
	}
	_, err := s.db.Exec(ctx, `INSERT INTO json_imports (name) VALUES ('prototype-json') ON CONFLICT (name) DO NOTHING`)
	return err
}

func (s *Store) importUsers(ctx context.Context) error {
	var users []User
	if err := readJSON(filepath.Join(s.dataDir, "users.json"), &users); err != nil {
		return err
	}
	for _, user := range users {
		if user.CreatedAt.IsZero() {
			user.CreatedAt = time.Now().UTC()
		}
		var userID int64
		err := s.db.QueryRow(ctx, `
			WITH inserted AS (
				INSERT INTO users (username, email, password_hash, profile_picture_url, created_at)
				SELECT $1, $2, $3, $4, $5
				WHERE NOT EXISTS (SELECT 1 FROM users WHERE lower(username) = lower($1))
				RETURNING id
			)
			SELECT id FROM inserted
			UNION ALL
			SELECT id FROM users WHERE lower(username) = lower($1)
			LIMIT 1
		`, user.Username, user.Email, user.PasswordHash, user.ProfilePictureURL, user.CreatedAt).Scan(&userID)
		if err != nil {
			return err
		}
		for _, key := range user.SSHKeys {
			if key.CreatedAt.IsZero() {
				key.CreatedAt = time.Now().UTC()
			}
			_, _ = s.db.Exec(ctx, `
				INSERT INTO ssh_keys (user_id, name, authorized_key, fingerprint, created_at)
				VALUES ($1, $2, $3, $4, $5)
				ON CONFLICT (fingerprint) DO NOTHING
			`, userID, key.Name, key.Authorized, key.Fingerprint, key.CreatedAt)
		}
	}
	return nil
}

func (s *Store) importRepos(ctx context.Context) error {
	var repos []Repository
	if err := readJSON(filepath.Join(s.dataDir, "repos.json"), &repos); err != nil {
		return err
	}
	for _, repo := range repos {
		user, ok := s.User(repo.Owner)
		if !ok {
			continue
		}
		if repo.CreatedAt.IsZero() {
			repo.CreatedAt = time.Now().UTC()
		}
		diskPath := repo.DiskPath
		if diskPath == "" {
			diskPath = s.pathFor(repo.Owner, repo.Name)
		}
		visibility := repo.Visibility
		if visibility == "" {
			visibility = "private"
		}
		_, _ = s.db.Exec(ctx, `
			INSERT INTO repositories (owner_user_id, owner_type, owner_name, name, description, disk_path, visibility, created_at)
			SELECT $1, 'user', $2, $3, $4, $5, $6, $7
			WHERE NOT EXISTS (
				SELECT 1 FROM repositories WHERE lower(owner_name) = lower($2) AND lower(name) = lower($3)
			)
		`, user.ID, user.Username, repo.Name, repo.Description, diskPath, visibility, repo.CreatedAt)
	}
	return nil
}

func (s *Store) importIssues(ctx context.Context) error {
	var issues []Issue
	if err := readJSON(filepath.Join(s.dataDir, "issues.json"), &issues); err != nil {
		return err
	}
	for _, issue := range issues {
		repo, err := s.requireRepo(issue.Owner, issue.Repo)
		if err != nil {
			continue
		}
		author, ok := s.User(issue.Author)
		if !ok {
			continue
		}
		if issue.Status == "" {
			issue.Status = StatusOpen
		}
		if issue.CreatedAt.IsZero() {
			issue.CreatedAt = time.Now().UTC()
		}
		if issue.UpdatedAt.IsZero() {
			issue.UpdatedAt = issue.CreatedAt
		}
		var issueID int64
		err = s.db.QueryRow(ctx, `
			INSERT INTO issues (repo_id, number, title, body, author_user_id, status, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (repo_id, number) DO UPDATE SET title = EXCLUDED.title
			RETURNING id
		`, repo.ID, issue.ID, issue.Title, issue.Body, author.ID, issue.Status, issue.CreatedAt, issue.UpdatedAt).Scan(&issueID)
		if err != nil {
			return err
		}
		for _, comment := range issue.Comments {
			commentAuthor, ok := s.User(comment.Author)
			if !ok {
				continue
			}
			if comment.CreatedAt.IsZero() {
				comment.CreatedAt = time.Now().UTC()
			}
			_, _ = s.db.Exec(ctx, `
				INSERT INTO issue_comments (issue_id, number, author_user_id, body, created_at)
				VALUES ($1, $2, $3, $4, $5)
				ON CONFLICT (issue_id, number) DO NOTHING
			`, issueID, comment.ID, commentAuthor.ID, comment.Body, comment.CreatedAt)
		}
	}
	return nil
}

func (s *Store) importPulls(ctx context.Context) error {
	var pulls []PullRequest
	if err := readJSON(filepath.Join(s.dataDir, "pulls.json"), &pulls); err != nil {
		return err
	}
	for _, pr := range pulls {
		repo, err := s.requireRepo(pr.Owner, pr.Repo)
		if err != nil {
			continue
		}
		author, ok := s.User(pr.Author)
		if !ok {
			continue
		}
		if pr.Status == "" {
			pr.Status = StatusOpen
		}
		if pr.CreatedAt.IsZero() {
			pr.CreatedAt = time.Now().UTC()
		}
		if pr.UpdatedAt.IsZero() {
			pr.UpdatedAt = pr.CreatedAt
		}
		var pullID int64
		err = s.db.QueryRow(ctx, `
			INSERT INTO pull_requests (repo_id, number, title, body, author_user_id, base_ref, head_ref, status, merged_at, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
			ON CONFLICT (repo_id, number) DO UPDATE SET title = EXCLUDED.title
			RETURNING id
		`, repo.ID, pr.ID, pr.Title, pr.Body, author.ID, pr.Base, pr.Head, pr.Status, pr.MergedAt, pr.CreatedAt, pr.UpdatedAt).Scan(&pullID)
		if err != nil {
			return err
		}
		for _, comment := range pr.Comments {
			commentAuthor, ok := s.User(comment.Author)
			if !ok {
				continue
			}
			if comment.CreatedAt.IsZero() {
				comment.CreatedAt = time.Now().UTC()
			}
			_, _ = s.db.Exec(ctx, `
				INSERT INTO pull_request_comments (pull_request_id, number, author_user_id, body, created_at)
				VALUES ($1, $2, $3, $4, $5)
				ON CONFLICT (pull_request_id, number) DO NOTHING
			`, pullID, comment.ID, commentAuthor.ID, comment.Body, comment.CreatedAt)
		}
	}
	return nil
}

func (s *Store) importWebhooks(ctx context.Context) error {
	var hooks []Webhook
	if err := readJSON(filepath.Join(s.dataDir, "webhooks.json"), &hooks); err != nil {
		return err
	}
	for _, hook := range hooks {
		repo, err := s.requireRepo(hook.Owner, hook.Repo)
		if err != nil {
			continue
		}
		if hook.CreatedAt.IsZero() {
			hook.CreatedAt = time.Now().UTC()
		}
		events := strings.Join(hook.Events, ",")
		_, _ = s.db.Exec(ctx, `
			INSERT INTO webhooks (repo_id, url, secret, events, created_at)
			VALUES ($1, $2, $3, string_to_array($4, ','), $5)
		`, repo.ID, hook.URL, hook.Secret, events, hook.CreatedAt)
	}
	return nil
}

func (s *Store) importOutbox(ctx context.Context) error {
	var entries []EmailOutboxEntry
	if err := readJSON(filepath.Join(s.dataDir, "email_outbox.json"), &entries); err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.CreatedAt.IsZero() {
			entry.CreatedAt = time.Now().UTC()
		}
		_, _ = s.db.Exec(ctx, `
			INSERT INTO email_outbox (to_email, subject, text_body, provider, status, created_at)
			VALUES ($1, $2, $3, 'local', 'queued', $4)
		`, entry.To, entry.Subject, entry.Text, entry.CreatedAt)
	}
	return nil
}

func readJSON(path string, target any) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, target)
}

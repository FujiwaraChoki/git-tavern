package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/gittavern/gittavern/internal/ci"
)

type registerResponse struct {
	RunnerToken string `json:"runner_token"`
}

type claimResponse struct {
	JobID        int64             `json:"job_id"`
	RunNumber    int               `json:"run_number"`
	WorkflowName string            `json:"workflow_name"`
	JobName      string            `json:"job_name"`
	Owner        string            `json:"owner"`
	Repo         string            `json:"repo"`
	RepoPath     string            `json:"repo_path"`
	Ref          string            `json:"ref"`
	SHA          string            `json:"sha"`
	Steps        []ci.Step         `json:"steps"`
	Secrets      map[string]string `json:"secrets"`
}

type artifactUpload struct {
	Name          string `json:"name"`
	ContentBase64 string `json:"content_base64"`
}

type jobStatusResponse struct {
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if len(os.Args) > 1 && os.Args[1] == "register" {
		token, err := register(logger)
		if err != nil {
			logger.Error("registration failed", "error", err)
			os.Exit(1)
		}
		fmt.Println(token)
		return
	}
	if err := start(logger); err != nil {
		logger.Error("runner failed", "error", err)
		os.Exit(1)
	}
}

func start(logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	token := os.Getenv("GITTAVERN_AGENT_TOKEN")
	if token == "" {
		registered, err := register(logger)
		if err != nil {
			return err
		}
		token = registered
	}
	baseURL := strings.TrimRight(envOr("GITTAVERN_URL", "http://127.0.0.1:8080"), "/")
	client := &http.Client{Timeout: 30 * time.Second}
	logger.Info("runner started", "url", baseURL)
	for {
		select {
		case <-ctx.Done():
			return nil
		default:
		}
		job, ok, err := claim(ctx, client, baseURL, token)
		if err != nil {
			logger.Warn("claim failed", "error", err)
			sleep(ctx, time.Second)
			continue
		}
		if !ok {
			sleep(ctx, time.Second)
			continue
		}
		logger.Info("job claimed", "repo", job.Owner+"/"+job.Repo, "run", job.RunNumber, "job", job.JobName)
		artifactDir, _ := os.MkdirTemp("", "gittavern-agent-artifacts-*")
		jobCtx, cancelJob := context.WithCancel(ctx)
		done := make(chan struct{})
		go heartbeatLoop(jobCtx, cancelJob, logger, client, baseURL, token, job.JobID, done)
		log, conclusion, artifacts := ci.ExecuteJobWithLogCallback(jobCtx, job.RepoPath, job.SHA, job.Steps, job.Secrets, artifactDir, func(chunk string) {
			if err := appendLog(jobCtx, client, baseURL, token, job.JobID, chunk); err != nil {
				logger.Warn("log stream failed", "job", job.JobID, "error", err)
			}
		})
		close(done)
		cancelJob()
		if jobCtx.Err() != nil && ctx.Err() == nil {
			conclusion = "cancelled"
			log = strings.TrimRight(log, "\n") + "\njob cancelled\n"
			artifacts = nil
		}
		uploads := encodeArtifacts(logger, artifacts)
		_ = os.RemoveAll(artifactDir)
		if err := complete(ctx, client, baseURL, token, job.JobID, conclusion, log, uploads); err != nil {
			logger.Warn("complete failed", "job", job.JobID, "error", err)
			continue
		}
		logger.Info("job completed", "job", job.JobID, "conclusion", conclusion)
	}
}

func register(logger *slog.Logger) (string, error) {
	baseURL := strings.TrimRight(envOr("GITTAVERN_URL", "http://127.0.0.1:8080"), "/")
	registrationToken := os.Getenv("GITTAVERN_RUNNER_TOKEN")
	if registrationToken == "" {
		return "", fmt.Errorf("GITTAVERN_RUNNER_TOKEN is required unless GITTAVERN_AGENT_TOKEN is set")
	}
	payload := map[string]any{
		"token":  registrationToken,
		"name":   envOr("GITTAVERN_RUNNER_NAME", hostnameName()),
		"labels": splitCSV(envOr("GITTAVERN_RUNNER_LABELS", "self-hosted,local")),
	}
	var out registerResponse
	if err := postJSON(context.Background(), &http.Client{Timeout: 30 * time.Second}, baseURL+"/api/runners/register", "", payload, &out); err != nil {
		return "", err
	}
	logger.Info("runner registered")
	return out.RunnerToken, nil
}

func claim(ctx context.Context, client *http.Client, baseURL, token string) (claimResponse, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/runners/jobs/claim", nil)
	if err != nil {
		return claimResponse{}, false, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := client.Do(req)
	if err != nil {
		return claimResponse{}, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent {
		return claimResponse{}, false, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return claimResponse{}, false, fmt.Errorf("claim returned %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	var job claimResponse
	if err := json.NewDecoder(resp.Body).Decode(&job); err != nil {
		return claimResponse{}, false, err
	}
	return job, true, nil
}

func complete(ctx context.Context, client *http.Client, baseURL, token string, jobID int64, conclusion, log string, artifacts []artifactUpload) error {
	payload := map[string]any{"conclusion": conclusion, "log": log, "artifacts": artifacts}
	return postJSON(ctx, client, fmt.Sprintf("%s/api/runners/jobs/%d/complete", baseURL, jobID), token, payload, nil)
}

func appendLog(ctx context.Context, client *http.Client, baseURL, token string, jobID int64, chunk string) error {
	if chunk == "" {
		return nil
	}
	payload := map[string]string{"chunk": chunk}
	return postJSON(ctx, client, fmt.Sprintf("%s/api/runners/jobs/%d/logs", baseURL, jobID), token, payload, nil)
}

func heartbeatLoop(ctx context.Context, cancel context.CancelFunc, logger *slog.Logger, client *http.Client, baseURL, token string, jobID int64, done <-chan struct{}) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-done:
			return
		case <-ticker.C:
			if err := postJSON(ctx, client, fmt.Sprintf("%s/api/runners/jobs/%d/heartbeat", baseURL, jobID), token, map[string]string{"status": "running"}, nil); err != nil {
				logger.Warn("heartbeat failed", "job", jobID, "error", err)
			}
			status, err := runnerJobStatus(ctx, client, baseURL, token, jobID)
			if err != nil {
				logger.Warn("job status failed", "job", jobID, "error", err)
				continue
			}
			if status.Status == "completed" && status.Conclusion == "cancelled" {
				logger.Info("job cancellation noticed", "job", jobID)
				cancel()
				return
			}
		}
	}
}

func runnerJobStatus(ctx context.Context, client *http.Client, baseURL, token string, jobID int64) (jobStatusResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/api/runners/jobs/%d", baseURL, jobID), nil)
	if err != nil {
		return jobStatusResponse{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := client.Do(req)
	if err != nil {
		return jobStatusResponse{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return jobStatusResponse{}, fmt.Errorf("status returned %s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	var out jobStatusResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return jobStatusResponse{}, err
	}
	return out, nil
}

func postJSON(ctx context.Context, client *http.Client, url, token string, payload any, out any) error {
	var body bytes.Buffer
	if err := json.NewEncoder(&body).Encode(payload); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, &body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		data, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("%s returned %s: %s", url, resp.Status, strings.TrimSpace(string(data)))
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

func encodeArtifacts(logger *slog.Logger, artifacts []ci.ArtifactFile) []artifactUpload {
	uploads := make([]artifactUpload, 0, len(artifacts))
	for _, artifact := range artifacts {
		data, err := os.ReadFile(artifact.Path)
		if err != nil {
			logger.Warn("artifact read failed", "path", artifact.Path, "error", err)
			continue
		}
		uploads = append(uploads, artifactUpload{
			Name:          filepath.ToSlash(artifact.Name),
			ContentBase64: base64.StdEncoding.EncodeToString(data),
		})
	}
	return uploads
}

func sleep(ctx context.Context, duration time.Duration) {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func hostnameName() string {
	host, err := os.Hostname()
	if err != nil || host == "" {
		return "local-runner"
	}
	return host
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

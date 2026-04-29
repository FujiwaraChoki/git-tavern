package ci

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gittavern/gittavern/internal/gitrepo"
	"github.com/gittavern/gittavern/internal/store"
	"gopkg.in/yaml.v3"
)

const jobTimeout = 10 * time.Minute

type workflowFile struct {
	Name string         `yaml:"name"`
	On   yaml.Node      `yaml:"on"`
	Jobs map[string]job `yaml:"jobs"`
}

type job struct {
	Name     string    `yaml:"name"`
	RunsOn   yaml.Node `yaml:"runs-on"`
	Strategy strategy  `yaml:"strategy"`
	Steps    []Step    `yaml:"steps"`
}

type strategy struct {
	Matrix map[string][]any `yaml:"matrix"`
}

type Step struct {
	Name string            `yaml:"name"`
	Run  string            `yaml:"run"`
	Uses string            `yaml:"uses"`
	Env  map[string]string `yaml:"env"`
}

type RefUpdate struct {
	Ref string
	SHA string
}

type ArtifactFile struct {
	Name string
	Path string
	Size int64
}

func RunPush(ctx context.Context, repoStore *store.Store, repo store.Repository, actor string) error {
	repoPath, err := repoStore.Path(repo.Owner, repo.Name)
	if err != nil {
		return err
	}
	if gitrepo.IsEmpty(ctx, repoPath) {
		return nil
	}

	ref := gitrepo.DefaultBranch(ctx, repoPath)
	sha, err := gitrepo.RevParse(ctx, repoPath, ref)
	if err != nil {
		return err
	}
	return RunRef(ctx, repoStore, repo, actor, ref, sha)
}

func RunPushEventFile(ctx context.Context, repoStore *store.Store, repo store.Repository, actor, filePath string) error {
	updates, err := readPushEventFile(filePath)
	if err != nil || len(updates) == 0 {
		return RunPush(ctx, repoStore, repo, actor)
	}
	for _, update := range updates {
		if err := RunRef(ctx, repoStore, repo, actor, update.Ref, update.SHA); err != nil {
			return err
		}
	}
	return nil
}

func RunRef(ctx context.Context, repoStore *store.Store, repo store.Repository, actor, ref, sha string) error {
	repoPath, err := repoStore.Path(repo.Owner, repo.Name)
	if err != nil {
		return err
	}
	if gitrepo.IsEmpty(ctx, repoPath) {
		return nil
	}
	files, err := workflowFiles(ctx, repoPath, sha)
	if err != nil {
		return err
	}
	for _, file := range files {
		if err := runWorkflow(ctx, repoStore, repo, actor, repoPath, ref, sha, file, "push", true); err != nil {
			return err
		}
	}
	return nil
}

func RunWorkflowFile(ctx context.Context, repoStore *store.Store, repo store.Repository, actor, ref, sha, workflowPath string) error {
	repoPath, err := repoStore.Path(repo.Owner, repo.Name)
	if err != nil {
		return err
	}
	files, err := workflowFiles(ctx, repoPath, sha)
	if err != nil {
		return err
	}
	found := false
	for _, file := range files {
		if file == workflowPath {
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("workflow file %q was not found at %s", workflowPath, ref)
	}
	return runWorkflow(ctx, repoStore, repo, actor, repoPath, ref, sha, workflowPath, "workflow_dispatch", false)
}

func readPushEventFile(filePath string) ([]RefUpdate, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	var updates []RefUpdate
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 {
			continue
		}
		ref := fields[2]
		if !strings.HasPrefix(ref, "refs/heads/") || isZeroSHA(fields[1]) {
			continue
		}
		updates = append(updates, RefUpdate{
			Ref: strings.TrimPrefix(ref, "refs/heads/"),
			SHA: fields[1],
		})
	}
	return updates, nil
}

func workflowFiles(ctx context.Context, repoPath, ref string) ([]string, error) {
	files, err := gitrepo.ListFiles(ctx, repoPath, ref, ".gittavern/workflows", ".github/workflows")
	if err != nil {
		return nil, err
	}
	var workflows []string
	for _, file := range files {
		if strings.HasSuffix(file, ".yml") || strings.HasSuffix(file, ".yaml") {
			workflows = append(workflows, file)
		}
	}
	sort.Strings(workflows)
	return workflows, nil
}

func isZeroSHA(value string) bool {
	return value == "0000000000000000000000000000000000000000"
}

func runsOnPush(node yaml.Node) bool {
	if node.Kind == 0 {
		return true
	}
	switch node.Kind {
	case yaml.ScalarNode:
		return node.Value == "push"
	case yaml.SequenceNode:
		for _, item := range node.Content {
			if item.Kind == yaml.ScalarNode && item.Value == "push" {
				return true
			}
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			if node.Content[i].Value == "push" {
				return true
			}
		}
	}
	return false
}

func labelsFromRunsOn(node yaml.Node) []string {
	switch node.Kind {
	case yaml.ScalarNode:
		return cleanLabels([]string{node.Value})
	case yaml.SequenceNode:
		labels := make([]string, 0, len(node.Content))
		for _, item := range node.Content {
			if item.Kind == yaml.ScalarNode {
				labels = append(labels, item.Value)
			}
		}
		return cleanLabels(labels)
	default:
		return nil
	}
}

func cleanLabels(values []string) []string {
	labels := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			labels = append(labels, value)
		}
	}
	return labels
}

func expandMatrixJob(jobID string, base job) []job {
	name := strings.TrimSpace(base.Name)
	if name == "" {
		name = jobID
	}
	axes := sortedMatrixAxes(base.Strategy.Matrix)
	if len(axes) == 0 {
		base.Name = name
		return []job{base}
	}
	var expanded []job
	var walk func(int, map[string]string)
	walk = func(index int, values map[string]string) {
		if index == len(axes) {
			next := base
			suffixParts := make([]string, 0, len(axes))
			for _, axis := range axes {
				suffixParts = append(suffixParts, axis+"="+values[axis])
			}
			next.Name = name + " (" + strings.Join(suffixParts, ", ") + ")"
			next.Steps = expandMatrixSteps(base.Steps, values)
			expanded = append(expanded, next)
			return
		}
		axis := axes[index]
		for _, raw := range base.Strategy.Matrix[axis] {
			copyValues := make(map[string]string, len(values)+1)
			for key, value := range values {
				copyValues[key] = value
			}
			copyValues[axis] = fmt.Sprint(raw)
			walk(index+1, copyValues)
		}
	}
	walk(0, map[string]string{})
	return expanded
}

func sortedMatrixAxes(matrix map[string][]any) []string {
	axes := make([]string, 0, len(matrix))
	for axis, values := range matrix {
		if len(values) > 0 {
			axes = append(axes, axis)
		}
	}
	sort.Strings(axes)
	return axes
}

func expandMatrixSteps(steps []Step, values map[string]string) []Step {
	out := make([]Step, len(steps))
	for i, step := range steps {
		step.Name = expandMatrixString(step.Name, values)
		step.Run = expandMatrixString(step.Run, values)
		step.Uses = expandMatrixString(step.Uses, values)
		if step.Env != nil {
			env := make(map[string]string, len(step.Env))
			for key, value := range step.Env {
				env[key] = expandMatrixString(value, values)
			}
			step.Env = env
		}
		out[i] = step
	}
	return out
}

func expandMatrixString(value string, values map[string]string) string {
	for key, replacement := range values {
		value = strings.ReplaceAll(value, "${{ matrix."+key+" }}", replacement)
		value = strings.ReplaceAll(value, "${{matrix."+key+"}}", replacement)
	}
	return value
}

func runWorkflow(ctx context.Context, repoStore *store.Store, repo store.Repository, actor, repoPath, ref, sha, workflowPath, trigger string, requirePushTrigger bool) error {
	blob, err := gitrepo.Blob(ctx, repoPath, sha, workflowPath)
	if err != nil {
		return err
	}
	var wf workflowFile
	if err := yaml.Unmarshal([]byte(blob.Text), &wf); err != nil {
		return err
	}
	if len(wf.Jobs) == 0 {
		return nil
	}
	if requirePushTrigger && !runsOnPush(wf.On) {
		return nil
	}
	name := strings.TrimSpace(wf.Name)
	if name == "" {
		name = strings.TrimSuffix(path.Base(workflowPath), path.Ext(workflowPath))
	}

	run, err := repoStore.CreateWorkflowRun(repo.Owner, repo.Name, name, workflowPath, trigger, ref, sha)
	if err != nil {
		return err
	}
	targetURL := fmt.Sprintf("/r/%s/%s/actions/%d", repo.Owner, repo.Name, run.Number)
	if repoStore.HasRunnerAgents(repo.Owner, repo.Name) {
		for _, jobID := range sortedJobIDs(wf.Jobs) {
			j := wf.Jobs[jobID]
			for _, expanded := range expandMatrixJob(jobID, j) {
				stepsJSON, _ := json.Marshal(expanded.Steps)
				_, _ = repoStore.CreateCommitStatus(repo.Owner, repo.Name, sha, name+"/"+expanded.Name, "pending", "waiting for runner", targetURL, actor)
				if _, err := repoStore.CreateWorkflowJobWithSteps(run.ID, expanded.Name, string(stepsJSON), labelsFromRunsOn(expanded.RunsOn)); err != nil {
					return err
				}
			}
		}
		return nil
	}
	_ = repoStore.UpdateWorkflowRun(run.ID, "running", "")
	secrets := repoStore.WorkflowSecretValues(repo.Owner, repo.Name)

	conclusion := "success"
	for _, jobID := range sortedJobIDs(wf.Jobs) {
		j := wf.Jobs[jobID]
		for _, expanded := range expandMatrixJob(jobID, j) {
			contextName := name + "/" + expanded.Name
			_, _ = repoStore.CreateCommitStatus(repo.Owner, repo.Name, sha, contextName, "pending", "workflow queued", targetURL, actor)

			workflowJob, err := repoStore.CreateWorkflowJob(run.ID, expanded.Name)
			if err != nil {
				conclusion = "failure"
				continue
			}
			_ = repoStore.UpdateWorkflowJob(workflowJob.ID, "running", "", "starting job\n")
			artifactDir := filepath.Join(repoStore.DataDir(), "artifacts", repo.Owner, repo.Name, fmt.Sprint(run.Number), fmt.Sprint(workflowJob.ID))
			log, jobConclusion, artifacts := ExecuteJobWithLogCallback(ctx, repoPath, sha, expanded.Steps, secrets, artifactDir, func(chunk string) {
				_ = repoStore.AppendWorkflowJobLog(workflowJob.ID, chunk)
			})
			_ = repoStore.UpdateWorkflowJob(workflowJob.ID, "completed", jobConclusion, log)
			for _, artifact := range artifacts {
				_, _ = repoStore.CreateWorkflowArtifact(run.ID, workflowJob.ID, artifact.Name, artifact.Path, artifact.Size)
			}
			state := "success"
			description := "workflow passed"
			if jobConclusion != "success" {
				state = "failure"
				description = "workflow failed"
				conclusion = "failure"
			}
			_, _ = repoStore.CreateCommitStatus(repo.Owner, repo.Name, sha, contextName, state, description, targetURL, actor)
		}
	}
	_ = repoStore.UpdateWorkflowRun(run.ID, "completed", conclusion)
	return nil
}

func ExecuteJob(ctx context.Context, repoPath, sha string, steps []Step, secrets map[string]string, artifactDest string) (string, string, []ArtifactFile) {
	return ExecuteJobWithLogCallback(ctx, repoPath, sha, steps, secrets, artifactDest, nil)
}

func ExecuteJobWithLogCallback(ctx context.Context, repoPath, sha string, steps []Step, secrets map[string]string, artifactDest string, onLog func(string)) (string, string, []ArtifactFile) {
	workdir, err := os.MkdirTemp("", "gittavern-runner-*")
	if err != nil {
		return err.Error() + "\n", "failure", nil
	}
	defer os.RemoveAll(workdir)

	var log bytes.Buffer
	emitted := 0
	if err := runLogged(ctx, &log, "", "git", "clone", "--quiet", repoPath, workdir); err != nil {
		return log.String(), "failure", nil
	}
	flushLog(&log, &emitted, secrets, onLog)
	if err := runLogged(ctx, &log, workdir, "git", "checkout", "--quiet", sha); err != nil {
		return log.String(), "failure", nil
	}
	flushLog(&log, &emitted, secrets, onLog)

	artifactWorkdir := filepath.Join(workdir, ".gittavern-artifacts")
	_ = os.MkdirAll(artifactWorkdir, 0o755)
	for _, step := range steps {
		stepName := strings.TrimSpace(step.Name)
		switch {
		case strings.TrimSpace(step.Run) != "":
			if stepName != "" {
				fmt.Fprintf(&log, "\n==> %s\n", stepName)
				flushLog(&log, &emitted, secrets, onLog)
			}
			script := expandSecrets(step.Run, secrets)
			env := expandEnvSecrets(step.Env, secrets)
			if err := runShellStep(ctx, &log, workdir, artifactWorkdir, script, env, secrets); err != nil {
				fmt.Fprintf(&log, "\nstep failed: %v\n", err)
				flushLog(&log, &emitted, secrets, onLog)
				return maskSecrets(log.String(), secrets), "failure", nil
			}
			flushLog(&log, &emitted, secrets, onLog)
		case strings.TrimSpace(step.Uses) != "":
			if isCheckoutAction(step.Uses) {
				fmt.Fprintf(&log, "\n==> %s\ncheckout already prepared\n", printableStepName(step))
				flushLog(&log, &emitted, secrets, onLog)
				continue
			}
			fmt.Fprintf(&log, "\n==> %s\nunsupported action %q skipped by local runner\n", printableStepName(step), step.Uses)
			flushLog(&log, &emitted, secrets, onLog)
		}
	}
	artifacts, err := collectArtifacts(artifactWorkdir, artifactDest)
	if err != nil {
		fmt.Fprintf(&log, "\nartifact collection failed: %v\n", err)
		return maskSecrets(log.String(), secrets), "failure", nil
	}
	if len(artifacts) > 0 {
		fmt.Fprintf(&log, "\ncollected %d artifact(s)\n", len(artifacts))
	}
	flushLog(&log, &emitted, secrets, onLog)
	return maskSecrets(log.String(), secrets), "success", artifacts
}

func flushLog(log *bytes.Buffer, emitted *int, secrets map[string]string, onLog func(string)) {
	if onLog == nil || log.Len() <= *emitted {
		return
	}
	chunk := log.String()[*emitted:]
	*emitted = log.Len()
	onLog(maskSecrets(chunk, secrets))
}

func runShellStep(ctx context.Context, log *bytes.Buffer, dir, artifactDir, script string, env map[string]string, secrets map[string]string) error {
	stepCtx, cancel := context.WithTimeout(ctx, jobTimeout)
	defer cancel()
	baseEnv := []string{"CI=1", "GITTAVERN=1", "GITTAVERN_ARTIFACTS_DIR=" + artifactDir}
	if os.Getenv("GITTAVERN_RUNNER_DOCKER") == "1" {
		baseEnv[2] = "GITTAVERN_ARTIFACTS_DIR=/workspace/.gittavern-artifacts"
	}
	cmdEnv := append(os.Environ(), baseEnv...)
	passKeys := []string{"CI", "GITTAVERN", "GITTAVERN_ARTIFACTS_DIR"}
	for key, value := range secrets {
		if strings.TrimSpace(key) != "" {
			cmdEnv = append(cmdEnv, key+"="+value)
			cmdEnv = append(cmdEnv, "GITTAVERN_SECRET_"+key+"="+value)
			passKeys = append(passKeys, key, "GITTAVERN_SECRET_"+key)
		}
	}
	for key, value := range env {
		if strings.TrimSpace(key) != "" {
			cmdEnv = append(cmdEnv, key+"="+value)
			passKeys = append(passKeys, key)
		}
	}
	cmd := shellCommand(stepCtx, dir, script, passKeys)
	cmd.Env = cmdEnv
	fmt.Fprintf(log, "$ %s\n", maskSecrets(script, secrets))
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	log.WriteString(maskSecrets(out.String(), secrets))
	if errors.Is(stepCtx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("timed out after %s", jobTimeout)
	}
	return err
}

func shellCommand(ctx context.Context, dir, script string, passKeys []string) *exec.Cmd {
	if os.Getenv("GITTAVERN_RUNNER_DOCKER") == "1" {
		image := os.Getenv("GITTAVERN_RUNNER_DOCKER_IMAGE")
		if image == "" {
			image = "alpine:3.20"
		}
		args := []string{"run", "--rm", "-v", dir + ":/workspace", "-w", "/workspace"}
		for _, key := range passKeys {
			args = append(args, "-e", key)
		}
		args = append(args, image, "sh", "-c", script)
		return exec.CommandContext(ctx, "docker", args...)
	}
	cmd := exec.CommandContext(ctx, "sh", "-c", script)
	cmd.Dir = dir
	return cmd
}

func runLogged(ctx context.Context, log *bytes.Buffer, dir, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	fmt.Fprintf(log, "$ %s %s\n", name, strings.Join(args, " "))
	log.Write(out.Bytes())
	return err
}

func collectArtifacts(sourceDir, destDir string) ([]ArtifactFile, error) {
	info, err := os.Stat(sourceDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	if !info.IsDir() {
		return nil, nil
	}
	var artifacts []ArtifactFile
	err = filepath.WalkDir(sourceDir, func(sourcePath string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(sourceDir, sourcePath)
		if err != nil {
			return err
		}
		rel = filepath.Clean(rel)
		destPath := filepath.Join(destDir, rel)
		if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
			return err
		}
		size, err := copyFile(sourcePath, destPath)
		if err != nil {
			return err
		}
		artifacts = append(artifacts, ArtifactFile{Name: filepath.ToSlash(rel), Path: destPath, Size: size})
		return nil
	})
	return artifacts, err
}

func copyFile(sourcePath, destPath string) (int64, error) {
	source, err := os.Open(sourcePath)
	if err != nil {
		return 0, err
	}
	defer source.Close()
	dest, err := os.OpenFile(destPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return 0, err
	}
	defer dest.Close()
	return io.Copy(dest, source)
}

func expandEnvSecrets(env map[string]string, secrets map[string]string) map[string]string {
	if len(env) == 0 {
		return nil
	}
	expanded := make(map[string]string, len(env))
	for key, value := range env {
		expanded[key] = expandSecrets(value, secrets)
	}
	return expanded
}

func expandSecrets(value string, secrets map[string]string) string {
	for key, secret := range secrets {
		value = strings.ReplaceAll(value, "${{ secrets."+key+" }}", secret)
		value = strings.ReplaceAll(value, "${{secrets."+key+"}}", secret)
	}
	return value
}

func maskSecrets(value string, secrets map[string]string) string {
	for _, secret := range secrets {
		if secret != "" {
			value = strings.ReplaceAll(value, secret, "***")
		}
	}
	return value
}

func sortedJobIDs(jobs map[string]job) []string {
	ids := make([]string, 0, len(jobs))
	for id := range jobs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func isCheckoutAction(value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	return value == "actions/checkout" || strings.HasPrefix(value, "actions/checkout@")
}

func printableStepName(step Step) string {
	if strings.TrimSpace(step.Name) != "" {
		return step.Name
	}
	if strings.TrimSpace(step.Uses) != "" {
		return step.Uses
	}
	return "step"
}

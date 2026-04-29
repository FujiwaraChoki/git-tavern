package gitrepo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type Branch struct {
	Name    string
	Current bool
}

type Commit struct {
	Hash    string
	Short   string
	Author  string
	Date    string
	Subject string
}

type TreeEntry struct {
	Mode string
	Type string
	Hash string
	Size string
	Name string
	Path string
}

type FileContent struct {
	Path  string
	Text  string
	Lines []string
}

type GrepMatch struct {
	Path string
	Line string
	Text string
}

type Compare struct {
	Base           string
	Head           string
	BaseHash       string
	HeadHash       string
	ShortStat      string
	Patch          string
	CanFastForward bool
}

func DefaultBranch(ctx context.Context, repoPath string) string {
	out, err := git(ctx, repoPath, "symbolic-ref", "--short", "HEAD")
	if err == nil {
		branch := strings.TrimSpace(string(out))
		if branch != "" {
			return branch
		}
	}

	branches, err := Branches(ctx, repoPath)
	if err == nil && len(branches) > 0 {
		return branches[0].Name
	}
	return "main"
}

func IsEmpty(ctx context.Context, repoPath string) bool {
	out, err := git(ctx, repoPath, "for-each-ref", "--count=1", "--format=%(refname)", "refs/heads")
	return err != nil || strings.TrimSpace(string(out)) == ""
}

func Branches(ctx context.Context, repoPath string) ([]Branch, error) {
	current := DefaultBranchNameOnly(ctx, repoPath)
	out, err := git(ctx, repoPath, "for-each-ref", "--format=%(refname:short)", "refs/heads")
	if err != nil {
		return nil, err
	}
	lines := nonEmptyLines(string(out))
	branches := make([]Branch, 0, len(lines))
	for _, line := range lines {
		branches = append(branches, Branch{Name: line, Current: line == current})
	}
	return branches, nil
}

func Commits(ctx context.Context, repoPath, ref string, limit int) ([]Commit, error) {
	if limit <= 0 {
		limit = 30
	}
	out, err := git(ctx, repoPath, "log", "--date=short", "--pretty=format:%H%x1f%h%x1f%an%x1f%ad%x1f%s", "-n", strconv.Itoa(limit), ref, "--")
	if err != nil {
		return nil, err
	}

	lines := nonEmptyLines(string(out))
	commits := make([]Commit, 0, len(lines))
	for _, line := range lines {
		parts := strings.SplitN(line, "\x1f", 5)
		if len(parts) != 5 {
			continue
		}
		commits = append(commits, Commit{
			Hash:    parts[0],
			Short:   parts[1],
			Author:  parts[2],
			Date:    parts[3],
			Subject: parts[4],
		})
	}
	return commits, nil
}

func Tree(ctx context.Context, repoPath, ref, dir string) ([]TreeEntry, error) {
	target := ref
	if dir != "" {
		target = ref + ":" + strings.Trim(dir, "/")
	}

	out, err := git(ctx, repoPath, "ls-tree", "-z", "--long", target)
	if err != nil {
		return nil, err
	}

	records := bytes.Split(out, []byte{0})
	entries := make([]TreeEntry, 0, len(records))
	for _, record := range records {
		if len(record) == 0 {
			continue
		}
		header, name, ok := bytes.Cut(record, []byte{'\t'})
		if !ok {
			continue
		}
		fields := strings.Fields(string(header))
		if len(fields) < 4 {
			continue
		}
		entryPath := string(name)
		if dir != "" {
			entryPath = strings.Trim(dir, "/") + "/" + entryPath
		}
		entries = append(entries, TreeEntry{
			Mode: fields[0],
			Type: fields[1],
			Hash: fields[2],
			Size: fields[3],
			Name: string(name),
			Path: entryPath,
		})
	}
	return entries, nil
}

func Blob(ctx context.Context, repoPath, ref, filePath string) (FileContent, error) {
	if strings.TrimSpace(filePath) == "" {
		return FileContent{}, errors.New("file path is required")
	}
	out, err := git(ctx, repoPath, "show", ref+":"+strings.Trim(filePath, "/"))
	if err != nil {
		return FileContent{}, err
	}

	text := string(out)
	return FileContent{
		Path:  filePath,
		Text:  text,
		Lines: strings.Split(strings.TrimRight(text, "\n"), "\n"),
	}, nil
}

func ListFiles(ctx context.Context, repoPath, ref string, dirs ...string) ([]string, error) {
	args := []string{"ls-tree", "-r", "--name-only", "-z", ref, "--"}
	args = append(args, dirs...)
	out, err := git(ctx, repoPath, args...)
	if err != nil {
		return nil, err
	}
	records := bytes.Split(out, []byte{0})
	files := make([]string, 0, len(records))
	for _, record := range records {
		if len(record) == 0 {
			continue
		}
		files = append(files, string(record))
	}
	return files, nil
}

func Readme(ctx context.Context, repoPath, ref string) (FileContent, bool) {
	for _, candidate := range []string{"README.md", "README", "readme.md", "Readme.md"} {
		content, err := Blob(ctx, repoPath, ref, candidate)
		if err == nil {
			return content, true
		}
	}
	return FileContent{}, false
}

func CommitPatch(ctx context.Context, repoPath, hash string) (string, error) {
	out, err := git(ctx, repoPath, "show", "--stat", "--patch", "--find-renames", "--date=iso", "--pretty=fuller", hash)
	return string(out), err
}

func CompareRefs(ctx context.Context, repoPath, base, head string) (Compare, error) {
	base = strings.TrimSpace(base)
	head = strings.TrimSpace(head)
	if base == "" || head == "" {
		return Compare{}, errors.New("base and head refs are required")
	}

	baseHash, err := RevParse(ctx, repoPath, base)
	if err != nil {
		return Compare{}, err
	}
	headHash, err := RevParse(ctx, repoPath, head)
	if err != nil {
		return Compare{}, err
	}

	patch, err := git(ctx, repoPath, "diff", "--stat", "--patch", "--find-renames", base+"..."+head)
	if err != nil {
		return Compare{}, err
	}
	stat, _ := git(ctx, repoPath, "diff", "--shortstat", base+"..."+head)
	return Compare{
		Base:           base,
		Head:           head,
		BaseHash:       baseHash,
		HeadHash:       headHash,
		ShortStat:      strings.TrimSpace(string(stat)),
		Patch:          string(patch),
		CanFastForward: IsAncestor(ctx, repoPath, base, head),
	}, nil
}

func RevParse(ctx context.Context, repoPath, ref string) (string, error) {
	out, err := git(ctx, repoPath, "rev-parse", "--verify", ref)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func IsAncestor(ctx context.Context, repoPath, ancestor, descendant string) bool {
	cmd := exec.CommandContext(ctx, "git", "--git-dir", repoPath, "merge-base", "--is-ancestor", ancestor, descendant)
	return cmd.Run() == nil
}

func FastForward(ctx context.Context, repoPath, base, head string) error {
	if !IsAncestor(ctx, repoPath, base, head) {
		return fmt.Errorf("%s cannot be fast-forwarded to %s", base, head)
	}
	headHash, err := RevParse(ctx, repoPath, head)
	if err != nil {
		return err
	}
	_, err = git(ctx, repoPath, "update-ref", "refs/heads/"+base, headHash)
	return err
}

func CanMergeCleanly(ctx context.Context, repoPath, base, head string) bool {
	cmd := exec.CommandContext(ctx, "git", "--git-dir", repoPath, "merge-tree", "--write-tree", base, head)
	return cmd.Run() == nil
}

func SquashMerge(ctx context.Context, repoPath, base, head, title, body, authorName, authorEmail string) error {
	tree, err := git(ctx, repoPath, "merge-tree", "--write-tree", base, head)
	if err != nil {
		return err
	}
	baseHash, err := RevParse(ctx, repoPath, base)
	if err != nil {
		return err
	}
	message := strings.TrimSpace(title)
	if message == "" {
		message = "Squash merge " + head + " into " + base
	}
	if strings.TrimSpace(body) != "" {
		message += "\n\n" + strings.TrimSpace(body)
	}
	cmd := exec.CommandContext(ctx, "git", "--git-dir", repoPath, "commit-tree", strings.TrimSpace(string(tree)), "-p", baseHash)
	cmd.Stdin = strings.NewReader(message)
	cmd.Env = append(os.Environ(), authorEnv(authorName, authorEmail)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git commit-tree failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	_, err = git(ctx, repoPath, "update-ref", "refs/heads/"+base, strings.TrimSpace(string(out)))
	return err
}

func RebaseMerge(ctx context.Context, repoPath, base, head string) error {
	temp, err := os.MkdirTemp("", "gittavern-rebase-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	if out, err := exec.CommandContext(ctx, "git", "clone", "--quiet", repoPath, temp).CombinedOutput(); err != nil {
		return fmt.Errorf("clone for rebase failed: %s", strings.TrimSpace(string(out)))
	}
	if out, err := exec.CommandContext(ctx, "git", "-C", temp, "checkout", "--quiet", head).CombinedOutput(); err != nil {
		return fmt.Errorf("checkout for rebase failed: %s", strings.TrimSpace(string(out)))
	}
	if out, err := exec.CommandContext(ctx, "git", "-C", temp, "rebase", base).CombinedOutput(); err != nil {
		return fmt.Errorf("rebase failed: %s", strings.TrimSpace(string(out)))
	}
	if out, err := exec.CommandContext(ctx, "git", "-C", temp, "push", "--quiet", "origin", "HEAD:refs/heads/"+base).CombinedOutput(); err != nil {
		return fmt.Errorf("rebase push failed: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

func authorEnv(name, email string) []string {
	name = strings.TrimSpace(name)
	email = strings.TrimSpace(email)
	if name == "" {
		name = "GitTavern"
	}
	if email == "" {
		email = "noreply@gittavern.local"
	}
	return []string{
		"GIT_AUTHOR_NAME=" + name,
		"GIT_AUTHOR_EMAIL=" + email,
		"GIT_COMMITTER_NAME=" + name,
		"GIT_COMMITTER_EMAIL=" + email,
	}
}

func ShortStat(ctx context.Context, repoPath, ref string) string {
	out, err := git(ctx, repoPath, "diff", "--shortstat", ref+"~1", ref)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func LastUpdated(ctx context.Context, repoPath, ref string) string {
	out, err := git(ctx, repoPath, "log", "-1", "--format=%cI", ref)
	if err != nil {
		return ""
	}
	value := strings.TrimSpace(string(out))
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return value
	}
	return parsed.Format("Jan 2, 2006 15:04")
}

func Grep(ctx context.Context, repoPath, ref, query string, limit int) ([]GrepMatch, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 50
	}
	out, err := git(ctx, repoPath, "grep", "-n", "-I", "--fixed-strings", query, ref, "--")
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 1 {
			return nil, nil
		}
		return nil, err
	}
	lines := nonEmptyLines(string(out))
	matches := make([]GrepMatch, 0, min(limit, len(lines)))
	for _, line := range lines {
		if len(matches) >= limit {
			break
		}
		parts := strings.SplitN(line, ":", 4)
		if len(parts) != 4 {
			continue
		}
		matches = append(matches, GrepMatch{
			Path: strings.TrimPrefix(parts[1], ref+":"),
			Line: parts[2],
			Text: parts[3],
		})
	}
	return matches, nil
}

func DefaultBranchNameOnly(ctx context.Context, repoPath string) string {
	out, err := git(ctx, repoPath, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func git(ctx context.Context, repoPath string, args ...string) ([]byte, error) {
	fullArgs := append([]string{"--git-dir", repoPath}, args...)
	cmd := exec.CommandContext(ctx, "git", fullArgs...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("git %s failed: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return out, nil
}

func nonEmptyLines(value string) []string {
	raw := strings.Split(value, "\n")
	lines := make([]string, 0, len(raw))
	for _, line := range raw {
		line = strings.TrimSpace(line)
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

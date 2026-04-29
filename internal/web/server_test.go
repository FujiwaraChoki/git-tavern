package web

import "testing"

func TestCleanGitPathHandlesDoubleEscapedSlash(t *testing.T) {
	got := cleanGitPath("app%2Fmain.go")
	if got != "app/main.go" {
		t.Fatalf("cleanGitPath() = %q, want app/main.go", got)
	}
}

func TestRepoPathURLBuildsSingleEscapedPath(t *testing.T) {
	got := string(repoPathURL("/r/acme/demo", "blob", "main", "app/main.go"))
	want := "/r/acme/demo/blob?path=app%2Fmain.go&ref=main"
	if got != want {
		t.Fatalf("repoPathURL() = %q, want %q", got, want)
	}
}

func TestParseGitHTTPPath(t *testing.T) {
	owner, name, pathInfo, ok := parseGitHTTPPath("/git/acme/demo.git/info/refs")
	if !ok {
		t.Fatal("parseGitHTTPPath() ok = false")
	}
	if owner != "acme" || name != "demo" || pathInfo != "/acme/demo.git/info/refs" {
		t.Fatalf("parseGitHTTPPath() = (%q, %q, %q), want acme demo /acme/demo.git/info/refs", owner, name, pathInfo)
	}
}

func TestValidateProfilePictureURL(t *testing.T) {
	valid := []string{"", "https://example.com/avatar.png", "http://example.com/avatar.jpg"}
	for _, raw := range valid {
		if err := validateProfilePictureURL(raw); err != nil {
			t.Fatalf("validateProfilePictureURL(%q) error = %v", raw, err)
		}
	}

	invalid := []string{"avatar.png", "ftp://example.com/avatar.png", "javascript:alert(1)"}
	for _, raw := range invalid {
		if err := validateProfilePictureURL(raw); err == nil {
			t.Fatalf("validateProfilePictureURL(%q) error = nil, want error", raw)
		}
	}
}

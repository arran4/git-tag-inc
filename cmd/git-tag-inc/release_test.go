package main

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arran4/git-tag-inc"
)

// This integration test exercises the real Git transport, including annotated
// tags and push.followTags. Git is required; no network remote is used.
func TestReleaseRemoteNativeGit(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	remote := filepath.Join(dir, "remote.git")
	local := filepath.Join(dir, "local")
	git := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git(dir, "init", "--bare", remote)
	git(dir, "init", "-b", "release/next", local)
	git(local, "config", "user.name", "Test")
	git(local, "config", "user.email", "test@example.invalid")
	git(local, "commit", "--allow-empty", "-m", "first")
	first := git(local, "rev-parse", "HEAD")
	git(local, "remote", "add", "upstream", remote)
	git(local, "push", "upstream", "HEAD:refs/heads/release/next")
	git(local, "tag", "-a", "v0.1.0", "-m", "annotated")
	git(local, "push", "upstream", "refs/tags/v0.1.0")
	git(local, "tag", "-a", "local-only", "-m", "must not be pushed")
	git(local, "config", "push.followTags", "true")
	g := nativeReleaseGit(local)
	req := releaseRequest{
		remote: "upstream", branch: "release/next", commit: first,
		flags: gittaginc.CommandsToFlags([]string{"patch"}, "legacy"), stable: true, prepare: true, dry: true,
	}
	assertTag := func(req releaseRequest, want string) {
		t.Helper()
		got, err := g.release(ctx, req)
		if err != nil || got != want {
			t.Fatalf("release = %q, %v; want %q", got, err, want)
		}
	}
	assertTag(req, "v0.1.1")
	tags, err := g.remoteTags(ctx, req.remote)
	if err != nil || tags["v0.1.1"] != "" {
		t.Fatalf("dry run mutated remote: %v, %v", tags, err)
	}
	req.dry = false
	assertTag(req, "v0.1.1")
	tags, err = g.remoteTags(ctx, req.remote)
	if err != nil || tags["v0.1.1"] != first || tags["local-only"] != "" {
		t.Fatalf("wrong remote tag: %v, %v", tags, err)
	}
	req.flags = gittaginc.CmdFlags{}
	req.existing = "0.1.0"
	assertTag(req, "v0.1.0") // annotated recovery
	req.existing = "v0.1.1"
	assertTag(req, "v0.1.1") // lightweight recovery
	if got := git(local, "tag", "--list", "v0.1.1"); got != "" {
		t.Fatalf("created a local tag: %q", got)
	}
}

func TestReleaseRemoteTransaction(t *testing.T) {
	first := strings.Repeat("a", 40)
	second := strings.Repeat("b", 40)
	annotated := strings.Repeat("c", 40)
	refs := annotated + "\trefs/tags/v0.1.0\n" + first + "\trefs/tags/v0.1.0^{}"
	tests := []struct {
		name, branchTarget, tags, existing, selected, want string
		tagErr                                             error
	}{
		{name: "stable dry run", branchTarget: first, tags: refs, want: "v0.1.1"},
		{name: "annotated recovery", branchTarget: first, tags: refs, existing: "0.1.0", want: "v0.1.0"},
		{name: "missing recovery", branchTarget: first, tags: refs, existing: "v9.0.0"},
		{name: "wrong recovery commit", branchTarget: first, tags: second + "\trefs/tags/v0.1.0", existing: "v0.1.0"},
		{name: "stale branch", branchTarget: second, tags: refs},
		{name: "query failure", branchTarget: first, tagErr: errors.New("remote unavailable")},
		{name: "orphan peeled tag", branchTarget: first, tags: first + "\trefs/tags/v0.1.0^{}"},
		{name: "malformed tag response", branchTarget: first, tags: "invalid"},
		{name: "selected tag belongs to another commit", branchTarget: first, tags: second + "\trefs/tags/v0.1.1", selected: "v0.1.1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := releaseGit{run: func(_ context.Context, args ...string) (string, error) {
				switch strings.Join(args, " ") {
				case "remote get-url --all upstream":
					return "remote", nil
				case "check-ref-format refs/heads/release/next":
					return "", nil
				case "rev-parse --verify HEAD^{commit}":
					return first, nil
				case "ls-remote --heads --refs -- upstream refs/heads/release/next":
					return tt.branchTarget + "\trefs/heads/release/next", nil
				case "ls-remote --tags -- upstream":
					return tt.tags, tt.tagErr
				default:
					t.Fatalf("unexpected Git command %v", args)
					return "", nil
				}
			}}
			got, err := g.release(context.Background(), releaseRequest{
				remote: "upstream", branch: "release/next", commit: first,
				flags: gittaginc.CommandsToFlags([]string{"patch"}, "legacy"), stable: true, prepare: true, dry: true,
				existing: tt.existing, selected: tt.selected,
			})
			if tt.want == "" {
				if err == nil {
					t.Fatal("expected release to fail")
				}
			} else if err != nil || got != tt.want {
				t.Fatalf("release = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

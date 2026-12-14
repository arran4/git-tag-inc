package main

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/arran4/git-tag-inc"
)

func TestReleaseRemoteTransaction(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("native Git unavailable")
	}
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
	g := releaseGit{dir: local}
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
	req.existing = "v9.0.0"
	if _, err := g.release(ctx, req); err == nil {
		t.Fatal("accepted missing recovery tag")
	}
	git(local, "commit", "--allow-empty", "-m", "second")
	second := git(local, "rev-parse", "HEAD")
	req.commit = second
	req.existing = ""
	req.flags = gittaginc.CommandsToFlags([]string{"patch"}, "legacy")
	if _, err := g.release(ctx, req); err == nil {
		t.Fatal("accepted stale remote branch")
	}
	git(local, "push", "upstream", "HEAD:refs/heads/release/next")
	req.existing = "v0.1.0"
	req.flags = gittaginc.CmdFlags{}
	if _, err := g.release(ctx, req); err == nil {
		t.Fatal("recovered tag pointing to different commit")
	}
}

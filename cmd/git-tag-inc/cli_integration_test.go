//go:build integration

package main

import (
	"context"
	"embed"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/arran4/git-tag-inc"
	"github.com/arran4/git-tag-inc/internal/clitest"
)

// This integration test exercises the real Git transport, including annotated
// tags and push.followTags. Git is required; no network remote is used.
func TestReleaseRemoteNativeGit(t *testing.T) {
	isolateGit(t)
	ctx := t.Context()
	dir := t.TempDir()
	remote := filepath.Join(dir, "remote.git")
	local := filepath.Join(dir, "local")
	git := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git(dir, "init", "--template=", "--bare", remote)
	git(dir, "init", "--template=", "-b", "release/next", local)
	git(local, "config", "user.name", "Test")
	git(local, "config", "user.email", "test@example.invalid")
	git(local, "commit", "--allow-empty", "-m", "previous")
	previous := git(local, "rev-parse", "HEAD")
	git(local, "commit", "--allow-empty", "-m", "release candidate")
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

	// Add a competing tag after the release has read the remote tags and checked
	// the branch, immediately before handing the push to native Git.
	racing := releaseGit{run: func(ctx context.Context, args ...string) (string, error) {
		if args[0] == "push" {
			git(remote, "tag", "v0.1.2", previous)
		}
		return g.run(ctx, args...)
	}}
	req.existing = ""
	req.selected = "v0.1.2"
	if got, err := racing.release(ctx, req); err == nil || got != "" {
		t.Fatalf("release with a competing tag = %q, %v; want an error", got, err)
	}
	if got := git(remote, "rev-parse", "refs/tags/v0.1.2"); got != previous {
		t.Fatalf("competing tag points to %q, want %q", got, previous)
	}
}

//go:embed testdata/cli-exec/*/*.txtar
var executableFixtures embed.FS

func TestCLIExecutables(t *testing.T) {
	dir := t.TempDir()
	inc := buildCLI(t, dir, "git-tag-inc", ".")
	cmp := buildCLI(t, dir, "git-tag-cmp", "../git-tag-cmp")
	isolateGit(t)

	for _, executable := range []struct {
		name, path string
	}{{"inc", inc}, {"cmp", cmp}} {
		t.Run(executable.name, func(t *testing.T) {
			clitest.Run(t, executableFixtures, "testdata/cli-exec/"+executable.name+"/*.txtar",
				func(t *testing.T, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
					cmd := exec.CommandContext(t.Context(), executable.path, args...)
					cmd.Dir = dir
					cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
					err := cmd.Run()
					if err == nil {
						return 0
					}
					var exitErr *exec.ExitError
					if !errors.As(err, &exitErr) {
						t.Fatalf("run %s: %v", executable.name, err)
					}
					return exitErr.ExitCode()
				})
		})
	}
}

func buildCLI(t *testing.T, dir, name, pkg string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	binary := filepath.Join(dir, name)
	build := exec.CommandContext(t.Context(), "go", "build", "-buildvcs=false", "-mod=readonly", "-o", binary, pkg)
	build.Env = append(os.Environ(), "GOPROXY=off", "GOTOOLCHAIN=local")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build %s: %v\n%s", pkg, err, output)
	}
	return binary
}

func isolateGit(t *testing.T) {
	t.Helper()
	// Remove overrides such as GIT_DIR and GIT_CONFIG_COUNT for the subprocess
	// environment used by nativeReleaseGit, and restore them after the test.
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(strings.ToUpper(key), "GIT_") {
			t.Setenv(key, "")
			if err := os.Unsetenv(key); err != nil {
				t.Fatal(err)
			}
		}
	}
	home := t.TempDir()
	globalConfig := filepath.Join(home, "gitconfig")
	if err := os.WriteFile(globalConfig, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("GIT_CONFIG_GLOBAL", globalConfig)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
}

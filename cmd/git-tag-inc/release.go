package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/arran4/git-tag-inc"
)

var (
	fullCommit = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
	remoteName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)
)

// releaseGit uses the configured native Git transport and credentials. It does
// not change the existing go-git implementation of ordinary local tagging.
type releaseGit struct {
	run func(context.Context, ...string) (string, error)
}

func nativeReleaseGit(dir string) releaseGit {
	return releaseGit{run: func(ctx context.Context, args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		out, err := cmd.Output()
		if err != nil {
			return "", fmt.Errorf("git %s: %w", args[0], err)
		}
		return strings.TrimSpace(string(out)), nil
	}}
}

func (g releaseGit) remote(ctx context.Context, remote string, writing bool) error {
	if !remoteName.MatchString(remote) {
		return fmt.Errorf("expected a configured Git remote name")
	}
	fetch, err := g.run(ctx, "remote", "get-url", "--all", remote)
	if err != nil {
		return err
	}
	if !writing {
		return nil
	}
	push, err := g.run(ctx, "remote", "get-url", "--push", "--all", remote)
	if err != nil {
		return err
	}
	if fetch == "" || fetch != push || strings.Contains(fetch, "\n") {
		return fmt.Errorf("release preparation requires one matching fetch and push URL")
	}
	return nil
}

func (g releaseGit) verifyBranch(ctx context.Context, remote, branch, commit string) error {
	if !fullCommit.MatchString(commit) || branch == "" {
		return fmt.Errorf("an authoritative branch and full commit hash are required")
	}
	ref := "refs/heads/" + branch
	if _, err := g.run(ctx, "check-ref-format", ref); err != nil {
		return fmt.Errorf("invalid branch: %w", err)
	}
	head, err := g.run(ctx, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return err
	}
	if head != commit {
		return fmt.Errorf("HEAD is %s, expected %s", head, commit)
	}
	result, err := g.run(ctx, "ls-remote", "--heads", "--refs", "--", remote, ref)
	if err != nil {
		return err
	}
	fields := strings.Fields(result)
	if len(fields) != 2 || fields[0] != commit || fields[1] != ref {
		return fmt.Errorf("remote branch %s no longer points to validated commit %s", branch, commit)
	}
	return nil
}

// remoteTags returns the peeled target of annotated tags, or the direct target
// of lightweight tags. A remote query failure is never treated as absence.
func (g releaseGit) remoteTags(ctx context.Context, remote string) (map[string]string, error) {
	result, err := g.run(ctx, "ls-remote", "--tags", "--", remote)
	if err != nil {
		return nil, err
	}
	tags := make(map[string]string)
	peeled := make(map[string]string)
	for _, line := range strings.Split(result, "\n") {
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 || !fullCommit.MatchString(fields[0]) || !strings.HasPrefix(fields[1], "refs/tags/") {
			return nil, fmt.Errorf("unexpected remote tag response")
		}
		name := strings.TrimPrefix(fields[1], "refs/tags/")
		if strings.HasSuffix(name, "^{}") {
			peeled[strings.TrimSuffix(name, "^{}")] = fields[0]
		} else {
			tags[name] = fields[0]
		}
	}
	for name, commit := range peeled {
		if _, ok := tags[name]; !ok {
			return nil, fmt.Errorf("peeled tag %q has no remote reference", name)
		}
		tags[name] = commit
	}
	return tags, nil
}

type releaseRequest struct {
	remote, branch, commit, existing, selected string
	flags                                      gittaginc.CmdFlags
	stable, allowBackwards, skipForwards       bool
	prepare, dry                               bool
}

func (g releaseGit) release(ctx context.Context, req releaseRequest) (string, error) {
	if err := g.remote(ctx, req.remote, req.prepare && !req.dry && req.existing == ""); err != nil {
		return "", err
	}
	if req.prepare || req.existing != "" || req.selected != "" {
		if err := g.verifyBranch(ctx, req.remote, req.branch, req.commit); err != nil {
			return "", err
		}
	}
	tags, err := g.remoteTags(ctx, req.remote)
	if err != nil {
		return "", err
	}
	var tag string
	if req.existing != "" {
		tag = "v" + strings.TrimPrefix(req.existing, "v")
		if _, err := gittaginc.ParseTag(tag); err != nil {
			return "", fmt.Errorf("invalid recovery tag: %w", err)
		}
		if tags[tag] != req.commit {
			return "", fmt.Errorf("recovery tag %q does not exist at validated commit", tag)
		}
		return tag, nil
	}
	names := make([]string, 0, len(tags))
	for name := range tags {
		names = append(names, name)
	}
	if req.selected != "" {
		tag = "v" + strings.TrimPrefix(req.selected, "v")
		if _, err := gittaginc.ParseTag(tag); err != nil {
			return "", fmt.Errorf("invalid selected tag: %w", err)
		}
	} else {
		var planned *gittaginc.Tag
		if req.stable {
			planned, err = gittaginc.PlanRelease(names, req.flags, req.allowBackwards, req.skipForwards)
		} else {
			planned = gittaginc.HighestTag(names, req.flags.Mode, false)
			err = planned.Increment(req.flags, req.allowBackwards, req.skipForwards)
		}
		if err != nil {
			return "", err
		}
		tag = planned.String()
	}
	if req.prepare {
		if target, exists := tags[tag]; exists && target != req.commit {
			return "", fmt.Errorf("tag %q already points to a different commit", tag)
		}
	}
	if !req.prepare || req.dry {
		return tag, nil
	}
	if _, err := g.run(ctx, "check-ref-format", "refs/tags/"+tag); err != nil {
		return "", err
	}
	if err := g.verifyBranch(ctx, req.remote, req.branch, req.commit); err != nil {
		return "", err
	}
	// Push exactly one lightweight tag without force or a local tag side effect.
	// An already-created annotated or lightweight tag is accepted only when its
	// peeled target matches the requested commit.
	if target, exists := tags[tag]; exists {
		if target != req.commit {
			return "", fmt.Errorf("tag %q already points to a different commit", tag)
		}
		return tag, nil
	}
	_, pushErr := g.run(ctx, "push", "--no-follow-tags", "--recurse-submodules=no", "--", req.remote, req.commit+":refs/tags/"+tag)
	verified, verifyErr := g.remoteTags(ctx, req.remote)
	if verifyErr != nil {
		return "", errors.Join(pushErr, verifyErr)
	}
	if verified[tag] != req.commit {
		return "", errors.Join(pushErr, fmt.Errorf("remote tag %q does not resolve to validated commit", tag))
	}
	return tag, nil
}

func runRemoteRelease(req releaseRequest, stdout io.Writer) error {
	if req.remote == "" {
		return fmt.Errorf("remote release options require --remote")
	}
	if !req.prepare && !req.dry && req.existing == "" {
		return fmt.Errorf("remote operations require --push or --print-version-only")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	tag, err := nativeReleaseGit("").release(ctx, req)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, tag)
	return err
}

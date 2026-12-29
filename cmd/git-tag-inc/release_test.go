package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/arran4/git-tag-inc"
)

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

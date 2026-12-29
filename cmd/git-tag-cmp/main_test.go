package main

import (
	"embed"
	"io"
	"testing"

	"github.com/arran4/git-tag-inc/internal/clitest"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/storage/memory"
)

//go:embed testdata/cli/*.txtar
var cliFixtures embed.FS

func TestRun(t *testing.T) {
	clitest.Run(t, cliFixtures, "testdata/cli/*.txtar", func(_ *testing.T, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
		return run(args, stdin, stdout, stderr)
	})
}

func TestFindHighestVersionTag(t *testing.T) {
	storage := memory.NewStorage()
	repo, err := git.Init(storage, nil)
	if err != nil {
		t.Fatal(err)
	}
	hash := plumbing.NewHash("1111111111111111111111111111111111111111")
	for _, version := range []string{"v1.0.0", "not-a-version", "v2.0.0", "v1.9.0"} {
		if err := storage.SetReference(plumbing.NewHashReference(plumbing.NewTagReferenceName(version), hash)); err != nil {
			t.Fatal(err)
		}
	}
	highest, err := findHighestVersionTag(repo)
	if err != nil {
		t.Fatal(err)
	}
	if highest == nil || highest.String() != "v2.0.0" {
		t.Fatalf("highest = %v, want v2.0.0", highest)
	}
}

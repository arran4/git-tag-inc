package main

import (
	"os"
	"testing"

	"fortio.org/testscript"
	"github.com/arran4/git-tag-inc/internal/clitest"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/storage/memory"
)

func TestMain(m *testing.M) {
	os.Exit(testscript.RunMain(m, map[string]func() int{
		"git-tag-cmp": func() int { main(); return 0 },
	}))
}

func TestRun(t *testing.T) {
	testscript.Run(t, testscript.Params{
		Dir:                 "testdata/cli",
		Cmds:                clitest.Commands(),
		RequireUniqueNames:  true,
		RequireExplicitExec: true,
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

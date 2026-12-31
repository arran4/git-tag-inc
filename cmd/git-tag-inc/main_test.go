// Copyright (c) 2025, Arran Ubels
// All rights reserved.
//
// This source code is licensed under the BSD-style license found in the
// LICENSE file in the root directory of this source tree.

package main

import (
	"bytes"
	"errors"
	"log"
	"testing"

	"github.com/go-git/go-git/v5"
)

func TestUsage(t *testing.T) {
	tests := []struct {
		name string
	}{
		{name: "run once"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			Usage()
		})
	}
}

func TestOpenRepository_NoGitRepo(t *testing.T) {
	var stderr bytes.Buffer
	repo, err := openRepository(t.TempDir(), log.New(&stderr, "", 0))
	if repo != nil || !errors.Is(err, git.ErrRepositoryNotExists) {
		t.Fatalf("openRepository = %v, %v; want ErrRepositoryNotExists", repo, err)
	}
	const want = "Error: repository does not exist. Are you in a git repository?\n"
	if got := stderr.String(); got != want {
		t.Errorf("stderr = %q, want %q", got, want)
	}
}

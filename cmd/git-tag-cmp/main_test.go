package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/storage/memory"
)

func TestRun(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		stdin    string
		expected int
		out      string
	}{
		{"less_than_true", []string{"v1.0.0<v2.0.0"}, "", 0, "true\n"},
		{"less_than_false", []string{"v2.0.0<v1.0.0"}, "", 1, "false\n"},
		{"less_than_equal_true1", []string{"v1.0.0<=v2.0.0"}, "", 0, "true\n"},
		{"less_than_equal_true2", []string{"v1.0.0<=v1.0.0"}, "", 0, "true\n"},
		{"less_than_equal_false", []string{"v2.0.0<=v1.0.0"}, "", 1, "false\n"},
		{"greater_than_true", []string{"v2.0.0>v1.0.0"}, "", 0, "true\n"},
		{"greater_than_false", []string{"v1.0.0>v2.0.0"}, "", 1, "false\n"},
		{"greater_than_equal_true1", []string{"v2.0.0>=v1.0.0"}, "", 0, "true\n"},
		{"greater_than_equal_true2", []string{"v1.0.0>=v1.0.0"}, "", 0, "true\n"},
		{"greater_than_equal_false", []string{"v1.0.0>=v2.0.0"}, "", 1, "false\n"},
		{"equal_true", []string{"v1.0.0==v1.0.0"}, "", 0, "true\n"},
		{"equal_false", []string{"v1.0.0==v2.0.0"}, "", 1, "false\n"},
		{"not_equal_true", []string{"v1.0.0!=v2.0.0"}, "", 0, "true\n"},
		{"not_equal_false", []string{"v1.0.0!=v1.0.0"}, "", 1, "false\n"},

		{"bash_lt_true", []string{"v1.0.0", "-lt", "v2.0.0"}, "", 0, "true\n"},
		{"bash_le_true", []string{"v1.0.0", "-le", "v2.0.0"}, "", 0, "true\n"},
		{"bash_gt_true", []string{"v2.0.0", "-gt", "v1.0.0"}, "", 0, "true\n"},
		{"bash_ge_true", []string{"v2.0.0", "-ge", "v1.0.0"}, "", 0, "true\n"},
		{"bash_eq_true", []string{"v1.0.0", "-eq", "v1.0.0"}, "", 0, "true\n"},
		{"bash_ne_true", []string{"v1.0.0", "-ne", "v2.0.0"}, "", 0, "true\n"},

		{"word_lt_true", []string{"v1.0.0", "lt", "v2.0.0"}, "", 0, "true\n"},
		{"word_le_true", []string{"v1.0.0", "le", "v2.0.0"}, "", 0, "true\n"},
		{"word_gt_true", []string{"v2.0.0", "gt", "v1.0.0"}, "", 0, "true\n"},
		{"word_ge_true", []string{"v2.0.0", "ge", "v1.0.0"}, "", 0, "true\n"},
		{"word_eq_true", []string{"v1.0.0", "eq", "v1.0.0"}, "", 0, "true\n"},
		{"word_ne_true", []string{"v1.0.0", "ne", "v2.0.0"}, "", 0, "true\n"},

		{"full_word_lessthan_true", []string{"v1.0.0", "lessthan", "v2.0.0"}, "", 0, "true\n"},
		{"full_word_less-than_true", []string{"v1.0.0", "less-than", "v2.0.0"}, "", 0, "true\n"},
		{"full_word_lessthanorequal_true", []string{"v1.0.0", "lessthanorequal", "v2.0.0"}, "", 0, "true\n"},
		{"full_word_less-than-or-equal_true", []string{"v1.0.0", "less-than-or-equal", "v2.0.0"}, "", 0, "true\n"},
		{"full_word_greaterthan_true", []string{"v2.0.0", "greaterthan", "v1.0.0"}, "", 0, "true\n"},
		{"full_word_greater-than_true", []string{"v2.0.0", "greater-than", "v1.0.0"}, "", 0, "true\n"},
		{"full_word_greaterthanorequal_true", []string{"v2.0.0", "greaterthanorequal", "v1.0.0"}, "", 0, "true\n"},
		{"full_word_greater-than-or-equal_true", []string{"v2.0.0", "greater-than-or-equal", "v1.0.0"}, "", 0, "true\n"},
		{"full_word_equal_true", []string{"v1.0.0", "equal", "v1.0.0"}, "", 0, "true\n"},
		{"full_word_equals_true", []string{"v1.0.0", "equals", "v1.0.0"}, "", 0, "true\n"},
		{"full_word_notequal_true", []string{"v1.0.0", "notequal", "v2.0.0"}, "", 0, "true\n"},
		{"full_word_not-equal_true", []string{"v1.0.0", "not-equal", "v2.0.0"}, "", 0, "true\n"},

		{"spaced_args", []string{"v1.0.0", "<=", "v2.0.0"}, "", 0, "true\n"},

		{"stdin", []string{}, "v1.0.0 < v2.0.0", 0, "true\n"},
		{"stdin_bash_ops", []string{}, "v1.0.0 -le v2.0.0", 0, "true\n"},
		{"stdin_word_ops", []string{}, "v1.0.0 le v2.0.0", 0, "true\n"},
		{"stdin_full_word_ops", []string{}, "v1.0.0 less-than-or-equal v2.0.0", 0, "true\n"},

		{"invalid_format", []string{"v1.0.0v2.0.0"}, "", 2, "Invalid format. Expected <tag1> <op> <tag2>\n"},
		{"invalid_tag1", []string{"invalid<v1.0.0"}, "", 2, "Invalid tag or path: invalid\n"},
		{"invalid_tag2", []string{"v1.0.0<invalid"}, "", 2, "Invalid tag or path: invalid\n"},
		{"no_input", nil, "", 2, "Usage: git-tag-cmp <tag1> <op> <tag2>\n"},
		{"args_take_priority", []string{"v1.0.0", "<", "v2.0.0"}, "invalid", 0, "true\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if got := run(tc.args, strings.NewReader(tc.stdin), &stdout, &stderr); got != tc.expected {
				t.Errorf("exit code = %d, want %d", got, tc.expected)
			}
			wantStdout, wantStderr := tc.out, ""
			if tc.expected == 2 {
				wantStdout, wantStderr = "", tc.out
			}
			if got := stdout.String(); got != wantStdout {
				t.Errorf("stdout = %q, want %q", got, wantStdout)
			}
			if got := stderr.String(); got != wantStderr {
				t.Errorf("stderr = %q, want %q", got, wantStderr)
			}
		})
	}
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

// Package clitest runs readable, embedded TXTAR command-line fixtures.
// It compares each stream and the exit status independently.
package clitest

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"io/fs"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"
)

type fixture struct {
	args                  []string
	stdin, stdout, stderr []byte
	status                int
}

// Run executes fixtures matching pattern. invoke is either an in-process CLI
// runner or an explicitly enabled executable integration adapter.
func Run(t *testing.T, corpus fs.FS, pattern string, invoke func(*testing.T, []string, io.Reader, io.Writer, io.Writer) int) {
	t.Helper()
	names, err := fs.Glob(corpus, pattern)
	if err != nil || len(names) == 0 {
		t.Fatalf("find CLI fixtures matching %q: %v (found %d)", pattern, err, len(names))
	}
	for _, name := range names {
		t.Run(strings.TrimSuffix(name, ".txtar"), func(t *testing.T) {
			raw, err := fs.ReadFile(corpus, name)
			if err != nil {
				t.Fatal(err)
			}
			tc, err := load(raw)
			if err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			status := invoke(t, tc.args, bytes.NewReader(tc.stdin), &stdout, &stderr)
			if status != tc.status {
				t.Errorf("status = %d, want %d", status, tc.status)
			}
			if !bytes.Equal(stdout.Bytes(), tc.stdout) {
				t.Errorf("stdout = %q, want %q", stdout.Bytes(), tc.stdout)
			}
			if !bytes.Equal(stderr.Bytes(), tc.stderr) {
				t.Errorf("stderr = %q, want %q", stderr.Bytes(), tc.stderr)
			}
		})
	}
}

// load accepts literal streams by default; .quote and .base64 unwrap exact
// bytes before interpreting their logical filename. Omitted streams are
// empty, omitted status is zero. args.txt is one literal argv per line.
func load(raw []byte) (fixture, error) {
	var tc fixture
	seen := map[string]bool{}
	for _, f := range txtar.Parse(raw).Files {
		name, data, err := unwrap(f.Name, f.Data)
		if err != nil {
			return fixture{}, fmt.Errorf("%s: %w", f.Name, err)
		}
		if seen[name] {
			return fixture{}, fmt.Errorf("duplicate fixture entry %q", name)
		}
		seen[name] = true
		switch name {
		case "args.txt":
			if len(data) != 0 {
				tc.args = strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
			}
		case "STDIN.txt":
			tc.stdin = data
		case "STDOUT.txt":
			tc.stdout = data
		case "STDERR.txt":
			tc.stderr = data
		case "STATUS":
			s := strings.TrimSuffix(string(data), "\n")
			if s == "" || strings.ContainsFunc(s, func(r rune) bool { return r < '0' || r > '9' }) {
				return fixture{}, fmt.Errorf("invalid exit status %q", s)
			}
			n, err := strconv.ParseUint(s, 10, 8)
			if err != nil {
				return fixture{}, fmt.Errorf("invalid exit status %q: %w", s, err)
			}
			tc.status = int(n)
		default:
			return fixture{}, fmt.Errorf("unknown fixture entry %q", name)
		}
	}
	return tc, nil
}

func unwrap(name string, data []byte) (string, []byte, error) {
	for {
		if n, ok := strings.CutSuffix(name, ".quote"); ok {
			s, err := strconv.Unquote(strings.TrimSpace(string(data)))
			if err != nil {
				return "", nil, err
			}
			name, data = n, []byte(s)
		} else if n, ok := strings.CutSuffix(name, ".base64"); ok {
			b, err := base64.StdEncoding.Strict().DecodeString(strings.TrimSpace(string(data)))
			if err != nil {
				return "", nil, err
			}
			name, data = n, b
		} else {
			return name, data, nil
		}
	}
}

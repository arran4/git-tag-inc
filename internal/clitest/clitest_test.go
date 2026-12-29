package clitest

import (
	"bytes"
	"slices"
	"testing"
)

func TestLoad(t *testing.T) {
	tc, err := load([]byte("test: literal argv and exact streams\n-- args.txt --\na b\n<\n\n-- STDIN.txt --\nhello\n-- STDOUT.txt.quote --\n\"first\\r\\nlast\"\n-- STDERR.txt.base64 --\nAP8K\n-- STATUS --\n2\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tc.args, []string{"a b", "<", ""}) {
		t.Errorf("argv = %q", tc.args)
	}
	if !bytes.Equal(tc.stdin, []byte("hello\n")) || !bytes.Equal(tc.stdout, []byte("first\r\nlast")) || !bytes.Equal(tc.stderr, []byte{0, 255, '\n'}) || tc.status != 2 {
		t.Fatalf("decoded fixture = %#v", tc)
	}
	tc, err = load([]byte("test: all defaults\n"))
	if err != nil || len(tc.args)+len(tc.stdin)+len(tc.stdout)+len(tc.stderr)+tc.status != 0 {
		t.Fatalf("default fixture = %#v, %v", tc, err)
	}
	tc, err = load([]byte("-- STDOUT.txt.quote.base64 --\nImhlbGxvIg==\n"))
	if err != nil || !bytes.Equal(tc.stdout, []byte("hello")) {
		t.Fatalf("nested encoding = %q, %v", tc.stdout, err)
	}
	tc, err = load([]byte("-- STDOUT.txt --\n-- STDERR.txt.quote --\n\"\"\n"))
	if err != nil || len(tc.stdout)+len(tc.stderr) != 0 {
		t.Fatalf("explicit empty streams = %#v, %v", tc, err)
	}
}

func TestLoadRejectsInvalidFixtures(t *testing.T) {
	for name, raw := range map[string]string{
		"duplicate":       "-- STDOUT.txt --\nx\n-- STDOUT.txt.quote --\n\"x\"\n",
		"duplicate plain": "-- STATUS --\n1\n-- STATUS --\n2\n",
		"unknown codec":   "-- STDOUT.txt.hex --\n00\n",
		"bad quote":       "-- STDIN.txt.quote --\nnot quoted\n",
		"bad base64":      "-- STDERR.txt.base64 --\n%%%\n",
		"unknown name":    "-- other.txt --\nx\n",
		"traversal":       "-- ../STDOUT.txt --\nx\n",
		"bad status":      "-- STATUS --\n+1\n",
		"negative status": "-- STATUS --\n-1\n",
		"empty status":    "-- STATUS --\n",
		"excess status":   "-- STATUS --\n256\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := load([]byte(raw)); err == nil {
				t.Fatalf("invalid fixture accepted: %q", raw)
			}
		})
	}
}

// Package clitest provides two small Fortio testscript commands for contracts
// not covered by the built-in exec and stdin commands.
package clitest

import (
	"errors"
	"os"
	"os/exec"
	"strconv"

	"fortio.org/testscript"
)

// Commands extends native testscript with exact nonzero exit status and a
// literal-byte file (for stdin without a trailing newline). All script
// parsing, execution, isolation and output comparisons remain in testscript.
func Commands() map[string]func(*testscript.TestScript, bool, []string) {
	return map[string]func(*testscript.TestScript, bool, []string){
		"exec-status": execStatus,
		"write-raw":   writeRaw,
	}
}
func execStatus(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) < 2 {
		ts.Fatalf("usage: exec-status NONZERO_STATUS command [args...]")
	}
	want, err := strconv.Atoi(args[0])
	if err != nil || want < 1 || want > 255 {
		ts.Fatalf("invalid nonzero exit status: %q", args[0])
	}
	err = ts.Exec(args[1], args[2:]...)
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != want {
		ts.Fatalf("expected exit status %d, got %v", want, err)
	}
}
func writeRaw(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) != 2 {
		ts.Fatalf("usage: write-raw path literal")
	}
	ts.Check(os.WriteFile(ts.MkAbs(args[0]), []byte(args[1]), 0o600))
}

package main

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testTown = "../../towns/default.yaml"

func runCLI(t *testing.T, args ...string) (stdout, stderr string) {
	t.Helper()
	var out, errb bytes.Buffer
	if err := run(args, &out, &errb); err != nil {
		t.Fatalf("smalltown %s: %v\n%s", strings.Join(args, " "), err, errb.String())
	}
	return out.String(), errb.String()
}

func countLines(t *testing.T, path string) int {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	n := 0
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		n++
	}
	return n
}

// A run that was continued with --resume must replay exactly like a run that
// was done in one go: same day log, same number of recorded calls, and no
// flags to repeat.
func TestResumedRunReplaysLikeAFullRun(t *testing.T) {
	dir := t.TempDir()
	full := filepath.Join(dir, "full")
	split := filepath.Join(dir, "split")

	wantLog, _ := runCLI(t, "run", "--town", testTown, "--seed", "3", "--days", "2", "--out", full)

	runCLI(t, "run", "--town", testTown, "--seed", "3", "--days", "1", "--out", split)
	resumedLog, _ := runCLI(t, "run", "--days", "2", "--resume", split)
	if resumedLog != wantLog {
		t.Fatal("resumed run printed a different day log from the full run")
	}
	if got, want := countLines(t, filepath.Join(split, "calls.jsonl")), countLines(t, filepath.Join(full, "calls.jsonl")); got != want {
		t.Fatalf("resumed recording has %d calls, full run has %d (replayed calls recorded twice?)", got, want)
	}

	// Plain replay, no flags: seed and days come from the run directory.
	replayLog, stderr := runCLI(t, "replay", split)
	if replayLog != wantLog {
		t.Fatal("replay of the resumed run printed a different day log")
	}
	if strings.Contains(stderr, "warning") {
		t.Fatalf("replay warned:\n%s", stderr)
	}

	// Resuming again continues past the end of the recording.
	runCLI(t, "run", "--days", "3", "--resume", split)
	if _, stderr := runCLI(t, "replay", split); strings.Contains(stderr, "warning") {
		t.Fatalf("second resume left a bad recording:\n%s", stderr)
	}
}

func TestResumeRejectsAConflictingSeed(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "r")
	runCLI(t, "run", "--town", testTown, "--seed", "3", "--days", "1", "--out", dir)
	err := run([]string{"run", "--seed", "4", "--days", "2", "--resume", dir}, io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "seed") {
		t.Fatalf("err = %v, want a seed conflict", err)
	}
}

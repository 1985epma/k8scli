package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestRunGeneratesManPages is a smoke test: it runs the generator against a
// temporary directory and checks the top-level man page is produced, so a broken
// command tree is caught in CI before a release instead of after.
func TestRunGeneratesManPages(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "man")

	if err := run(dir); err != nil {
		t.Fatalf("run: %v", err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read output dir: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("no man pages generated")
	}

	root := filepath.Join(dir, "k8scli.1")
	if _, err := os.Stat(root); err != nil {
		t.Fatalf("expected top-level man page %s: %v", root, err)
	}
}

// TestRunIsIdempotent verifies the generator recreates the directory cleanly on
// a second run (it removes the old output first).
func TestRunIsIdempotent(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "man")
	for i := 0; i < 2; i++ {
		if err := run(dir); err != nil {
			t.Fatalf("run #%d: %v", i+1, err)
		}
	}
}

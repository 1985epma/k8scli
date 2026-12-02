// Command gen-docs generates man pages for k8scli from the cobra command tree
// into the ./man directory. It takes no arguments so the output path is fixed
// (and goreleaser, which owns ./dist, is never written to by this generator).
package main

import (
	"log"
	"os"

	"github.com/spf13/cobra/doc"

	"github.com/1985epma/k8scli/cmd"
)

// outDir is a fixed, trusted path so the whole command tree's man pages land in
// one place that both `make man` and the goreleaser before-hook reuse.
const outDir = "man"

func main() {
	if err := os.RemoveAll(outDir); err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(outDir, 0o750); err != nil {
		log.Fatal(err)
	}

	root := cmd.NewRootCmd(cmd.NewApp())
	root.DisableAutoGenTag = true

	header := &doc.GenManHeader{
		Title:   "K8SCLI",
		Section: "1",
		Source:  "k8scli",
		Manual:  "k8scli Manual",
	}
	if err := doc.GenManTree(root, header, outDir); err != nil {
		log.Fatal(err)
	}
}

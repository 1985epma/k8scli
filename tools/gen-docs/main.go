// Command gen-docs generates man pages for k8scli from the cobra command tree.
// Usage: go run ./tools/gen-docs [output-dir]   (default: dist/man)
package main

import (
	"log"
	"os"

	"github.com/spf13/cobra/doc"

	"github.com/1985epma/k8scli/cmd"
)

func main() {
	outDir := "dist/man"
	if len(os.Args) > 1 {
		outDir = os.Args[1]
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
		log.Fatalf("generate man pages: %v", err)
	}
}

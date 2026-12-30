// Command gen writes the GraphQL documents of spec/operations into the source
// code of each client library, so that every language sends the same text.
//
// Run it from the repository root, and commit what it writes:
//
//	go run ./tools/gen
package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// operationsDir holds one .graphql file per operation.
const operationsDir = "spec/operations"

// operation is one document of spec/operations.
type operation struct {
	// file is the file name without its extension, such as "entity-labels".
	file string
	// name is the operation name inside the document, such as
	// "EntityLabelsQuery". Two files may share one.
	name string
	// comment holds the comment lines above the document, without the "#".
	comment []string
	// document is the text sent to the server.
	document string
}

// target is one generated file.
type target struct {
	path   string
	render func([]operation) ([]byte, error)
}

// targets lists the generated file of each language.
var targets = []target{
	{path: "go/classapp/operations_gen.go", render: renderGo},
	{path: "kotlin/classapp/src/main/kotlin/com/rrgmc/classapp/Operations.kt", render: renderKotlin},
	{path: "swift/Sources/ClassApp/Operations.swift", render: renderSwift},
}

func main() {
	if err := run("."); err != nil {
		log.Fatal(err)
	}
}

func run(root string) error {
	ops, err := loadOperations(filepath.Join(root, operationsDir))
	if err != nil {
		return err
	}
	for _, t := range targets {
		data, err := t.render(ops)
		if err != nil {
			return fmt.Errorf("render %s: %w", t.path, err)
		}
		if err := os.WriteFile(filepath.Join(root, t.path), data, 0o644); err != nil {
			return fmt.Errorf("write %s: %w", t.path, err)
		}
	}
	return nil
}

// loadOperations reads every .graphql file of dir, sorted by file name.
func loadOperations(dir string) ([]operation, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.graphql"))
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", dir, err)
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no operations in %s", dir)
	}
	slices.Sort(paths)
	ops := make([]operation, 0, len(paths))
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read operation: %w", err)
		}
		op, err := parseOperation(string(data))
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
		op.file = strings.TrimSuffix(filepath.Base(path), ".graphql")
		ops = append(ops, op)
	}
	return ops, nil
}

var operationHeader = regexp.MustCompile(`^(?:query|mutation) (\w+)`)

// parseOperation splits a file into its leading comment and its document.
func parseOperation(text string) (operation, error) {
	var op operation
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for len(lines) > 0 && strings.HasPrefix(lines[0], "#") {
		op.comment = append(op.comment, strings.TrimSpace(strings.TrimPrefix(lines[0], "#")))
		lines = lines[1:]
	}
	op.document = strings.TrimSpace(strings.Join(lines, "\n"))
	header := operationHeader.FindStringSubmatch(op.document)
	if header == nil {
		return operation{}, fmt.Errorf("no named query or mutation after the leading comment")
	}
	op.name = header[1]
	return op, nil
}

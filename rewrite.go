package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/token"
	"os"
	"path/filepath"
	"slices"

	"golang.org/x/tools/go/packages"
)

// reorder moves the top-level declarations of src into the order of lines.
// Each entry of lines is the line where a declaration starts.
func reorder(fset *token.FileSet, file *ast.File, src []byte, lines []int) ([]byte, error) {
	var starts, declLines []int
	for _, decl := range file.Decls {
		start := decl.Pos()
		switch d := decl.(type) {
		case *ast.GenDecl:
			if d.Tok == token.IMPORT {
				continue
			}
			if d.Doc != nil {
				start = d.Doc.Pos()
			}
		case *ast.FuncDecl:
			if d.Doc != nil {
				start = d.Doc.Pos()
			}
		}
		starts = append(starts, fset.PositionFor(start, false).Offset)
		declLines = append(declLines, fset.PositionFor(decl.Pos(), false).Line)
	}
	if len(starts) != len(lines) {
		return nil, fmt.Errorf("found %d declarations, expected %d", len(starts), len(lines))
	}
	// A declaration takes the text up to the next one, so comments after it move with it.
	chunks := make(map[int][]byte)
	for i, start := range starts {
		end := len(src)
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		chunks[declLines[i]] = bytes.TrimSpace(src[start:end])
	}
	var out bytes.Buffer
	out.Write(bytes.TrimSpace(src[:starts[0]]))
	for _, line := range lines {
		chunk, ok := chunks[line]
		if !ok {
			return nil, fmt.Errorf("no declaration starts at line %d", line)
		}
		out.WriteString("\n\n")
		out.Write(chunk)
	}
	out.WriteByte('\n')
	return format.Source(out.Bytes())
}

// rewrite puts the declarations of each file in the expected order. It prints
// the path of each file that it changes.
func rewrite(pkg *packages.Package, g graph, only string) error {
	files := g.byFile()
	for _, file := range pkg.Syntax {
		path := pkg.Fset.PositionFor(file.Package, false).Filename
		if only != "" && filepath.Base(path) != only {
			continue
		}
		names := files[filepath.Base(path)]
		want := g.order(names)
		if slices.Equal(names, want) {
			continue
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var lines []int
		for _, name := range want {
			line := g[name].block()
			if !slices.Contains(lines, line) {
				lines = append(lines, line)
			}
		}
		out, err := reorder(pkg.Fset, file, src, lines)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if err := os.WriteFile(path, out, 0o644); err != nil {
			return err
		}
		fmt.Println(path)
	}
	return nil
}

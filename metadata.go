package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"

	"golang.org/x/tools/go/packages"
)

type group struct {
	Line    int     `json:"line"`
	EndLine int     `json:"end_line"`
	Doc     *string `json:"doc"`
}

type source struct {
	File    string  `json:"file"`
	Line    int     `json:"line"`
	EndLine int     `json:"end_line"`
	Group   *group  `json:"group"`
	Doc     *string `json:"doc"`
	Comment *string `json:"comment"`
}

func typeNames(tuple *types.Tuple, qualifier types.Qualifier) []string {
	names := make([]string, tuple.Len())
	for i := range names {
		names[i] = types.TypeString(tuple.At(i).Type(), qualifier)
	}
	return names
}

func (n *node) setSignature(sig *types.Signature, qualifier types.Qualifier) {
	if recv := sig.Recv(); recv != nil {
		name := types.TypeString(recv.Type(), qualifier)
		n.Receiver = &name
	}
	n.Params = typeNames(sig.Params(), qualifier)
	if sig.Variadic() {
		last := len(n.Params) - 1
		n.Params[last] = "..." + strings.TrimPrefix(n.Params[last], "[]")
	}
	n.Results = typeNames(sig.Results(), qualifier)
}

// CommentGroup.Text strips directives such as //go:embed.
func commentText(comments *ast.CommentGroup) *string {
	if comments == nil {
		return nil
	}
	var lines []string
	for _, c := range comments.List {
		lines = append(lines, c.Text)
	}
	text := strings.Join(lines, "\n")
	return &text
}

func sourceOf(fset *token.FileSet, syntax ast.Node, doc, comment *ast.CommentGroup) source {
	start := fset.PositionFor(syntax.Pos(), false)
	return source{
		File:    filepath.Base(start.Filename),
		Line:    start.Line,
		EndLine: fset.PositionFor(syntax.End(), false).Line,
		Doc:     commentText(doc),
		Comment: commentText(comment),
	}
}

func initializationOrder(pkg *packages.Package) map[types.Object]*int {
	order := make(map[types.Object]*int)
	for i, init := range pkg.TypesInfo.InitOrder {
		step := i + 1
		for _, v := range init.Lhs {
			order[v] = &step
		}
	}
	// The type checker lists variable initializers only. init functions run afterward.
	next := len(pkg.TypesInfo.InitOrder)
	for _, file := range pkg.Syntax {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if ok && fn.Recv == nil && fn.Name.Name == "init" {
				next++
				step := next
				order[pkg.TypesInfo.Defs[fn.Name]] = &step
			}
		}
	}
	return order
}

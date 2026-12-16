package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"path/filepath"
	"slices"

	"golang.org/x/tools/go/packages"
)

type node struct {
	source
	Kind       string   `json:"kind"`
	Visibility string   `json:"visibility"`
	Receiver   *string  `json:"receiver"`
	Params     []string `json:"params"`
	Results    []string `json:"results"`
	InitOrder  *int     `json:"init_order"`
	Deps       []string `json:"deps"`
	UsedBy     []string `json:"used_by"`
}

type graph map[string]node

func (g graph) compare(a, b string) int {
	if order := cmp.Compare(g[a].File, g[b].File); order != 0 {
		return order
	}
	if g[a].Visibility != g[b].Visibility {
		if g[a].Visibility == "public" {
			return -1
		}
		return 1
	}
	return cmp.Compare(a, b)
}

func (g graph) names() []string {
	return slices.SortedFunc(maps.Keys(g), g.compare)
}

type declaration struct {
	name   string
	source source
	nodes  []ast.Node
}

func declarationKind(obj types.Object) string {
	switch obj := obj.(type) {
	case *types.Const:
		return "const"
	case *types.Var:
		return "var"
	case *types.Func:
		if obj.Signature().Recv() != nil {
			return "method"
		}
		return "function"
	case *types.TypeName:
		if obj.IsAlias() {
			return "alias"
		}
		switch obj.Type().Underlying().(type) {
		case *types.Struct:
			return "struct"
		case *types.Interface:
			return "interface"
		default:
			return "type"
		}
	}
	panic(fmt.Sprintf("unexpected declaration %T", obj))
}

func indexSpecs(fset *token.FileSet, decl *ast.GenDecl, add func(*ast.Ident, string, source, ...ast.Node)) {
	specSource := func(spec ast.Spec, doc, comment *ast.CommentGroup) source {
		if !decl.Lparen.IsValid() {
			return sourceOf(fset, decl, decl.Doc, comment)
		}
		src := sourceOf(fset, spec, doc, comment)
		src.Group = &group{Line: fset.PositionFor(decl.Pos(), false).Line, EndLine: fset.PositionFor(decl.End(), false).Line, Doc: commentText(decl.Doc)}
		return src
	}
	var previous *ast.ValueSpec
	for _, spec := range decl.Specs {
		switch s := spec.(type) {
		case *ast.TypeSpec:
			add(s.Name, s.Name.Name, specSource(s, s.Doc, s.Comment), s)
			if iface, ok := s.Type.(*ast.InterfaceType); ok {
				for _, field := range iface.Methods.List {
					for _, method := range field.Names {
						add(method, s.Name.Name+"."+method.Name, sourceOf(fset, field, field.Doc, field.Comment), field)
					}
				}
			}
		case *ast.ValueSpec:
			src := specSource(s, s.Doc, s.Comment)
			// A const without an expression repeats the preceding specification.
			if decl.Tok == token.CONST && len(s.Values) == 0 {
				s = &ast.ValueSpec{Names: s.Names, Type: previous.Type, Values: previous.Values}
			}
			previous = s
			for i, id := range s.Names {
				var nodes []ast.Node
				if s.Type != nil {
					nodes = append(nodes, s.Type)
				}
				// A single multi-result expression supplies all names on the left.
				if len(s.Values) == len(s.Names) {
					nodes = append(nodes, s.Values[i])
				} else if len(s.Values) == 1 {
					nodes = append(nodes, s.Values[0])
				}
				add(id, id.Name, src, nodes...)
			}
		}
	}
}

func declarations(pkg *packages.Package) map[types.Object]declaration {
	decls := make(map[types.Object]declaration)
	add := func(id *ast.Ident, name string, src source, nodes ...ast.Node) {
		if id.Name == "_" || name == "init" {
			pos := pkg.Fset.PositionFor(id.Pos(), false)
			name = fmt.Sprintf("%s@%s:%d:%d", name, filepath.Base(pos.Filename), pos.Line, pos.Column)
		}
		decls[pkg.TypesInfo.Defs[id]] = declaration{name, src, nodes}
	}

	for _, file := range pkg.Syntax {
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				fn := pkg.TypesInfo.Defs[d.Name].(*types.Func)
				name := fn.Name()
				if recv := fn.Signature().Recv(); recv != nil {
					t := types.Unalias(recv.Type())
					if ptr, ok := t.(*types.Pointer); ok {
						t = types.Unalias(ptr.Elem())
					}
					name = t.(*types.Named).Obj().Name() + "." + name
				}
				add(d.Name, name, sourceOf(pkg.Fset, d, d.Doc, nil), d)
			case *ast.GenDecl:
				indexSpecs(pkg.Fset, d, add)
			}
		}
	}
	return decls
}

func dependencies(pkg *packages.Package) graph {
	// Index every file first so forward references and cycles work like any other edge.
	decls := declarations(pkg)
	g := make(graph)
	orders := initializationOrder(pkg)
	users := make(map[string][]string)
	for obj, decl := range decls {
		refs := make(map[string]bool)
		for _, node := range decl.nodes {
			for n := range ast.Preorder(node) {
				id, ok := n.(*ast.Ident)
				if !ok {
					continue
				}
				obj := pkg.TypesInfo.Uses[id]
				if fn, ok := obj.(*types.Func); ok {
					// Instantiated methods refer back to the generic declaration.
					obj = fn.Origin()
				}
				if target, ok := decls[obj]; ok {
					refs[target.name] = true
				}
			}
		}
		deps := make([]string, 0, len(refs))
		for ref := range refs {
			deps = append(deps, ref)
			users[ref] = append(users[ref], decl.name)
		}
		n := node{source: decl.source, Kind: declarationKind(obj), Visibility: "private", Deps: deps, InitOrder: orders[obj]}
		if obj.Exported() {
			n.Visibility = "public"
		}
		if fn, ok := obj.(*types.Func); ok {
			n.setSignature(fn.Signature(), types.RelativeTo(pkg.Types))
		}
		g[decl.name] = n
	}
	// Sort both directions once every declaration has a file and visibility.
	for name, n := range g {
		n.UsedBy = append([]string{}, users[name]...)
		slices.SortFunc(n.Deps, g.compare)
		slices.SortFunc(n.UsedBy, g.compare)
		g[name] = n
	}
	return g
}

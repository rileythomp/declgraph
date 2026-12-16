// Command declgraph prints direct references between declarations in one Go package.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

func loadPackage(pattern string, tests bool) (*packages.Package, error) {
	cfg := &packages.Config{Mode: packages.LoadSyntax | packages.NeedForTest, Tests: tests}
	pkgs, err := packages.Load(cfg, pattern)
	if err != nil {
		return nil, err
	}
	// Prefer the copy with internal tests. Ignore external tests and the test runner.
	byPath := make(map[string]*packages.Package)
	for _, p := range pkgs {
		if p.ForTest != "" && p.ForTest != p.PkgPath {
			continue
		}
		if tests && p.Name == "main" && strings.HasSuffix(p.PkgPath, ".test") {
			continue
		}
		if byPath[p.PkgPath] == nil || p.ForTest != "" {
			byPath[p.PkgPath] = p
		}
	}
	if len(byPath) != 1 {
		return nil, fmt.Errorf("%q matched %d packages, expected one", pattern, len(byPath))
	}
	pkg := slices.Collect(maps.Values(byPath))[0]
	if len(pkg.Errors) > 0 {
		return nil, pkg.Errors[0]
	}
	return pkg, nil
}

func writeJSON(w io.Writer, g graph) error {
	// Encoding a map directly would sort its keys alphabetically.
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, name := range g.names() {
		if i > 0 {
			buf.WriteByte(',')
		}
		key, _ := json.Marshal(name)
		value, err := json.Marshal(g[name])
		if err != nil {
			return err
		}
		buf.Write(key)
		buf.WriteByte(':')
		buf.Write(value)
	}
	buf.WriteByte('}')
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(json.RawMessage(buf.Bytes()))
}

func writeTree(w io.Writer, g graph) {
	for i, name := range g.names() {
		if i > 0 {
			fmt.Fprintln(w)
		}
		fmt.Fprintln(w, name)
		refs := g[name].Deps
		for j, ref := range refs {
			branch := "├──"
			if j == len(refs)-1 {
				branch = "└──"
			}
			fmt.Fprintln(w, branch, ref)
		}
	}
}

func writeCompact(w io.Writer, g graph) {
	for _, name := range g.names() {
		refs := g[name].Deps
		if len(refs) == 0 {
			fmt.Fprintln(w, name)
		} else {
			fmt.Fprintf(w, "%s -> %s\n", name, strings.Join(refs, ", "))
		}
	}
}

func writeDOT(w io.Writer, g graph) {
	fmt.Fprintln(w, "digraph declarations {")
	for _, name := range g.names() {
		fmt.Fprintf(w, "  %q;\n", name)
		for _, ref := range g[name].Deps {
			fmt.Fprintf(w, "  %q -> %q;\n", name, ref)
		}
	}
	fmt.Fprintln(w, "}")
}

func main() {
	tests := flag.Bool("tests", false, "include tests in the same package")
	tree := flag.Bool("tree", false, "print a tree of direct dependencies")
	compact := flag.Bool("compact", false, "print one line per declaration")
	dot := flag.Bool("dot", false, "write Graphviz DOT")
	order := flag.Bool("order", false, "print the expected order of each file")
	write := flag.Bool("w", false, "rewrite each file in the expected order")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage: declgraph [-tests] [-tree | -compact | -dot | -order | -w] [package | file.go] (default output: JSON)")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() > 1 || (*compact && *dot) || (*tree && (*compact || *dot)) {
		flag.Usage()
		os.Exit(2)
	}
	pattern := "."
	if flag.NArg() == 1 {
		pattern = flag.Arg(0)
	}
	// A file selects its package. -order and -w then use only that file.
	var file string
	if strings.HasSuffix(pattern, ".go") {
		if _, err := os.Stat(pattern); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		file = filepath.Base(pattern)
		pattern = filepath.Dir(pattern)
		if !filepath.IsAbs(pattern) {
			pattern = "./" + pattern
		}
		*tests = *tests || strings.HasSuffix(file, "_test.go")
	}
	pkg, err := loadPackage(pattern, *tests)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	g := dependencies(pkg)
	switch {
	case *write:
		if err := rewrite(pkg, g, file); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case *order:
		if !writeOrder(os.Stdout, g, file) {
			os.Exit(1)
		}
	case *dot:
		writeDOT(os.Stdout, g)
	case *compact:
		writeCompact(os.Stdout, g)
	case *tree:
		writeTree(os.Stdout, g)
	default:
		if err := writeJSON(os.Stdout, g); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}

package main

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
)

var kindRank = map[string]int{
	"const":     0,
	"var":       1,
	"alias":     2,
	"type":      3,
	"struct":    4,
	"interface": 5,
	"function":  6,
	"method":    7,
}

// byFile returns the declarations of each file in their current order.
func (g graph) byFile() map[string][]string {
	files := make(map[string][]string)
	for name, n := range g {
		// A method in an interface body is part of the interface declaration.
		if n.Receiver != nil && g[*n.Receiver].Kind == "interface" {
			continue
		}
		files[n.File] = append(files[n.File], name)
	}
	for _, names := range files {
		slices.SortFunc(names, func(a, b string) int {
			return cmp.Or(cmp.Compare(g[a].Line, g[b].Line), cmp.Compare(a, b))
		})
	}
	return files
}

func (g graph) rank(a, b string) int {
	public := func(name string) int {
		if g[name].Visibility == "public" {
			return 0
		}
		return 1
	}
	return cmp.Or(
		cmp.Compare(kindRank[g[a].Kind], kindRank[g[b].Kind]),
		cmp.Compare(public(a), public(b)),
		cmp.Compare(g[a].Line, g[b].Line),
		cmp.Compare(a, b),
	)
}

// block returns the line where the top-level declaration of n starts. A
// parenthesized group, or one line with many names, is one declaration.
func (n node) block() int {
	if n.Group != nil {
		return n.Group.Line
	}
	return n.Line
}

// sort orders names so that each one comes after the names that it uses.
// When more than one name is ready, the lowest rank goes first.
func (g graph) sort(names []string) []string {
	var blocks [][]string
	blockOf := make(map[string]int)
	byLine := make(map[int]int)
	for _, name := range names {
		line := g[name].block()
		i, ok := byLine[line]
		if !ok {
			i = len(blocks)
			byLine[line] = i
			blocks = append(blocks, nil)
		}
		blocks[i] = append(blocks[i], name)
		blockOf[name] = i
	}

	// after[i][j] means that block i must come after block j.
	after := make([][]bool, len(blocks))
	for i := range after {
		after[i] = make([]bool, len(blocks))
	}
	for name, i := range blockOf {
		for _, ref := range g[name].Deps {
			if j, ok := blockOf[ref]; ok && j != i {
				after[i][j] = true
			}
		}
	}
	for k := range blocks {
		for i := range blocks {
			for j := range blocks {
				after[i][j] = after[i][j] || after[i][k] && after[k][j]
			}
		}
	}
	// Blocks in a circle must each come after the other. They go out together.
	circle := func(i, j int) bool { return i == j || after[i][j] && after[j][i] }
	rank := func(i, j int) int {
		return g.rank(slices.MinFunc(blocks[i], g.rank), slices.MinFunc(blocks[j], g.rank))
	}

	var out []string
	done := make([]bool, len(blocks))
	for len(out) < len(names) {
		best := -1
		for i := range blocks {
			ready := !done[i]
			for j := range blocks {
				if after[i][j] && !done[j] && !circle(i, j) {
					ready = false
				}
			}
			if ready && (best < 0 || rank(i, best) < 0) {
				best = i
			}
		}
		var unit []int
		for i := range blocks {
			if circle(best, i) {
				unit = append(unit, i)
			}
		}
		slices.SortFunc(unit, rank)
		for _, i := range unit {
			done[i] = true
			out = append(out, blocks[i]...)
		}
	}
	return out
}

// owner returns the name of the type that a function or method belongs to:
// the receiver of a method, or the first result of a public function.
func (n node) owner() string {
	var name string
	switch {
	case n.Receiver != nil:
		name = *n.Receiver
	case n.Kind == "function" && n.Visibility == "public" && len(n.Results) > 0:
		name = n.Results[0]
	}
	name, _, _ = strings.Cut(strings.TrimPrefix(name, "*"), "[")
	return name
}

// users returns, for each name, the other names in g that use it.
func (g graph) users() map[string][]string {
	users := make(map[string][]string)
	for _, name := range slices.Sorted(maps.Keys(g)) {
		for _, dep := range g[name].Deps {
			if dep != name && !slices.Contains(users[dep], name) {
				users[dep] = append(users[dep], name)
			}
		}
	}
	return users
}

// sortAbove sorts names as sort does, but puts each name in above directly
// above the name that it maps to. The names that are directly above a name
// count as part of it, so it goes after the names that they use.
func (g graph) sortAbove(names []string, above map[string]string) []string {
	// top returns the name that is not in above that name is directly above.
	top := func(name string) string {
		for {
			user, ok := above[name]
			if !ok {
				return name
			}
			name = user
		}
	}
	merged := make(graph)
	children := make(map[string][]string)
	for _, name := range names {
		if user, ok := above[name]; ok {
			children[user] = append(children[user], name)
		} else {
			merged[name] = g[name]
		}
	}
	for _, name := range names {
		if _, ok := above[name]; !ok {
			continue
		}
		t := top(name)
		n := merged[t]
		n.Deps = append(slices.Clip(n.Deps), g[name].Deps...)
		merged[t] = n
	}

	var out []string
	var add func(name string)
	add = func(name string) {
		for _, child := range g.sort(children[name]) {
			add(child)
		}
		out = append(out, name)
	}
	for _, name := range merged.sort(slices.Collect(maps.Keys(merged))) {
		add(name)
	}
	return out
}

// order returns the names of one file in the expected order. Values and types
// come first. A type is followed by the public functions that return it, by
// its methods, and by the functions that these use. Other functions, and
// methods on types from other files, come last. Each declaration goes after
// the declarations that it uses.
func (g graph) order(names []string) []string {
	var values []string
	members := make(map[string][]string)
	free := make(map[string]bool)
	for _, name := range names {
		n := g[name]
		owner := n.owner()
		switch {
		case slices.Contains(names, owner) && g[owner].Kind != "interface":
			members[owner] = append(members[owner], name)
		case n.Kind == "function" || n.Kind == "method":
			free[name] = true
		default:
			values = append(values, name)
		}
	}

	users := g.users()
	var out, pending []string
	values = g.sort(values)
	for i, name := range values {
		out = append(out, name)
		// The members of a type take the free functions that they use. A
		// private function with one user goes directly above that user, when
		// the user is a member or a function that is already directly above a
		// member.
		block := members[name]
		above := make(map[string]string)
		for j := 0; j < len(block); j++ {
			user := block[j]
			for _, dep := range g[user].Deps {
				if !free[dep] {
					continue
				}
				delete(free, dep)
				block = append(block, dep)
				_, inline := above[user]
				if g[dep].Kind == "function" && g[dep].Visibility == "private" &&
					slices.Equal(users[dep], []string{user}) && (inline || slices.Contains(members[name], user)) {
					above[dep] = user
				}
			}
		}
		pending = append(pending, g.sortAbove(block, above)...)
		// The members of a type in a group go after the group.
		if i+1 == len(values) || g[values[i+1]].block() != g[name].block() {
			out = append(out, pending...)
			pending = nil
		}
	}
	return append(out, g.sort(slices.Collect(maps.Keys(free)))...)
}

// writeOrder prints the expected order of each file, or of the file only when
// it is not empty. It reports whether every such file is already in that order.
func writeOrder(w io.Writer, g graph, only string) bool {
	ok := true
	files := g.byFile()
	for _, file := range slices.Sorted(maps.Keys(files)) {
		if only != "" && file != only {
			continue
		}
		want := g.order(files[file])
		status := "ok"
		if !slices.Equal(files[file], want) {
			status = "out of order"
			ok = false
		}
		fmt.Fprintf(w, "%s: %s\n", file, status)
		for _, name := range want {
			n := g[name]
			fmt.Fprintf(w, "  %4d  %-7s %-9s %s\n", n.Line, n.Visibility, n.Kind, name)
		}
	}
	return ok
}

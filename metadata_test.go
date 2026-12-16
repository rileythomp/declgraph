package main

import (
	"slices"
	"testing"
)

func TestMetadata(t *testing.T) {
	pkg, err := loadPackage("./testdata/metadata", false)
	if err != nil {
		t.Fatal(err)
	}
	g := dependencies(pkg)
	method := g["Item.Apply"]
	if method.Line != 15 || method.EndLine != 17 || method.Receiver == nil || *method.Receiver != "*Item" ||
		!slices.Equal(method.Params, []string{"...int"}) || !slices.Equal(method.Results, []string{"error"}) {
		t.Errorf("unexpected method: %+v", method)
	}

	later := g["later"]
	if later.Group == nil || later.Group.Line != 4 || later.Group.EndLine != 8 ||
		later.Group.Doc == nil || *later.Group.Doc != "// Shared values." {
		t.Errorf("unexpected group: %+v", later.Group)
	}
	if later.Line != 6 || later.Doc == nil || *later.Doc != "// Dependent value." ||
		later.Comment == nil || *later.Comment != "// calculated" {
		t.Errorf("unexpected declaration: %+v", later)
	}
	if !slices.Equal(g["pair"].UsedBy, []string{"first", "second"}) {
		t.Errorf("unexpected reverse dependencies: %v", g["pair"].UsedBy)
	}

	for name, want := range map[string]int{
		"first": 1, "second": 1, "later": 2,
		"init@example.go:19:6": 3, "init@example.go:20:6": 4,
	} {
		if got := g[name].InitOrder; got == nil || *got != want {
			t.Errorf("expected %s at initialization step %d", name, want)
		}
	}
}

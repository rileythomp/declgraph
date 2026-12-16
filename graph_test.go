package main

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"
)

func TestDependencies(t *testing.T) {
	pkg, err := loadPackage("./testdata/example", false)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	writeCompact(&out, dependencies(pkg))
	want := `ID
Item
ItemAlias -> Item
Reader -> Item
Reader.Read -> Item
Store
Store.Read -> Item, Store
Item.hidden -> Item
base
first -> base
left -> first
right -> second
second -> base
a -> b
b -> a
concrete -> Store, Store.Read
read -> Item, Reader, Reader.Read
shadow -> right
use -> Store, Store.Read, Item.hidden
`
	if out.String() != want {
		t.Errorf("got:\n%swant:\n%s", out.String(), want)
	}
}

func TestIncludeTests(t *testing.T) {
	pkg, err := loadPackage("./testdata/example", true)
	if err != nil {
		t.Fatal(err)
	}
	g := dependencies(pkg)
	if names := g.names(); names[len(names)-1] != "TestRead" {
		t.Error("expected public TestRead in use_test.go after private declarations in use.go")
	}
	got := g["TestRead"]
	if got.File != "use_test.go" || !slices.Equal(got.Deps, []string{"Store", "read"}) {
		t.Errorf("unexpected TestRead node: %+v", got)
	}
}

func TestJSON(t *testing.T) {
	pkg, err := loadPackage("./testdata/example", false)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := writeJSON(&out, dependencies(pkg)); err != nil {
		t.Fatal(err)
	}
	public := bytes.Index(out.Bytes(), []byte(`"Store.Read":`))
	private := bytes.Index(out.Bytes(), []byte(`"Item.hidden":`))
	if public < 0 || private < public {
		t.Error("expected public Store.Read before private Item.hidden")
	}
	var got map[string]struct {
		File       string   `json:"file"`
		Kind       string   `json:"kind"`
		Visibility string   `json:"visibility"`
		Deps       []string `json:"deps"`
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"base":        "const",
		"left":        "var",
		"ID":          "type",
		"Item":        "struct",
		"ItemAlias":   "alias",
		"Reader":      "interface",
		"read":        "function",
		"Reader.Read": "method",
		"Store.Read":  "method",
	} {
		if kind := got[name].Kind; kind != want {
			t.Errorf("%s: got kind %q, want %q", name, kind, want)
		}
	}
	if item := got["Item"]; item.File != "model.go" || item.Visibility != "public" || item.Deps == nil || len(item.Deps) != 0 {
		t.Errorf("unexpected Item node: %#v", item)
	}
	if read := got["read"]; read.File != "use.go" || read.Visibility != "private" || !slices.Equal(read.Deps, []string{"Item", "Reader", "Reader.Read"}) {
		t.Errorf("unexpected read node: %+v", read)
	}
}

func TestTree(t *testing.T) {
	var out bytes.Buffer
	writeTree(&out, graph{"a": {Deps: []string{"b", "c"}}, "b": {Deps: []string{"a"}}, "c": {}})
	want := `a
├── b
└── c

b
└── a

c
`
	if out.String() != want {
		t.Errorf("got:\n%swant:\n%s", out.String(), want)
	}
}

func TestDOT(t *testing.T) {
	var out bytes.Buffer
	writeDOT(&out, graph{"a": {Deps: []string{"b"}}, "b": {}})
	want := `digraph declarations {
  "a";
  "a" -> "b";
  "b";
}
`
	if out.String() != want {
		t.Errorf("got:\n%swant:\n%s", out.String(), want)
	}
}

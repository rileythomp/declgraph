package main

import (
	"go/parser"
	"go/token"
	"testing"
)

func TestReorder(t *testing.T) {
	src := `// Package example is an example.
package example

import "fmt"

// run starts the work.
func run() { fmt.Println(limit) } // done

//go:generate true
var (
	a = 1
	b = 2
)

const limit = 3 // maximum
`
	want := `// Package example is an example.
package example

import "fmt"

const limit = 3 // maximum

//go:generate true
var (
	a = 1
	b = 2
)

// run starts the work.
func run() { fmt.Println(limit) } // done
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "example.go", src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reorder(fset, file, []byte(src), []int{15, 10, 7})
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("got:\n%swant:\n%s", got, want)
	}
}

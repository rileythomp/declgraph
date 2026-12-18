package main

import (
	"slices"
	"testing"
)

func TestOrder(t *testing.T) {
	group := &group{Line: 20}
	for name, test := range map[string]struct {
		g    graph
		want []string
	}{
		"rank": {
			graph{
				"f":   {Kind: "function", source: source{Line: 1}},
				"S":   {Kind: "struct", source: source{Line: 2}},
				"I":   {Kind: "interface", source: source{Line: 3}},
				"T":   {Kind: "type", source: source{Line: 4}},
				"A":   {Kind: "alias", source: source{Line: 5}},
				"v":   {Kind: "var", source: source{Line: 6}},
				"c":   {Kind: "const", source: source{Line: 7}},
				"S.m": {Kind: "method", source: source{Line: 8}},
			},
			[]string{"c", "v", "A", "T", "S", "I", "f", "S.m"},
		},
		"public first": {
			graph{
				"a": {Kind: "const", Visibility: "private", source: source{Line: 1}},
				"B": {Kind: "const", Visibility: "public", source: source{Line: 2}},
			},
			[]string{"B", "a"},
		},
		"one at a time": {
			graph{
				"T": {Kind: "struct", source: source{Line: 1}},
				"b": {Kind: "const", Deps: []string{"a"}, source: source{Line: 2}},
				"a": {Kind: "const", source: source{Line: 3}},
			},
			[]string{"a", "b", "T"},
		},
		"dependency before rank": {
			graph{
				"v": {Kind: "var", Deps: []string{"S"}, source: source{Line: 1}},
				"S": {Kind: "struct", source: source{Line: 2}},
			},
			[]string{"S", "v"},
		},
		"functions after the functions that they use": {
			graph{
				"Start":  {Kind: "function", Deps: []string{"run"}, source: source{Line: 1}},
				"run":    {Kind: "function", Deps: []string{"helper"}, source: source{Line: 2}},
				"helper": {Kind: "function", source: source{Line: 3}},
			},
			[]string{"helper", "run", "Start"},
		},
		"members follow their type": {
			graph{
				"A.run":  {Kind: "method", Receiver: new("*A"), Deps: []string{"A.help", "helper"}, source: source{Line: 1}},
				"I":      {Kind: "interface", source: source{Line: 2}},
				"B":      {Kind: "struct", source: source{Line: 3}},
				"A":      {Kind: "struct", source: source{Line: 4}},
				"f":      {Kind: "function", source: source{Line: 5}},
				"NewA":   {Kind: "function", Visibility: "public", Results: []string{"*A", "error"}, source: source{Line: 6}},
				"NewI":   {Kind: "function", Visibility: "public", Results: []string{"I"}, source: source{Line: 7}},
				"newA":   {Kind: "function", Visibility: "private", Results: []string{"A"}, source: source{Line: 8}},
				"A.help": {Kind: "method", Receiver: new("*A"), source: source{Line: 9}},
				"helper": {Kind: "function", Visibility: "private", Deps: []string{"deep"}, source: source{Line: 10}},
				"deep":   {Kind: "function", Visibility: "private", source: source{Line: 11}},
				"B.run":  {Kind: "method", Receiver: new("B[T]"), Deps: []string{"helper"}, source: source{Line: 12}},
				"C.run":  {Kind: "method", Receiver: new("C"), source: source{Line: 13}},
			},
			[]string{"B", "deep", "helper", "B.run", "A", "NewA", "A.help", "A.run", "I", "NewI", "f", "newA", "C.run"},
		},
		"methods and functions by dependency": {
			graph{
				"A.run": {Kind: "method", Receiver: new("*A"), Deps: []string{"help"}, source: source{Line: 1}},
				"B.run": {Kind: "method", Receiver: new("B"), source: source{Line: 2}},
				"Start": {Kind: "function", Deps: []string{"B.run"}, source: source{Line: 3}},
				"help":  {Kind: "function", source: source{Line: 4}},
			},
			[]string{"help", "A.run", "B.run", "Start"},
		},
		"helpers with one user go above it": {
			graph{
				"S":      {Kind: "struct", source: source{Line: 1}},
				"S.A":    {Kind: "method", Receiver: new("S"), Deps: []string{"ha", "shared"}, source: source{Line: 2}},
				"S.B":    {Kind: "method", Receiver: new("*S"), Deps: []string{"hb"}, source: source{Line: 12}},
				"ha":     {Kind: "function", Visibility: "private", Deps: []string{"S.C"}, source: source{Line: 4}},
				"hb":     {Kind: "function", Visibility: "private", Deps: []string{"deep", "hb"}, source: source{Line: 5}},
				"deep":   {Kind: "function", Visibility: "private", source: source{Line: 6}},
				"shared": {Kind: "function", Visibility: "private", source: source{Line: 7}},
				"NewS":   {Kind: "function", Visibility: "public", Results: []string{"S"}, source: source{Line: 8}},
				"f":      {Kind: "function", Deps: []string{"ext"}, source: source{Line: 9}},
				"ext":    {Kind: "function", Visibility: "private", source: source{Line: 10}},
				"S.C":    {Kind: "method", Receiver: new("S"), Deps: []string{"shared"}, source: source{Line: 11}},
			},
			[]string{"S", "NewS", "shared", "S.C", "ha", "S.A", "deep", "hb", "S.B", "ext", "f"},
		},
		"members follow a group": {
			graph{
				"A":    {Kind: "struct", source: source{Line: 2, Group: group}},
				"B":    {Kind: "struct", source: source{Line: 3, Group: group}},
				"NewA": {Kind: "function", Visibility: "public", Results: []string{"A"}, source: source{Line: 30}},
			},
			[]string{"A", "B", "NewA"},
		},
		"circle": {
			graph{
				"B": {Kind: "struct", Deps: []string{"A"}, source: source{Line: 1}},
				"I": {Kind: "interface", source: source{Line: 2}},
				"A": {Kind: "type", Deps: []string{"B"}, source: source{Line: 3}},
			},
			[]string{"A", "B", "I"},
		},
		"group": {
			graph{
				"x": {Kind: "var", Deps: []string{"S"}, source: source{Line: 21, Group: group}},
				"y": {Kind: "var", source: source{Line: 22, Group: group}},
				"z": {Kind: "var", source: source{Line: 30}},
				"S": {Kind: "struct", source: source{Line: 40}},
			},
			[]string{"z", "S", "x", "y"},
		},
		"interface method": {
			graph{
				"I":   {Kind: "interface", source: source{Line: 1}},
				"I.m": {Kind: "method", Receiver: new("I"), source: source{Line: 2}},
			},
			[]string{"I"},
		},
	} {
		if got := test.g.order(test.g.byFile()[""]); !slices.Equal(got, test.want) {
			t.Errorf("%s: got %v, want %v", name, got, test.want)
		}
	}
}

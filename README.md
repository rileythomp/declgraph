# declgraph

`declgraph` puts the declarations of a Go file in a fixed order.

Install it:

    go install github.com/rileythomp/declgraph@latest

Run it in a Go module, on one package or on one file:

- Show the order: `declgraph -order ./internal/api/locations`
- Apply the order: `declgraph -w ./internal/api/locations`
- One file: `declgraph -w ./internal/api/locations/logic.go`

With a package, add `-tests` to include its test files.

## Order

1. `const`
2. `var`
3. `alias`
4. `type`
5. `struct`
6. `interface`
7. `function`
8. `method` on a type from a different file

Directly below each type or struct are:

- The public functions that return it (`T` or `*T` as the first result).
- Its methods.
- The declarations from items 7 and 8 that these use.

A private function with only one user goes directly above that user, when the
user is a member of the type, or a function that is directly above a member.

## Rules

Each rule applies only when the rules above it do not decide.

1. A declaration goes below the declarations in the same file that it uses.
2. The order in the list above.
3. Public goes before private.
4. The current order in the file.

Rule 1 does not move a declaration to a different part of the file. The parts
are: items 1 to 6, the declarations below one type, and items 7 and 8. For
example, a method is always below its type.

## Details

- A group such as `var ( ... )` stays together.
- Declarations that use each other in a circle stay together.
- A declaration moves with its doc comment and with the comments below it.
- The tool puts one empty line between declarations and applies `gofmt`.

# DSL to AST Parser & Evaluator

[![Go Reference](https://pkg.go.dev/badge/github.com/minhhoccode111/dsl2ast.svg)](https://pkg.go.dev/github.com/minhhoccode111/dsl2ast)
[![Go Report Card](https://goreportcard.com/badge/github.com/minhhoccode111/dsl2ast)](https://goreportcard.com/report/github.com/minhhoccode111/dsl2ast)

A standalone Go library that parses a **domain-specific conditional expression language** into an
**Abstract Syntax Tree (AST)** and evaluates it at runtime against a flat key-value data map.

This package was extracted from **eForm** — a digital evaluation form system used in education.
Within eForm, this DSL powers the **advanced logic engine** that drives dynamic form behaviour.

---

## Background: What problem does this solve?

In eForm, instructors fill out evaluation forms. A form contains fields of various types — radio
buttons, checkboxes, text inputs, numeric fields, signature pads, etc.

Form authors need to encode **conditional rules** like:

> "If question A (radio) is checked AND question B has score >= 60, then show question C. If question
> D equals 'N/A' AND score is > 90, then set the result to 'Pass'."

These rules are authored by non-programmers through a form builder UI, stored as DSL strings in the
database, and **evaluated in the browser at runtime** (with server-side validation on save).

This package provides the parser (DSL → AST) and evaluator (AST → boolean result) for that system.
The same AST structure also serves the **TypeScript evaluator** on the front-end, making the DSL
truly cross-platform.

---

## DSL Grammar

```
expression      = or_expr ;
or_expr         = and_expr { "||" and_expr } ;
and_expr        = equality_expr { "&&" equality_expr } ;
equality_expr   = relational_expr { ("==" | "!=") relational_expr } ;
relational_expr = primary { (">" | "<" | ">=" | "<=") primary } ;
primary         = identifier | literal | "(" expression ")" ;
identifier      = "[" name "]" ;
literal         = string | number | boolean ;
```

**Key rules:**

| Syntax           | Meaning                                 |
| ---------------- | --------------------------------------- |
| `[field_name]`   | Reference to a field value (identifier) |
| `"string value"` | String literal (double-quoted)          |
| `true` / `false` | Boolean literal                         |
| `42` / `3.14`    | Numeric literal (integer or float)      |
| `(expr)`         | Grouping / precedence override          |

Standard precedence: `()` > relational `> < >= <=` > equality `== !=` > `&&` > `||`

### Examples

```
[rd_approve] == true && [t_comment] != ""
```

```
[d_score] >= 60 && [rd_passed] == true || ([d_score] >= 90 && [rd_honours] == true)
```

```
[rd_q1] == "Yes" || ([rd_q2] == "No" && [t_reason] != "")
```

---

## Usage

```go
import "github.com/minhhoccode111/dsl2ast"

// Parse DSL string to AST
expr, err := dsl2ast.Parse(`[score] >= 60 && [passed] == true`)
if err != nil {
    // handle parse error (syntax error, unclosed bracket, etc.)
}

// Evaluate AST against field data
result, err := dsl2ast.Eval(expr, map[string]any{
    "score":  75.0,
    "passed": true,
})
// result == true, err == nil
```

---

## AST Structure

The parser produces a tree of three node types:

### BinaryExpr

```json
{
  "kind": "binary",
  "left": <Expr>,
  "op": "==" | "!=" | ">" | "<" | ">=" | "<=" | "&&" | "||",
  "right": <Expr>
}
```

### Identifier

```json
{
  "kind": "identifier",
  "name": "field_name"
}
```

### Literal

```json
{
  "kind": "literal",
  "value": "string" | 42 | 3.14 | true | false
}
```

### Full example

Input: `[rd_name1] == true && [rd_name1] == [rd_another_name1] || ([d_num2] != 5 && [t_name3] == "hello")`

```
BinaryExpr (||)
├── BinaryExpr (&&)
│   ├── BinaryExpr (==)
│   │   ├── Identifier: [rd_name1]
│   │   └── Literal: true (bool)
│   └── BinaryExpr (==)
│       ├── Identifier: [rd_name1]
│       └── Identifier: [rd_another_name1]
└── BinaryExpr (&&)
    ├── BinaryExpr (!=)
    │   ├── Identifier: [d_num2]
    │   └── Literal: 5 (float64)
    └── BinaryExpr (==)
        ├── Identifier: [t_name3]
        └── Literal: "hello" (string)
```

---

## Evaluation Rules

| Scenario                | Behaviour                                                                            |
| ----------------------- | ------------------------------------------------------------------------------------ | --------------- | --------------------------------------------- |
| Missing field           | resolves to `nil`; `== nil` → `false`, `!= nil` → `true`                             |
| Numeric string coercion | `"75"` is coerced to `float64(75)` for comparison                                    |
| Boolean comparisons     | `==` and `!=` work; relational ops (`> < >= <=`) return an error                     |
| String fallback         | When numeric coercion fails, values fall back to `fmt.Sprintf("%v")` for `==` / `!=` |
| `&&` short-circuit      | If left is `false`, right is **not** evaluated                                       |
| `                       |                                                                                      | ` short-circuit | If left is `true`, right is **not** evaluated |

---

## TypeScript Types

TypeScript type definitions for the AST are in [`type.ts`](type.ts), matching the JSON structure
produced by `json.Marshal(expr)`:

```typescript
type Operator = "==" | "!=" | ">" | "<" | ">=" | "<=" | "&&" | "||";

interface BinaryExpr {
  kind: "binary";
  left: Expr;
  op: Operator;
  right: Expr;
}

interface Identifier {
  kind: "identifier";
  name: string;
}

interface Literal {
  kind: "literal";
  value: string | number | boolean;
}

type Expr = BinaryExpr | Identifier | Literal;
```

This enables the front-end (SvelteKit) to evaluate the same DSL rules via an isomorphic evaluator,
without needing a Go backend round-trip.

---

## Why a standalone library?

Because the parser and evaluator have **zero external dependencies** and solve a well-defined
problem — parsing a tiny conditional DSL — they were extracted from eForm so that they can be
reused, studied, or adapted independently of the larger system.

---

## License

[MIT](LICENSE)

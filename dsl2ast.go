// Package dsl2ast implements the lexer, parser, evaluator, identifier
// extractor, and set_value formula validator for the form-logic DSL.
package dsl2ast

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Condition DSL and formula validation — overview.
//
// The package serves three parts of form configuration and evaluation:
//
//   - Condition DSL (dsl2ast.go, eval.go, identifiers.go): parses rule strings
//     like "[rd_name1] == true && [d_num2] != 5" into a JSON-serializable AST
//     and evaluates or inspects it. Used for field logic conditions
//     (internal/usecase/form/form_logic.go) and competency scoring fail rules
//     (internal/usecase/form/form_scoring_rule.go,
//     internal/usecase/form/form_scoring.go).
//   - Set-value formula validation (formula.go): checks set_value action
//     expressions against the safe grammar enforced by the frontend evaluator
//     (internal/usecase/form/form_logic_action.go).
//   - TypeScript mirror (pkg/dsl2ast/type.ts): hand-written discriminated union
//     matching the serialized AST JSON shape because Swagger 2.0 cannot express
//     recursive unions.
//
// Object graph:
//
//	Expr        AST node interface alias (any); concrete types are
//	            *BinaryExpr, *Identifier, and *Literal.
//	BinaryExpr  internal node holding Left, Op (TokenType), and Right with
//	            Kind="binary".
//	Identifier  leaf node referencing a form field by Name with
//	            Kind="identifier".
//	Literal     leaf node holding a string, float64, or bool Value with
//	            Kind="literal".
//	Token       lexical unit emitted by Lexer.NextToken.
//	Lexer       rune-based scanner for the condition DSL.
//	Parser      recursive-descent parser turning Lexer tokens into an Expr.
//
// Pipeline:
//
//	input string → NewLexer → Lexer.NextToken → NewParser → Parser.parseOr
//	→ Expr AST → Eval (boolean result) | Identifiers (field refs) | JSON
//	(consumed by frontend evaluator).
//
// Condition DSL grammar (EBNF-ish, lowest to highest precedence):
//
//	expression      = or_expr ;
//	or_expr         = and_expr { "||" and_expr } ;
//	and_expr        = equality_expr { "&&" equality_expr } ;
//	equality_expr   = relational_expr { ("==" | "!=") relational_expr } ;
//	relational_expr = primary { (">" | "<" | ">=" | "<=") primary } ;
//	primary         = identifier | literal | "(" expression ")" ;
//	identifier      = "[" name "]" ;
//	literal         = string | number | boolean ;
//
// Example:
//
//	[rd_name1] == true && [rd_name1] == [rd_another_name1] || ([d_num2] != 5 && [t_name3] == "hello")
//
// Design references:
//
//   - docs/superpowers/specs/2026-05-28-condition-ast-design.md
//   - docs/superpowers/specs/2026-05-29-scoring-competency-design.md.

// Sentinel errors returned by Lexer.NextToken, Parser, and Parse for common
// syntax and tokenization failures.
var (
	ErrUnclosedIdentifier = errors.New("unclosed identifier")
	ErrUnclosedString     = errors.New("unclosed string")
	ErrInvalidEscape      = errors.New("invalid escape sequence")
	ErrUnexpectedChar     = errors.New("unexpected character")
	ErrUnknownIdentifier  = errors.New("unknown identifier")
	ErrUnknownToken       = errors.New("unknown token")
	ErrExpectedRParen     = errors.New("expected ')'")
	ErrInvalidNumber      = errors.New("invalid number")
	ErrUnexpectedToken    = errors.New("unexpected token")
)

// Boolean literal spellings recognized by Lexer.NextToken and Parser.parsePrimary.
const (
	boolTrue  = "true"
	boolFalse = "false"
)

// Expr represents any expression node in the AST. Concrete nodes produced by
// Parse are *BinaryExpr, *Identifier, and *Literal.
type Expr any

// BinaryExpr represents a binary operation (for example, a && b or x == y).
//
// Fields:
//   - Kind: JSON discriminator, always "binary".
//   - Left: left-hand operand expression.
//   - Op: operator token type (AND, OR, EQ, NEQ, GT, LT, GTE, LTE).
//   - Right: right-hand operand expression.
type BinaryExpr struct {
	Kind  string    `json:"kind"`
	Left  Expr      `json:"left"`
	Op    TokenType `json:"op"`
	Right Expr      `json:"right"`
}

// Identifier represents a form-field reference written as [field_name].
//
// Fields:
//   - Kind: JSON discriminator, always "identifier".
//   - Name: field name inside the brackets, preserved verbatim.
type Identifier struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

// Literal represents a constant value parsed from the DSL.
//
// Fields:
//   - Kind: JSON discriminator, always "literal".
//   - Value: string, float64, or bool.
type Literal struct {
	Kind  string `json:"kind"`
	Value any    `json:"value"`
}

// Node kind discriminators, serialized as the "kind" field of the AST JSON
// consumed by the frontend evaluator.
const (
	kindBinary     = "binary"
	kindIdentifier = "identifier"
	kindLiteral    = "literal"
)

// TokenType represents the type of a token.
type TokenType string

// Lexer token kinds emitted by NextToken: literals/identifiers, operators,
// parentheses, and the end-of-input marker.
const (
	IDENT  TokenType = "IDENT"
	STRING TokenType = "STRING"
	NUMBER TokenType = "NUMBER"
	BOOL   TokenType = "BOOL"

	AND TokenType = "&&"
	OR  TokenType = "||"

	EQ  TokenType = "=="
	NEQ TokenType = "!="

	GT  TokenType = ">"
	LT  TokenType = "<"
	GTE TokenType = ">="
	LTE TokenType = "<="

	LPAREN TokenType = "("
	RPAREN TokenType = ")"

	EOF TokenType = "EOF"
)

// Token represents a lexical token produced by Lexer.NextToken.
// Value holds the raw text for IDENT, STRING, NUMBER, and BOOL tokens and is
// empty for operators, parentheses, and EOF.
type Token struct {
	Type  TokenType
	Value string
}

// Lexer tokenizes a condition DSL input string rune by rune.
type Lexer struct {
	input    []rune
	position int
}

// NewLexer creates a Lexer positioned at the start of input.
func NewLexer(input string) *Lexer {
	return &Lexer{input: []rune(input)}
}

// NextToken returns the next token in the input or EOF when exhausted.
// ASCII whitespace (' ', '\t', '\n', '\r') is skipped between tokens.
//
// Tokenization rules and error mappings:
//   - [name]: emits IDENT without brackets; missing ']' returns
//     ErrUnclosedIdentifier with the opening rune index.
//   - "value": emits STRING without quotes, decoding escapes (\", \\, \n, \r,
//     \t); missing '"' or trailing '\' returns ErrUnclosedString, and any
//     unrecognized escape returns ErrInvalidEscape.
//   - &, |, =, !: require doubled forms (&&, ||, ==, !=); single characters
//     return ErrUnexpectedChar.
//   - >, <: emit GTE/LTE when followed by '=', otherwise GT/LT.
//   - (, ): emit LPAREN/RPAREN.
//   - Words starting with 't' or 'f': emit BOOL for "true"/"false"; any other
//     word returns ErrUnknownIdentifier.
//   - Optional '-' directly followed by an ASCII digit, or a leading ASCII
//     digit: emits NUMBER with optional '.' and fractional digits (a trailing
//     dot is accepted by the lexer and later parsed by strconv.ParseFloat in
//     Parser.parsePrimary). A bare '-' not followed by a digit returns
//     ErrUnknownToken.
//   - Any other rune returns ErrUnknownToken with its rune index.
func (l *Lexer) NextToken() (Token, error) {
	// Skip whitespace
	for l.position < len(l.input) && isSpace(l.input[l.position]) {
		l.position++
	}

	if l.position >= len(l.input) {
		return Token{Type: EOF}, nil
	}

	ch := l.input[l.position]

	// Identifier: [name]
	if ch == '[' {
		start := l.position + 1
		for l.position < len(l.input) && l.input[l.position] != ']' {
			l.position++
		}

		if l.position >= len(l.input) {
			return Token{}, fmt.Errorf("%w starting at position %d", ErrUnclosedIdentifier, start-1)
		}

		name := string(l.input[start:l.position])
		l.position++

		return Token{Type: IDENT, Value: name}, nil
	}

	// String: "value" with escape sequences (\", \\, \n, \r, \t)
	if ch == '"' {
		openPos := l.position
		l.position++

		var buf strings.Builder

		closed := false

		for l.position < len(l.input) {
			c := l.input[l.position]
			if c == '"' {
				closed = true
				l.position++

				break
			}

			if c == '\\' {
				l.position++
				if l.position >= len(l.input) {
					return Token{}, fmt.Errorf("%w starting at position %d", ErrUnclosedString, openPos)
				}

				esc := l.input[l.position]
				switch esc {
				case '"':
					buf.WriteRune('"')
				case '\\':
					buf.WriteRune('\\')
				case 'n':
					buf.WriteRune('\n')
				case 'r':
					buf.WriteRune('\r')
				case 't':
					buf.WriteRune('\t')
				default:
					return Token{}, fmt.Errorf("%w '\\%c' at position %d", ErrInvalidEscape, esc, l.position-1)
				}

				l.position++

				continue
			}

			buf.WriteRune(c)

			l.position++
		}

		if !closed {
			return Token{}, fmt.Errorf("%w starting at position %d", ErrUnclosedString, openPos)
		}

		return Token{Type: STRING, Value: buf.String()}, nil
	}

	// Operators
	switch ch {
	case '&':
		if l.peek() == '&' {
			l.position += 2

			return Token{Type: AND}, nil
		}

		return Token{}, fmt.Errorf("%w '&' at position %d", ErrUnexpectedChar, l.position)
	case '|':
		if l.peek() == '|' {
			l.position += 2

			return Token{Type: OR}, nil
		}

		return Token{}, fmt.Errorf("%w '|' at position %d", ErrUnexpectedChar, l.position)
	case '=':
		if l.peek() == '=' {
			l.position += 2

			return Token{Type: EQ}, nil
		}

		return Token{}, fmt.Errorf("%w '=' at position %d", ErrUnexpectedChar, l.position)
	case '!':
		if l.peek() == '=' {
			l.position += 2

			return Token{Type: NEQ}, nil
		}

		return Token{}, fmt.Errorf("%w '!' at position %d", ErrUnexpectedChar, l.position)
	case '>':
		if l.peek() == '=' {
			l.position += 2

			return Token{Type: GTE}, nil
		}

		l.position++

		return Token{Type: GT}, nil
	case '<':
		if l.peek() == '=' {
			l.position += 2

			return Token{Type: LTE}, nil
		}

		l.position++

		return Token{Type: LT}, nil
	case '(':
		l.position++

		return Token{Type: LPAREN}, nil
	case ')':
		l.position++

		return Token{Type: RPAREN}, nil
	}

	// Boolean: true / false
	if ch == 't' || ch == 'f' {
		start := l.position
		for l.position < len(l.input) && isLetter(l.input[l.position]) {
			l.position++
		}

		word := string(l.input[start:l.position])

		if word == boolTrue || word == boolFalse {
			return Token{Type: BOOL, Value: word}, nil
		}

		return Token{}, fmt.Errorf("%w: %s", ErrUnknownIdentifier, word)
	}

	// Number: optional leading '-', digits, optional decimal
	if isDigit(ch) || (ch == '-' && isDigit(l.peek())) {
		start := l.position
		if ch == '-' {
			l.position++
		}

		for l.position < len(l.input) && isDigit(l.input[l.position]) {
			l.position++
		}

		if l.position < len(l.input) && l.input[l.position] == '.' {
			l.position++
			for l.position < len(l.input) && isDigit(l.input[l.position]) {
				l.position++
			}
		}

		return Token{Type: NUMBER, Value: string(l.input[start:l.position])}, nil
	}

	return Token{}, fmt.Errorf("%w at position %d: %c", ErrUnknownToken, l.position, ch)
}

// isSpace reports whether ch is ASCII whitespace skipped between tokens.
func isSpace(ch rune) bool {
	return ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r'
}

// peek returns the next rune after l.position without advancing, or 0 at EOF.
func (l *Lexer) peek() rune {
	if l.position+1 >= len(l.input) {
		return 0
	}

	return l.input[l.position+1]
}

// isDigit reports whether ch is an ASCII decimal digit ('0'..'9').
func isDigit(ch rune) bool {
	return ch >= '0' && ch <= '9'
}

// isLetter reports whether ch is an ASCII letter or underscore.
func isLetter(ch rune) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_'
}

// Parser is a recursive-descent parser that consumes tokens from a Lexer and
// builds an Expr AST. It imposes no recursion depth limit.
type Parser struct {
	lexer   *Lexer
	current Token
}

// NewParser creates a Parser backed by l and preloads the first lookahead
// token, returning any lexer error encountered immediately.
func NewParser(l *Lexer) (*Parser, error) {
	p := &Parser{lexer: l}
	if err := p.next(); err != nil {
		return nil, err
	}

	return p, nil
}

// next advances p.current to the next token from the lexer.
func (p *Parser) next() error {
	tok, err := p.lexer.NextToken()
	if err != nil {
		return err
	}

	p.current = tok

	return nil
}

// parseOr parses left-associative logical OR ("||") expressions.
func (p *Parser) parseOr() (Expr, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}

	for p.current.Type == OR {
		op := p.current.Type
		if err := p.next(); err != nil {
			return nil, err
		}

		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}

		left = &BinaryExpr{Left: left, Op: op, Right: right, Kind: kindBinary}
	}

	return left, nil
}

// parseAnd parses left-associative logical AND ("&&") expressions.
func (p *Parser) parseAnd() (Expr, error) {
	left, err := p.parseEquality()
	if err != nil {
		return nil, err
	}

	for p.current.Type == AND {
		op := p.current.Type
		if err := p.next(); err != nil {
			return nil, err
		}

		right, err := p.parseEquality()
		if err != nil {
			return nil, err
		}

		left = &BinaryExpr{Left: left, Op: op, Right: right, Kind: kindBinary}
	}

	return left, nil
}

// parseEquality parses left-associative equality ("==" and "!=") expressions.
func (p *Parser) parseEquality() (Expr, error) {
	left, err := p.parseRelational()
	if err != nil {
		return nil, err
	}

	for p.current.Type == EQ || p.current.Type == NEQ {
		op := p.current.Type
		if err := p.next(); err != nil {
			return nil, err
		}

		right, err := p.parseRelational()
		if err != nil {
			return nil, err
		}

		left = &BinaryExpr{Left: left, Op: op, Right: right, Kind: kindBinary}
	}

	return left, nil
}

// parseRelational parses left-associative ordering (">", "<", ">=", "<=")
// expressions.
func (p *Parser) parseRelational() (Expr, error) {
	left, err := p.parsePrimary()
	if err != nil {
		return nil, err
	}

	for p.current.Type == GT || p.current.Type == LT || p.current.Type == GTE || p.current.Type == LTE {
		op := p.current.Type
		if err := p.next(); err != nil {
			return nil, err
		}

		right, err := p.parsePrimary()
		if err != nil {
			return nil, err
		}

		left = &BinaryExpr{Left: left, Op: op, Right: right, Kind: kindBinary}
	}

	return left, nil
}

// parsePrimary parses a field identifier, string/bool/number literal, or a
// parenthesized expression. Returns ErrExpectedRParen if '(' is unclosed,
// ErrInvalidNumber if strconv.ParseFloat fails on a NUMBER token, or
// ErrUnexpectedToken for any other token.
func (p *Parser) parsePrimary() (Expr, error) {
	switch p.current.Type {
	case IDENT:
		val := p.current.Value
		if err := p.next(); err != nil {
			return nil, err
		}

		return &Identifier{Name: val, Kind: kindIdentifier}, nil

	case STRING:
		val := p.current.Value
		if err := p.next(); err != nil {
			return nil, err
		}

		return &Literal{Value: val, Kind: kindLiteral}, nil

	case LPAREN:
		if err := p.next(); err != nil {
			return nil, err
		}

		expr, err := p.parseOr()
		if err != nil {
			return nil, err
		}

		if p.current.Type != RPAREN {
			return nil, fmt.Errorf("%w, got %s", ErrExpectedRParen, p.current.Type)
		}

		if err := p.next(); err != nil {
			return nil, err
		}

		return expr, nil

	case BOOL:
		val := p.current.Value == boolTrue
		if err := p.next(); err != nil {
			return nil, err
		}

		return &Literal{Value: val, Kind: kindLiteral}, nil

	case NUMBER:
		raw := p.current.Value
		if err := p.next(); err != nil {
			return nil, err
		}

		n, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return nil, fmt.Errorf("%w: %s", ErrInvalidNumber, raw)
		}

		return &Literal{Value: n, Kind: kindLiteral}, nil

	case AND, OR, EQ, NEQ, GT, LT, GTE, LTE, RPAREN, EOF:
		return nil, fmt.Errorf("%w: %s", ErrUnexpectedToken, p.current.Type)

	default:
		return nil, fmt.Errorf("%w: %s", ErrUnexpectedToken, p.current.Type)
	}
}

// Parse tokenizes and parses a condition DSL expression into an Expr AST.
// It enforces full input consumption: any trailing token other than EOF
// returns ErrUnexpectedToken.
func Parse(input string) (Expr, error) {
	lexer := NewLexer(input)

	parser, err := NewParser(lexer)
	if err != nil {
		return nil, err
	}

	expr, err := parser.parseOr()
	if err != nil {
		return nil, err
	}

	if parser.current.Type != EOF {
		return nil, fmt.Errorf("%w: %s", ErrUnexpectedToken, parser.current.Type)
	}

	return expr, nil
}

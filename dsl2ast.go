package dsl2ast

import (
	"errors"
	"fmt"
	"strconv"
)

// Sentinel errors for common parse failures.
var (
	ErrUnclosedIdentifier = errors.New("unclosed identifier")
	ErrUnclosedString     = errors.New("unclosed string")
	ErrUnexpectedChar     = errors.New("unexpected character")
	ErrUnknownIdentifier  = errors.New("unknown identifier")
	ErrUnknownToken       = errors.New("unknown token")
	ErrExpectedRParen     = errors.New("expected ')'")
	ErrInvalidNumber      = errors.New("invalid number")
	ErrUnexpectedToken    = errors.New("unexpected token")
)

const (
	boolTrue  = "true"
	boolFalse = "false"
)

/*
DSL Grammar (EBNF-ish):

expression      = or_expr ;
or_expr         = and_expr { "||" and_expr } ;
and_expr        = equality_expr { "&&" equality_expr } ;
equality_expr   = relational_expr { ("==" | "!=") relational_expr } ;
relational_expr = primary { (">" | "<" | ">=" | "<=") primary } ;
primary         = identifier | literal | "(" expression ")" ;
identifier      = "[" name "]" ;
literal         = string | number | boolean ;

Example:
[rd_name1] == true && [rd_name1] == [rd_another_name1] || ([d_num2] != 5 && [t_name3] == "hello")
*/

// Expr represents any expression node in the AST.
type Expr any

// BinaryExpr represents a binary operation (e.g., a && b, x == y).
type BinaryExpr struct {
	Kind  string    `json:"kind"`
	Left  Expr      `json:"left"`
	Op    TokenType `json:"op"`
	Right Expr      `json:"right"`
}

// Identifier represents a field reference (e.g., [field_name]).
type Identifier struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

// Literal represents a constant value (string, number, or boolean).
type Literal struct {
	Kind  string `json:"kind"`
	Value any    `json:"value"`
}

// TokenType represents the type of a token.
type TokenType string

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

// Token represents a lexical token.
type Token struct {
	Type  TokenType
	Value string
}

// Lexer tokenizes the input string.
type Lexer struct {
	input    []rune
	position int
}

// NewLexer creates a new lexer for the given input.
func NewLexer(input string) *Lexer {
	return &Lexer{input: []rune(input)}
}

// NextToken returns the next token or an error.
func (l *Lexer) NextToken() (Token, error) {
	// Skip whitespace
	for l.position < len(l.input) && l.input[l.position] == ' ' {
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

	// String: "value"
	if ch == '"' {
		l.position++
		start := l.position

		for l.position < len(l.input) && l.input[l.position] != '"' {
			l.position++
		}

		if l.position >= len(l.input) {
			return Token{}, fmt.Errorf("%w starting at position %d", ErrUnclosedString, start-1)
		}

		val := string(l.input[start:l.position])
		l.position++

		return Token{Type: STRING, Value: val}, nil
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

	// Number: digits, optional decimal
	if isDigit(ch) {
		start := l.position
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

func (l *Lexer) peek() rune {
	if l.position+1 >= len(l.input) {
		return 0
	}

	return l.input[l.position+1]
}

func isDigit(ch rune) bool {
	return ch >= '0' && ch <= '9'
}

func isLetter(ch rune) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_'
}

// Parser parses tokens into an AST.
type Parser struct {
	lexer   *Lexer
	current Token
}

// NewParser creates a new parser for the given lexer.
func NewParser(l *Lexer) (*Parser, error) {
	p := &Parser{lexer: l}
	if err := p.next(); err != nil {
		return nil, err
	}

	return p, nil
}

func (p *Parser) next() error {
	tok, err := p.lexer.NextToken()
	if err != nil {
		return err
	}

	p.current = tok

	return nil
}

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

		left = &BinaryExpr{Left: left, Op: op, Right: right, Kind: "binary"}
	}

	return left, nil
}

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

		left = &BinaryExpr{Left: left, Op: op, Right: right, Kind: "binary"}
	}

	return left, nil
}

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

		left = &BinaryExpr{Left: left, Op: op, Right: right, Kind: "binary"}
	}

	return left, nil
}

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

		left = &BinaryExpr{Left: left, Op: op, Right: right, Kind: "binary"}
	}

	return left, nil
}

func (p *Parser) parsePrimary() (Expr, error) {
	switch p.current.Type {
	case IDENT:
		val := p.current.Value
		if err := p.next(); err != nil {
			return nil, err
		}

		return &Identifier{Name: val, Kind: "identifier"}, nil

	case STRING:
		val := p.current.Value
		if err := p.next(); err != nil {
			return nil, err
		}

		return &Literal{Value: val, Kind: "literal"}, nil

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

		return &Literal{Value: val, Kind: "literal"}, nil

	case NUMBER:
		raw := p.current.Value
		if err := p.next(); err != nil {
			return nil, err
		}

		n, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return nil, fmt.Errorf("%w: %s", ErrInvalidNumber, raw)
		}

		return &Literal{Value: n, Kind: "literal"}, nil

	case AND, OR, EQ, NEQ, GT, LT, GTE, LTE, RPAREN, EOF:
		return nil, fmt.Errorf("%w: %s", ErrUnexpectedToken, p.current.Type)

	default:
		return nil, fmt.Errorf("%w: %s", ErrUnexpectedToken, p.current.Type)
	}
}

// Parse parses the input string and returns the AST or an error.
func Parse(input string) (Expr, error) {
	lexer := NewLexer(input)

	parser, err := NewParser(lexer)
	if err != nil {
		return nil, err
	}

	return parser.parseOr()
}

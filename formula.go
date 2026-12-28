package dsl2ast

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// maxFormulaNestingDepth caps combined recursive nesting across ternary and
// unary/parenthesized subexpressions inside formulaParser.
const maxFormulaNestingDepth = 64

// Sentinel errors for set_value formula validation. Callers should match
// ErrInvalidFormula with errors.Is; the unexported errors describe the
// underlying lex or parse failure wrapped alongside it.
var (
	// ErrInvalidFormula indicates a set_value formula failed safe grammar validation.
	ErrInvalidFormula = errors.New("invalid set_value formula")

	errFormulaEmpty          = errors.New("formula is empty")
	errFormulaNestingTooDeep = errors.New("expression too deeply nested")
	errFormulaUnterminated   = errors.New("unterminated literal or field reference")
	errFormulaBadEscape      = errors.New("invalid escape sequence")
	errFormulaBadNumber      = errors.New("invalid number literal")
	errFormulaUnexpectedTok  = errors.New("unexpected token")
	errFormulaMissingColon   = errors.New("expected ':' in ternary expression")
	errFormulaMissingParen   = errors.New("expected ')'")
)

// formulaTokKind classifies tokens produced by lexFormula.
type formulaTokKind int

// Token kinds emitted by lexFormula for safe set_value expressions.
const (
	ftEOF formulaTokKind = iota
	ftNumber
	ftString
	ftBool
	ftField
	ftOp
	ftLParen
	ftRParen
	ftQuestion
	ftColon
)

// formulaTok pairs a token kind with its source text (empty for ftEOF and
// ftString, since validation only inspects structure and not string contents).
type formulaTok struct {
	kind formulaTokKind
	val  string
}

// isFormulaDigit reports whether b is an ASCII decimal digit ('0'..'9').
func isFormulaDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

// isFormulaHex reports whether b is an ASCII hexadecimal digit.
func isFormulaHex(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

// isFormulaIdentChar reports whether b is valid inside an unquoted identifier
// (ASCII letters, digits, or underscore).
func isFormulaIdentChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

// isPlainFormulaLiteral reports whether raw qualifies as a plain unquoted text
// fallback (non-blank and free of expression/template metacharacters). Note
// that characters such as '-', '/', '.', and ',' are permitted by this check.
func isPlainFormulaLiteral(raw string) bool {
	if strings.TrimSpace(raw) == "" {
		return false
	}

	return !strings.ContainsAny(raw, `[](){};`+"`"+`"'=!<>?:&|$\+*%`)
}

// lexFormula tokenizes a set_value formula byte by byte, appending a trailing
// ftEOF token.
//
// Supported syntax:
//   - Whitespace (' ', '\t', '\n', '\r') is skipped.
//   - Single- or double-quoted strings with escapes \", \', \\, \n, \r, \t,
//     \xHH, and \uHHHH; unclosed quotes return errFormulaUnterminated and
//     invalid escapes return errFormulaBadEscape.
//   - Field references [name]: inner whitespace is trimmed; empty references
//     return errFormulaUnexpectedTok and missing ']' returns
//     errFormulaUnterminated.
//   - Numbers with digits and at most one decimal point (leading '.' like .5 is
//     allowed); bare "." or trailing '.' returns errFormulaBadNumber.
//   - Operators: ||, &&, ==, !=, <=, >=, +, -, *, /, %, <, >, !.
//   - Punctuation: (, ), ?, :.
//   - Unquoted keywords: only "true" and "false" (ftBool); any other identifier
//     returns errFormulaUnexpectedTok.
func lexFormula(input string) ([]formulaTok, error) {
	var tokens []formulaTok

	i := 0
	for i < len(input) {
		ch := input[i]

		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' {
			i++

			continue
		}

		if ch == '"' || ch == '\'' {
			quote := ch
			i++
			closed := false

			for i < len(input) {
				c := input[i]
				if c == quote {
					closed = true
					i++

					break
				}

				if c == '\\' {
					i++
					if i >= len(input) {
						return nil, errFormulaUnterminated
					}

					switch input[i] {
					case '"', '\'', '\\', 'n', 'r', 't':
						i++
					case 'x':
						if i+2 >= len(input) || !isFormulaHex(input[i+1]) || !isFormulaHex(input[i+2]) {
							return nil, errFormulaBadEscape
						}

						i += 3
					case 'u':
						if i+4 >= len(input) {
							return nil, errFormulaBadEscape
						}

						for k := 1; k <= 4; k++ {
							if !isFormulaHex(input[i+k]) {
								return nil, errFormulaBadEscape
							}
						}

						i += 5
					default:
						return nil, fmt.Errorf("%w: \\%c", errFormulaBadEscape, input[i])
					}

					continue
				}

				i++
			}

			if !closed {
				return nil, errFormulaUnterminated
			}

			tokens = append(tokens, formulaTok{kind: ftString})

			continue
		}

		if ch == '[' {
			end := strings.IndexByte(input[i+1:], ']')
			if end == -1 {
				return nil, errFormulaUnterminated
			}

			ref := strings.TrimSpace(input[i+1 : i+1+end])
			if ref == "" {
				return nil, fmt.Errorf("%w: empty field reference", errFormulaUnexpectedTok)
			}

			tokens = append(tokens, formulaTok{kind: ftField, val: ref})
			i += end + len("[]")

			continue
		}

		if isFormulaDigit(ch) || (ch == '.' && i+1 < len(input) && isFormulaDigit(input[i+1])) {
			start := i
			hasDot := false

			for i < len(input) && (isFormulaDigit(input[i]) || (input[i] == '.' && !hasDot)) {
				if input[i] == '.' {
					hasDot = true
				}

				i++
			}

			raw := input[start:i]
			if raw == "." || strings.HasSuffix(raw, ".") {
				return nil, errFormulaBadNumber
			}

			tokens = append(tokens, formulaTok{kind: ftNumber, val: raw})

			continue
		}

		if i+1 < len(input) {
			two := input[i : i+2]
			switch two {
			case "||", "&&", "==", "!=", "<=", ">=":
				tokens = append(tokens, formulaTok{kind: ftOp, val: two})
				i += 2

				continue
			}
		}

		switch ch {
		case '+', '-', '*', '/', '%', '<', '>', '!':
			tokens = append(tokens, formulaTok{kind: ftOp, val: string(ch)})
			i++
		case '(':
			tokens = append(tokens, formulaTok{kind: ftLParen, val: "("})
			i++
		case ')':
			tokens = append(tokens, formulaTok{kind: ftRParen, val: ")"})
			i++
		case '?':
			tokens = append(tokens, formulaTok{kind: ftQuestion, val: "?"})
			i++
		case ':':
			tokens = append(tokens, formulaTok{kind: ftColon, val: ":"})
			i++
		default:
			if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_' {
				start := i
				for i < len(input) && isFormulaIdentChar(input[i]) {
					i++
				}

				word := input[start:i]
				if word == "true" || word == "false" {
					tokens = append(tokens, formulaTok{kind: ftBool, val: word})

					continue
				}

				return nil, fmt.Errorf("%w: identifier %q", errFormulaUnexpectedTok, word)
			}

			return nil, fmt.Errorf("%w: character %q", errFormulaUnexpectedTok, ch)
		}
	}

	tokens = append(tokens, formulaTok{kind: ftEOF})

	return tokens, nil
}

// formulaParser validates a token slice from lexFormula against the safe
// expression grammar without constructing an AST. depth tracks recursion
// across parseTernary and parseUnary against maxFormulaNestingDepth.
type formulaParser struct {
	tokens []formulaTok
	pos    int
	depth  int
}

// peek returns the current token without advancing, or ftEOF past the end.
func (p *formulaParser) peek() formulaTok {
	if p.pos >= len(p.tokens) {
		return formulaTok{kind: ftEOF}
	}

	return p.tokens[p.pos]
}

// next consumes and returns the current token, or ftEOF past the end.
func (p *formulaParser) next() formulaTok {
	tok := p.peek()
	p.pos++

	return tok
}

// matchOp advances past the current token and returns true if it is an ftOp
// whose value matches any entry in ops.
func (p *formulaParser) matchOp(ops ...string) bool {
	tok := p.peek()
	if tok.kind != ftOp {
		return false
	}

	if slices.Contains(ops, tok.val) {
		p.pos++

		return true
	}

	return false
}

// enter increments recursion depth and returns errFormulaNestingTooDeep once it
// exceeds maxFormulaNestingDepth.
func (p *formulaParser) enter() error {
	p.depth++
	if p.depth > maxFormulaNestingDepth {
		return errFormulaNestingTooDeep
	}

	return nil
}

// leave decrements recursion depth on exit from a guarded parse method.
func (p *formulaParser) leave() {
	p.depth--
}

// parseTernary validates right-associative conditional expressions
// (cond ? thenExpr : elseExpr). Guards nesting depth via enter/leave and
// returns errFormulaMissingColon when ':' is omitted.
func (p *formulaParser) parseTernary() error {
	if err := p.enter(); err != nil {
		return err
	}
	defer p.leave()

	if err := p.parseLogicalOr(); err != nil {
		return err
	}

	if p.peek().kind == ftQuestion {
		p.next()

		if err := p.parseTernary(); err != nil {
			return err
		}

		if p.peek().kind != ftColon {
			return errFormulaMissingColon
		}

		p.next()

		return p.parseTernary()
	}

	return nil
}

// parseLogicalOr validates left-associative "||" chains.
func (p *formulaParser) parseLogicalOr() error {
	if err := p.parseLogicalAnd(); err != nil {
		return err
	}

	for p.matchOp("||") {
		if err := p.parseLogicalAnd(); err != nil {
			return err
		}
	}

	return nil
}

// parseLogicalAnd validates left-associative "&&" chains.
func (p *formulaParser) parseLogicalAnd() error {
	if err := p.parseEquality(); err != nil {
		return err
	}

	for p.matchOp("&&") {
		if err := p.parseEquality(); err != nil {
			return err
		}
	}

	return nil
}

// parseEquality validates left-associative "==" and "!=" chains.
func (p *formulaParser) parseEquality() error {
	if err := p.parseComparison(); err != nil {
		return err
	}

	for p.matchOp("==", "!=") {
		if err := p.parseComparison(); err != nil {
			return err
		}
	}

	return nil
}

// parseComparison validates left-associative "<", "<=", ">", and ">=" chains.
func (p *formulaParser) parseComparison() error {
	if err := p.parseAdditive(); err != nil {
		return err
	}

	for p.matchOp("<", "<=", ">", ">=") {
		if err := p.parseAdditive(); err != nil {
			return err
		}
	}

	return nil
}

// parseAdditive validates left-associative "+" and "-" chains.
func (p *formulaParser) parseAdditive() error {
	if err := p.parseMultiplicative(); err != nil {
		return err
	}

	for p.matchOp("+", "-") {
		if err := p.parseMultiplicative(); err != nil {
			return err
		}
	}

	return nil
}

// parseMultiplicative validates left-associative "*", "/", and "%" chains.
func (p *formulaParser) parseMultiplicative() error {
	if err := p.parseUnary(); err != nil {
		return err
	}

	for p.matchOp("*", "/", "%") {
		if err := p.parseUnary(); err != nil {
			return err
		}
	}

	return nil
}

// parseUnary validates right-associative unary "-", "+", and "!" prefixes
// before delegating to parsePrimary. Guards nesting depth via enter/leave.
func (p *formulaParser) parseUnary() error {
	if err := p.enter(); err != nil {
		return err
	}
	defer p.leave()

	if p.matchOp("-", "+", "!") {
		return p.parseUnary()
	}

	return p.parsePrimary()
}

// parsePrimary validates numbers, strings, booleans, field references, and
// parenthesized ternary expressions. Returns errFormulaMissingParen for
// unclosed '(' or errFormulaUnexpectedTok for any other token.
func (p *formulaParser) parsePrimary() error {
	tok := p.next()

	switch tok.kind {
	case ftNumber, ftString, ftBool, ftField:
		return nil
	case ftLParen:
		if err := p.parseTernary(); err != nil {
			return err
		}

		if p.peek().kind != ftRParen {
			return errFormulaMissingParen
		}

		p.next()

		return nil
	case ftEOF, ftOp, ftRParen, ftQuestion, ftColon:
		return fmt.Errorf("%w: %q", errFormulaUnexpectedTok, tok.val)
	default:
		return fmt.Errorf("%w: %q", errFormulaUnexpectedTok, tok.val)
	}
}

// ValidateSetValueFormula checks that a set_value action formula matches the
// safe expression grammar enforced by the frontend evaluator, or qualifies as a
// plain unquoted text literal such as "PASS" or "Alpha".
//
// Steps:
//  1. Reject blank/whitespace-only formulas with ErrInvalidFormula wrapping
//     errFormulaEmpty.
//  2. Lex with lexFormula and parse with formulaParser.parseTernary; accept if
//     all tokens through ftEOF are consumed.
//  3. Otherwise accept if isPlainFormulaLiteral returns true.
//  4. Otherwise return ErrInvalidFormula wrapping the lex error, the parse
//     error, or errFormulaUnexpectedTok for unconsumed trailing tokens.
func ValidateSetValueFormula(formula string) error {
	if strings.TrimSpace(formula) == "" {
		return fmt.Errorf("%w: %w", ErrInvalidFormula, errFormulaEmpty)
	}

	var parseErr error

	tokens, lexErr := lexFormula(formula)
	if lexErr == nil && len(tokens) > 1 {
		p := &formulaParser{tokens: tokens}
		if parseErr = p.parseTernary(); parseErr == nil && p.peek().kind == ftEOF {
			return nil
		}
	}

	if isPlainFormulaLiteral(formula) {
		return nil
	}

	if lexErr != nil {
		return fmt.Errorf("%w: %w", ErrInvalidFormula, lexErr)
	}

	if parseErr != nil {
		return fmt.Errorf("%w: %w", ErrInvalidFormula, parseErr)
	}

	return fmt.Errorf("%w: %w", ErrInvalidFormula, errFormulaUnexpectedTok)
}

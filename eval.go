package dsl2ast

import (
	"errors"
	"fmt"
	"strconv"
)

// Sentinel errors returned by Eval and its helpers.
var (
	ErrEvalType     = errors.New("eval: unsupported type comparison")
	ErrUnknownOp    = errors.New("eval: unknown operator")
	ErrNotBoolean   = errors.New("eval: top-level expression must be boolean")
	ErrUnexpected   = errors.New("eval: unexpected value node")
	ErrConvertFloat = errors.New("eval: cannot convert to float64")
)

// Eval evaluates a parsed condition DSL expression against field data.
//
// Evaluation rules:
//   - The top-level node must be *BinaryExpr; bare literals, identifiers, value
//     BinaryExpr structs, or nil return ErrNotBoolean.
//   - AND and OR short-circuit left-to-right: if the left operand determines
//     the outcome, the right operand is not evaluated.
//   - Comparison operators (EQ, NEQ, GT, LT, GTE, LTE) resolve both sides via
//     resolveValue and compare them via compareValues.
//   - Missing fields evaluate to nil. For nil operands, EQ/NEQ compare Go nil
//     equality (so missing == missing is true and missing != "x" is true) while
//     ordering operators return false, nil.
//   - String-vs-string EQ/NEQ compare exact text (so "001" == "1" and
//     "1.0" == "1" evaluate false). Mixed-type comparisons (for example, a
//     numeric-string field against a float64 literal) and ordering operators
//     coerce through float64. Ordering on non-numeric values or booleans
//     returns ErrEvalType; non-numeric EQ/NEQ fall back to fmt.Sprintf("%v")
//     string comparison.
//   - Unrecognized operator tokens return ErrUnknownOp.
func Eval(expr Expr, data map[string]any) (bool, error) {
	switch e := expr.(type) {
	case *BinaryExpr:
		switch e.Op { //nolint:exhaustive // non-operator token types never appear as Op in BinaryExpr
		case AND:
			l, err := Eval(e.Left, data)
			if err != nil {
				return false, err
			}

			if !l {
				return false, nil
			}

			return Eval(e.Right, data)
		case OR:
			l, err := Eval(e.Left, data)
			if err != nil {
				return false, err
			}

			if l {
				return true, nil
			}

			return Eval(e.Right, data)
		case EQ, NEQ, GT, LT, GTE, LTE:
			lv, err := resolveValue(e.Left, data)
			if err != nil {
				return false, err
			}

			rv, err := resolveValue(e.Right, data)
			if err != nil {
				return false, err
			}

			return compareValues(lv, rv, e.Op)
		default:
			return false, fmt.Errorf("%w: %s", ErrUnknownOp, e.Op)
		}
	default:
		return false, fmt.Errorf("%w: got %T", ErrNotBoolean, expr)
	}
}

// resolveValue extracts the runtime value of an AST operand. *Identifier
// looks up data[e.Name] (returning nil when absent), *Literal returns e.Value,
// and nested *BinaryExpr nodes are evaluated recursively via Eval. Any other
// node type returns ErrUnexpected.
func resolveValue(expr Expr, data map[string]any) (any, error) {
	switch e := expr.(type) {
	case *Identifier:
		return data[e.Name], nil
	case *Literal:
		return e.Value, nil
	case *BinaryExpr:
		result, err := Eval(expr, data)
		if err != nil {
			return nil, err
		}

		return result, nil
	default:
		return nil, fmt.Errorf("%w: %T", ErrUnexpected, expr)
	}
}

// compareValues compares two resolved values according to op. Precedence is:
//  1. nil check: EQ/NEQ compare l == r / l != r; ordering ops return false, nil.
//  2. bool pair: EQ/NEQ compare booleans; ordering ops return ErrEvalType.
//  3. string pair for EQ/NEQ: exact string equality so "001" == "1" and
//     "1.0" == "1" do not coerce through float64.
//  4. numeric pair: coerces both sides via toFloat64Pair and applies all six
//     comparison operators (including ordering on numeric strings and
//     mixed string-vs-number equality).
//  5. string fallback: formats both values with fmt.Sprintf("%v") for EQ/NEQ;
//     ordering ops return ErrEvalType.
func compareValues(l, r any, op TokenType) (bool, error) {
	if l == nil || r == nil {
		switch op { //nolint:exhaustive // non-operator token types never appear as op in compareValues
		case EQ:
			return l == r, nil
		case NEQ:
			return l != r, nil
		}

		return false, nil
	}

	// bool == bool
	lb, lok := l.(bool)
	rb, rok := r.(bool)

	if lok && rok {
		switch op { //nolint:exhaustive // non-operator token types never appear as op in compareValues
		case EQ:
			return lb == rb, nil
		case NEQ:
			return lb != rb, nil
		}

		return false, fmt.Errorf("%w: cannot apply %s to bool", ErrEvalType, op)
	}

	// Exact string equality when both operands are strings so "001" == "1"
	// and "1.0" == "1" do not coerce through float64. Ordering ops (<, >, <=, >=)
	// still fall through to numeric coercion for numeric-string fields.
	if ls, lok := l.(string); lok {
		if rs, rok := r.(string); rok && (op == EQ || op == NEQ) {
			if op == EQ {
				return ls == rs, nil
			}

			return ls != rs, nil
		}
	}

	// numeric comparison (coerce strings to float64)
	lf, rf, err := toFloat64Pair(l, r)
	if err == nil {
		switch op { //nolint:exhaustive // non-operator token types never appear as op in compareValues
		case EQ:
			return lf == rf, nil
		case NEQ:
			return lf != rf, nil
		case GT:
			return lf > rf, nil
		case LT:
			return lf < rf, nil
		case GTE:
			return lf >= rf, nil
		case LTE:
			return lf <= rf, nil
		}
	}

	// string fallback
	ls := fmt.Sprintf("%v", l)
	rs := fmt.Sprintf("%v", r)

	switch op { //nolint:exhaustive // non-operator token types never appear as op in compareValues
	case EQ:
		return ls == rs, nil
	case NEQ:
		return ls != rs, nil
	}

	return false, fmt.Errorf("%w: cannot apply %s to non-numeric values", ErrEvalType, op)
}

// toFloat64Pair converts both operands with toFloat64, returning the first
// conversion error encountered.
func toFloat64Pair(l, r any) (lf, rf float64, err error) {
	lf, err = toFloat64(l)
	if err != nil {
		return 0, 0, err
	}

	rf, err = toFloat64(r)
	if err != nil {
		return 0, 0, err
	}

	return lf, rf, nil
}

// toFloat64 converts float64, int64, int, or numeric string values to float64.
// Strings are parsed with strconv.ParseFloat; any other type returns
// ErrConvertFloat.
func toFloat64(v any) (float64, error) {
	switch x := v.(type) {
	case float64:
		return x, nil
	case int64:
		return float64(x), nil
	case int:
		return float64(x), nil
	case string:
		return strconv.ParseFloat(x, 64)
	}

	return 0, fmt.Errorf("%w: %T", ErrConvertFloat, v)
}

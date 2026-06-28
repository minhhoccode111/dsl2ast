package dsl2ast

import (
	"errors"
	"fmt"
	"strconv"
)

var (
	ErrEvalType     = errors.New("eval: unsupported type comparison")
	ErrUnknownOp    = errors.New("eval: unknown operator")
	ErrNotBoolean   = errors.New("eval: top-level expression must be boolean")
	ErrUnexpected   = errors.New("eval: unexpected value node")
	ErrConvertFloat = errors.New("eval: cannot convert to float64")
)

// Eval evaluates a parsed DSL expression against field data.
// Returns false (not failed) when a field is missing or a type mismatch occurs.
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

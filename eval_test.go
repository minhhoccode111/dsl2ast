package dsl2ast

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// helpers to build AST nodes inline.
func ident(name string) *Identifier { return &Identifier{Kind: "identifier", Name: name} }
func lit(v any) *Literal            { return &Literal{Kind: "literal", Value: v} }
func binop(l Expr, op TokenType, r Expr) *BinaryExpr {
	return &BinaryExpr{Kind: "binary", Left: l, Op: op, Right: r}
}

func TestEval_Comparison(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		expr Expr
		data map[string]any
		want bool
	}{
		{"eq true", binop(ident("x"), EQ, lit(5.0)), map[string]any{"x": 5.0}, true},
		{"eq false", binop(ident("x"), EQ, lit(5.0)), map[string]any{"x": 6.0}, false},
		{"neq true", binop(ident("x"), NEQ, lit(5.0)), map[string]any{"x": 6.0}, true},
		{"neq false", binop(ident("x"), NEQ, lit(5.0)), map[string]any{"x": 5.0}, false},
		{"gt true", binop(ident("x"), GT, lit(5.0)), map[string]any{"x": 6.0}, true},
		{"gt false", binop(ident("x"), GT, lit(5.0)), map[string]any{"x": 5.0}, false},
		{"lt true", binop(ident("x"), LT, lit(5.0)), map[string]any{"x": 4.0}, true},
		{"lt false", binop(ident("x"), LT, lit(5.0)), map[string]any{"x": 5.0}, false},
		{"gte equal", binop(ident("x"), GTE, lit(5.0)), map[string]any{"x": 5.0}, true},
		{"gte greater", binop(ident("x"), GTE, lit(5.0)), map[string]any{"x": 6.0}, true},
		{"gte false", binop(ident("x"), GTE, lit(5.0)), map[string]any{"x": 4.0}, false},
		{"lte equal", binop(ident("x"), LTE, lit(5.0)), map[string]any{"x": 5.0}, true},
		{"lte less", binop(ident("x"), LTE, lit(5.0)), map[string]any{"x": 4.0}, true},
		{"lte false", binop(ident("x"), LTE, lit(5.0)), map[string]any{"x": 6.0}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := Eval(tt.expr, tt.data)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestEval_BoolComparison(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		expr Expr
		data map[string]any
		want bool
	}{
		{"bool eq true", binop(ident("x"), EQ, lit(true)), map[string]any{"x": true}, true},
		{"bool eq false", binop(ident("x"), EQ, lit(true)), map[string]any{"x": false}, false},
		{"bool neq true", binop(ident("x"), NEQ, lit(false)), map[string]any{"x": true}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := Eval(tt.expr, tt.data)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestEval_BoolOrderingError(t *testing.T) {
	t.Parallel()

	for _, op := range []TokenType{GT, LT, GTE, LTE} {
		t.Run(string(op), func(t *testing.T) {
			t.Parallel()

			expr := binop(ident("x"), op, lit(true))
			_, err := Eval(expr, map[string]any{"x": true})
			assert.ErrorIs(t, err, ErrEvalType)
		})
	}
}

func TestEval_StringComparison(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		expr Expr
		data map[string]any
		want bool
	}{
		{"str eq match", binop(ident("x"), EQ, lit("hello")), map[string]any{"x": "hello"}, true},
		{"str eq no match", binop(ident("x"), EQ, lit("hello")), map[string]any{"x": "world"}, false},
		{"str neq", binop(ident("x"), NEQ, lit("hello")), map[string]any{"x": "world"}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := Eval(tt.expr, tt.data)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestEval_StringOrderingError(t *testing.T) {
	t.Parallel()

	expr := binop(ident("x"), GT, lit("b"))
	_, err := Eval(expr, map[string]any{"x": "a"})
	assert.ErrorIs(t, err, ErrEvalType)
}

func TestEval_NumericCoercion(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		data map[string]any
		want bool
	}{
		// field value is a numeric string; literal is float64 from the parser
		{"string field eq number literal", map[string]any{"score": "85"}, true},
		{"string field gt number literal", map[string]any{"score": "90"}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			expr := binop(ident("score"), EQ, lit(85.0))
			got, err := Eval(expr, tt.data)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestEval_NilHandling(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		expr Expr
		data map[string]any
		want bool
	}{
		{"missing field eq literal returns false", binop(ident("missing"), EQ, lit(5.0)), map[string]any{}, false},
		{"missing field neq literal returns true", binop(ident("missing"), NEQ, lit(5.0)), map[string]any{}, true},
		{"nil eq nil is true", binop(ident("a"), EQ, ident("b")), map[string]any{}, true},
		{"nil neq nil is false", binop(ident("a"), NEQ, ident("b")), map[string]any{}, false},
		{"nil ordering returns false", binop(ident("missing"), GT, lit(0.0)), map[string]any{}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := Eval(tt.expr, tt.data)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestEval_AndShortCircuit(t *testing.T) {
	t.Parallel()

	// left is false; right references a field with an invalid type comparison.
	// If short-circuit works, no error should surface.
	expr := binop(
		binop(ident("x"), EQ, lit(true)), // x=false → false, triggers short-circuit
		AND,
		binop(ident("x"), GT, lit(true)), // would error if evaluated
	)
	got, err := Eval(expr, map[string]any{"x": false})
	require.NoError(t, err)
	assert.False(t, got)
}

func TestEval_OrShortCircuit(t *testing.T) {
	t.Parallel()

	expr := binop(
		binop(ident("x"), EQ, lit(true)),
		OR,
		binop(ident("x"), GT, lit(true)), // would error if evaluated
	)
	got, err := Eval(expr, map[string]any{"x": true})
	require.NoError(t, err)
	assert.True(t, got)
}

func TestEval_AndOrLogic(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		data map[string]any
		want bool
	}{
		{"both true", map[string]any{"a": true, "b": true}, true},
		{"left false", map[string]any{"a": false, "b": true}, false},
		{"right false", map[string]any{"a": true, "b": false}, false},
		{"both false", map[string]any{"a": false, "b": false}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			expr := binop(
				binop(ident("a"), EQ, lit(true)),
				AND,
				binop(ident("b"), EQ, lit(true)),
			)
			got, err := Eval(expr, tt.data)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestEval_IdentifierComparison(t *testing.T) {
	t.Parallel()

	expr := binop(ident("a"), EQ, ident("b"))
	got, err := Eval(expr, map[string]any{"a": "hello", "b": "hello"})
	require.NoError(t, err)
	assert.True(t, got)

	got, err = Eval(expr, map[string]any{"a": "hello", "b": "world"})
	require.NoError(t, err)
	assert.False(t, got)
}

func TestEval_TopLevelNonBooleanError(t *testing.T) {
	t.Parallel()

	// Passing a raw *Identifier (not a BinaryExpr) as top-level should error
	_, err := Eval(ident("x"), map[string]any{"x": true})
	assert.Error(t, err)
}

func TestEval_Integration(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		dsl   string
		data  map[string]any
		want  bool
		isErr bool
	}{
		{
			name: "complex expression true",
			dsl:  `[rd_name1] == true && [rd_name1] == [rd_another_name1] || ([d_num2] != 5 && [t_name3] == "hello")`,
			data: map[string]any{"rd_name1": true, "rd_another_name1": true, "d_num2": 6.0, "t_name3": "hello"},
			want: true,
		},
		{
			name: "complex expression first branch",
			dsl:  `[rd_name1] == true && [rd_name1] == [rd_another_name1] || ([d_num2] != 5 && [t_name3] == "hello")`,
			data: map[string]any{"rd_name1": true, "rd_another_name1": true},
			want: true,
		},
		{
			name: "complex expression false",
			dsl:  `[rd_name1] == true && [rd_name1] == [rd_another_name1] || ([d_num2] != 5 && [t_name3] == "hello")`,
			data: map[string]any{"rd_name1": false, "rd_another_name1": false, "d_num2": 5.0, "t_name3": "world"},
			want: false,
		},
		{
			name: "numeric string coercion via DSL",
			dsl:  `[score] >= 60`,
			data: map[string]any{"score": "75"},
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			expr, err := Parse(tt.dsl)
			require.NoError(t, err)

			got, err := Eval(expr, tt.data)
			if tt.isErr {
				assert.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tt.want, got)
			}
		})
	}
}

func TestEval_UnknownOperatorError(t *testing.T) {
	t.Parallel()

	expr := &BinaryExpr{Kind: "binary", Left: ident("x"), Op: "UNKNOWN", Right: lit(1.0)}
	_, err := Eval(expr, map[string]any{"x": 1.0})
	require.Error(t, err)
	assert.False(t, errors.Is(err, ErrEvalType))
}

func TestEval_StringEqualityAndNegativeNumbers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		dsl  string
		data map[string]any
		want bool
	}{
		{"leading zero string eq literal false", `[code] == "1"`, map[string]any{"code": "001"}, false},
		{"decimal string eq int string false", `[code] == "1"`, map[string]any{"code": "1.0"}, false},
		{"leading zero string neq literal true", `[code] != "1"`, map[string]any{"code": "001"}, true},
		{"exact numeric string eq true", `[code] == "001"`, map[string]any{"code": "001"}, true},
		{"mixed string field eq number literal", `[score] == 85`, map[string]any{"score": "85"}, true},
		{"mixed decimal string eq number literal", `[score] == 85`, map[string]any{"score": "85.0"}, true},
		{"numeric string ordering gte", `[score] >= "60"`, map[string]any{"score": "75"}, true},
		{"numeric string ordering gt", `[score] > "2"`, map[string]any{"score": "10"}, true},
		{"negative number comparison true", `[temp] < -5`, map[string]any{"temp": -10.0}, true},
		{"negative number comparison false", `[temp] < -5`, map[string]any{"temp": -3.0}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			expr, err := Parse(tt.dsl)
			require.NoError(t, err)

			got, err := Eval(expr, tt.data)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

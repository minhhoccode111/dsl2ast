package dsl2ast

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParse_ValidExpression(t *testing.T) {
	t.Parallel()

	input := `[rd_name1] == true && [rd_name1] == [rd_another_name1] || ([d_num2] != 5 && [t_name3] == "hello")`

	expr, err := Parse(input)
	require.NoError(t, err)
	require.NotNil(t, expr)

	// Verify it's a binary expression with OR at the top level
	binExpr, ok := expr.(*BinaryExpr)
	require.True(t, ok, "expected BinaryExpr at root")
	assert.Equal(t, OR, binExpr.Op)

	// Verify JSON serialization works
	data, err := json.Marshal(expr)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"op":"||"`)
	// Note: && is escaped as \u0026\u0026 in JSON
	assert.Contains(t, string(data), `\u0026\u0026`)
	assert.Contains(t, string(data), `"name":"rd_name1"`)
	assert.Contains(t, string(data), `"value":"hello"`)
}

func TestParse_SimpleComparison(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    string
		wantOp   TokenType
		wantLeft string
	}{
		{"equality", `[x] == 5`, EQ, "x"},
		{"not equal", `[y] != "test"`, NEQ, "y"},
		{"greater than", `[z] > 10`, GT, "z"},
		{"less than", `[a] < 20`, LT, "a"},
		{"greater or equal", `[b] >= 30`, GTE, "b"},
		{"less or equal", `[c] <= 40`, LTE, "c"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			expr, err := Parse(tt.input)
			require.NoError(t, err)

			binExpr, ok := expr.(*BinaryExpr)
			require.True(t, ok)
			assert.Equal(t, tt.wantOp, binExpr.Op)

			ident, ok := binExpr.Left.(*Identifier)
			require.True(t, ok)
			assert.Equal(t, tt.wantLeft, ident.Name)
		})
	}
}

func TestParse_Literals(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		input     string
		wantValue any
	}{
		{"boolean true", `[x] == true`, true},
		{"boolean false", `[x] == false`, false},
		{"string", `[x] == "hello"`, "hello"},
		{"integer", `[x] == 42`, 42.0},
		{"float", `[x] == 3.14`, 3.14},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			expr, err := Parse(tt.input)
			require.NoError(t, err)

			binExpr, ok := expr.(*BinaryExpr)
			require.True(t, ok)

			lit, ok := binExpr.Right.(*Literal)
			require.True(t, ok)
			assert.Equal(t, tt.wantValue, lit.Value)
		})
	}
}

func TestParse_LogicalOperators(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		input  string
		wantOp TokenType
	}{
		{"and", `[x] == 1 && [y] == 2`, AND},
		{"or", `[x] == 1 || [y] == 2`, OR},
		{"and precedence", `[a] == 1 && [b] == 2 || [c] == 3`, OR}, // OR at top
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			expr, err := Parse(tt.input)
			require.NoError(t, err)

			binExpr, ok := expr.(*BinaryExpr)
			require.True(t, ok)
			assert.Equal(t, tt.wantOp, binExpr.Op)
		})
	}
}

func TestParse_Parentheses(t *testing.T) {
	t.Parallel()

	input := `([x] == 1 || [y] == 2) && [z] == 3`

	expr, err := Parse(input)
	require.NoError(t, err)

	// Top level should be AND
	binExpr, ok := expr.(*BinaryExpr)
	require.True(t, ok)
	assert.Equal(t, AND, binExpr.Op)

	// Left side should be OR (from parentheses)
	leftBin, ok := binExpr.Left.(*BinaryExpr)
	require.True(t, ok)
	assert.Equal(t, OR, leftBin.Op)
}

func TestParse_EmptyString(t *testing.T) {
	t.Parallel()

	expr, err := Parse("")
	assert.Error(t, err)
	assert.Nil(t, expr)
	assert.Contains(t, err.Error(), "unexpected token")
}

func TestParse_UnknownToken(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
	}{
		{"invalid character", `[x] @ 5`},
		{"single ampersand", `[x] & [y]`},
		{"single pipe", `[x] | [y]`},
		{"single equals", `[x] = 5`},
		{"unknown word", `[x] == maybe`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			expr, err := Parse(tt.input)
			assert.Error(t, err)
			assert.Nil(t, expr)
		})
	}
}

func TestParse_UnclosedIdentifier(t *testing.T) {
	t.Parallel()

	expr, err := Parse(`[x == 5`)
	assert.Error(t, err)
	assert.Nil(t, expr)
	assert.Contains(t, err.Error(), "unclosed identifier")
}

func TestParse_UnclosedString(t *testing.T) {
	t.Parallel()

	expr, err := Parse(`[x] == "hello`)
	assert.Error(t, err)
	assert.Nil(t, expr)
	assert.Contains(t, err.Error(), "unclosed string")
}

func TestParse_MissingClosingParen(t *testing.T) {
	t.Parallel()

	expr, err := Parse(`([x] == 5`)
	assert.Error(t, err)
	assert.Nil(t, expr)
	assert.Contains(t, err.Error(), "expected ')'")
}

func TestParse_InvalidNumber(t *testing.T) {
	t.Parallel()

	// This should actually parse fine since "1.2.3" will be tokenized as "1.2" followed by ".3"
	// But let's test that the parser handles unexpected tokens
	expr, err := Parse(`[x] == 1.2.3`)
	assert.Error(t, err)
	assert.Nil(t, expr)
}

func TestParse_ComplexNested(t *testing.T) {
	t.Parallel()

	input := `([a] == 1 && [b] == 2) || ([c] == 3 && ([d] == 4 || [e] == 5))`

	expr, err := Parse(input)
	require.NoError(t, err)
	require.NotNil(t, expr)

	// Verify it's a binary expression
	binExpr, ok := expr.(*BinaryExpr)
	require.True(t, ok)
	assert.Equal(t, OR, binExpr.Op)

	// Verify both sides are binary expressions
	_, ok = binExpr.Left.(*BinaryExpr)
	assert.True(t, ok)
	_, ok = binExpr.Right.(*BinaryExpr)
	assert.True(t, ok)
}

func TestParse_IdentifierComparison(t *testing.T) {
	t.Parallel()

	input := `[field1] == [field2]`

	expr, err := Parse(input)
	require.NoError(t, err)

	binExpr, ok := expr.(*BinaryExpr)
	require.True(t, ok)
	assert.Equal(t, EQ, binExpr.Op)

	leftIdent, ok := binExpr.Left.(*Identifier)
	require.True(t, ok)
	assert.Equal(t, "field1", leftIdent.Name)

	rightIdent, ok := binExpr.Right.(*Identifier)
	require.True(t, ok)
	assert.Equal(t, "field2", rightIdent.Name)
}

func TestParse_WhitespaceNegativeNumbersAndEscapes(t *testing.T) {
	t.Parallel()

	t.Run("skips tabs and newlines", func(t *testing.T) {
		t.Parallel()

		expr, err := Parse("[a] == 1\n\t&&\r\n[b] == 2")
		require.NoError(t, err)

		bin, ok := expr.(*BinaryExpr)
		require.True(t, ok)
		assert.Equal(t, AND, bin.Op)
	})

	t.Run("parses negative integer and float literals", func(t *testing.T) {
		t.Parallel()

		for _, tc := range []struct {
			input string
			want  float64
		}{
			{`[temp] < -5`, -5.0},
			{`[x] == -3.14`, -3.14},
		} {
			expr, err := Parse(tc.input)
			require.NoError(t, err)

			bin, ok := expr.(*BinaryExpr)
			require.True(t, ok)

			lit, ok := bin.Right.(*Literal)
			require.True(t, ok)
			assert.Equal(t, tc.want, lit.Value)
		}
	})

	t.Run("rejects bare minus not followed by digit", func(t *testing.T) {
		t.Parallel()

		for _, input := range []string{`[x] == - 5`, `[x] == -a`} {
			expr, err := Parse(input)
			require.ErrorIs(t, err, ErrUnknownToken)
			assert.Nil(t, expr)
		}
	})

	t.Run("decodes valid string escape sequences", func(t *testing.T) {
		t.Parallel()

		for _, tc := range []struct {
			input string
			want  string
		}{
			{`[s] == "say \"hi\""`, `say "hi"`},
			{`[s] == "a\\b"`, `a\b`},
			{`[s] == "line1\nline2\t!\r"`, "line1\nline2\t!\r"},
		} {
			expr, err := Parse(tc.input)
			require.NoError(t, err)

			bin, ok := expr.(*BinaryExpr)
			require.True(t, ok)

			lit, ok := bin.Right.(*Literal)
			require.True(t, ok)
			assert.Equal(t, tc.want, lit.Value)
		}
	})

	t.Run("rejects invalid escape sequence", func(t *testing.T) {
		t.Parallel()

		_, err := Parse(`[s] == "bad\q"`)
		require.ErrorIs(t, err, ErrInvalidEscape)
	})

	t.Run("rejects unclosed trailing backslash", func(t *testing.T) {
		t.Parallel()

		_, err := Parse(`[s] == "abc\`)
		require.ErrorIs(t, err, ErrUnclosedString)
	})
}

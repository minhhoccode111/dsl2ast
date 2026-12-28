package dsl2ast

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIdentifiers(t *testing.T) {
	t.Parallel()

	expr, err := Parse(`([a] == 1 && [b] != "x") || [a] == [c]`)
	require.NoError(t, err)

	assert.Equal(t, []string{"a", "b", "a", "c"}, Identifiers(expr))
	assert.Empty(t, Identifiers(nil))
}

func TestParse_RejectsTrailingTokens(t *testing.T) {
	t.Parallel()

	for _, input := range []string{
		`[a] == true [b]`,
		`[a] == 1 )`,
		`[a] == 1 "extra"`,
	} {
		expr, err := Parse(input)
		require.Error(t, err, "input: %s", input)
		assert.Nil(t, expr)
	}
}

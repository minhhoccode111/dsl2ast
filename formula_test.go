package dsl2ast

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateSetValueFormula(t *testing.T) {
	t.Parallel()

	valid := []string{
		`"hello world"`,
		`'single quoted'`,
		`"Red\x1fGreen"`,
		`"line1\nline2\t\\\"\u0041"`,
		`1 + 2 * 3`,
		`([n.number] + [n.number]) * 2`,
		`-5 + +2`,
		`[t.text] + " suffix"`,
		`[n.score] >= 50 ? "PASS" : "FAIL"`,
		`!false && true`,
		`Alpha`,
		`PASS`,
		`N/A`,
		`Option 1`,
		`Đạt`,
		`31-05-2026`,
	}

	for _, f := range valid {
		t.Run("valid/"+f, func(t *testing.T) {
			t.Parallel()
			require.NoError(t, ValidateSetValueFormula(f))
		})
	}

	invalid := []string{
		``,
		`   `,
		`alert(1)`,
		`fetch('/api/admin/users')`,
		`this.constructor.constructor("return process")()`,
		"`${alert(1)}`",
		`1; alert(1)`,
		`[n.x] +`,
		`"unterminated`,
		`"bad\qescape"`,
		`[]`,
		strings.Repeat("(", 70) + "1" + strings.Repeat(")", 70),
	}

	for _, f := range invalid {
		t.Run("invalid/"+f, func(t *testing.T) {
			t.Parallel()

			err := ValidateSetValueFormula(f)
			require.Error(t, err)
			assert.ErrorIs(t, err, ErrInvalidFormula)
		})
	}

	t.Run("preserves specific parse error for missing colon", func(t *testing.T) {
		t.Parallel()

		err := ValidateSetValueFormula(`true ? "yes"`)
		require.ErrorIs(t, err, ErrInvalidFormula)
		assert.ErrorIs(t, err, errFormulaMissingColon)
	})
}

package parser

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParse_RejectsUnexpectedCharacters(t *testing.T) {
	source := "type A {\n  a: String\n}\n# note\ntype B {\n  b: Int\n}\n"

	_, err := Parse(source)
	require.Error(t, err)
	assert.Contains(t, err.Error(), `unexpected character "#"`)

	result := ParseWithDiagnostics(source)
	assert.False(t, result.Valid)
	require.NotEmpty(t, result.Diagnostics)
	assert.Equal(t, 4, result.Diagnostics[0].StartLine)

	_, err = Format(source)
	assert.Error(t, err)
}

func TestParse_RejectsNestedNamedArguments(t *testing.T) {
	_, err := Parse(`type A { j: JSON @default(a: b: 1) }`)
	assert.ErrorContains(t, err, "nested named arguments")

	deep := "type A { j: JSON @default(" + strings.Repeat("k:", 1_000_000) + "1) }"
	_, err = Parse(deep)
	assert.ErrorContains(t, err, "nested named arguments")
}

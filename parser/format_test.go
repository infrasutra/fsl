package parser

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFormat_CanonicalizesSchema(t *testing.T) {
	input := `@description("Blog")
@icon("newspaper")
type Article{
title:String! @maxLength(200) @minLength(1)
slug:[String!]!@maxItems(10)@minItems(1)
slices:JSON! @slices(cta: CtaSlice,hero: HeroSlice)
status:"draft"|"published"!
}

enum Status{draft,published,archived}`

	formatted, err := Format(input)
	require.NoError(t, err)

	expected := `@icon("newspaper")
@description("Blog")
type Article {
  title: String! @minLength(1) @maxLength(200)
  slug: [String!]! @minItems(1) @maxItems(10)
  slices: JSON! @slices(cta: "CtaSlice", hero: "HeroSlice")
  status: "draft" | "published"!
}

enum Status {
  draft,
  published,
  archived
}
`

	assert.Equal(t, expected, formatted)
}

func TestFormat_InvalidSchemaReturnsError(t *testing.T) {
	_, err := Format(`type Post { title:`)
	assert.Error(t, err)
}

func TestFormatSchemaNil(t *testing.T) {
	assert.Equal(t, "", FormatSchema(nil))
}

func TestFormat_KeepsStringsVerbatim(t *testing.T) {
	input := "type Address {\n  zip: String @pattern(\"^\\d{5}$\") @label(\"Say \\\"hi\\\"\")\n}\n"

	once, err := Format(input)
	require.NoError(t, err)
	twice, err := Format(once)
	require.NoError(t, err)

	assert.Equal(t, input, once)
	assert.Equal(t, once, twice)
}

func TestFormat_RefusesSourceWithComments(t *testing.T) {
	for name, input := range map[string]string{
		"line comment":     "// Blog\ntype Post {\n  title: String\n}\n",
		"trailing comment": "type Post {\n  title: String // headline\n}\n",
		"block comment":    "/* Blog */\ntype Post {\n  title: String\n}\n",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Format(input)
			assert.ErrorIs(t, err, ErrFormatComments)
		})
	}
}

func TestFormatSchema_EscapesBareQuotesFromCode(t *testing.T) {
	schema := &Schema{Types: []TypeDef{{
		Name:       "Post",
		Decorators: []Decorator{{Name: DecDescription, Args: []any{`say "hi"`}}},
		Fields:     []FieldDef{{Name: "title", Type: "String"}},
	}}}

	out := FormatSchema(schema)
	assert.Contains(t, out, `@description("say \"hi\"")`)

	reparsed, err := Parse(out)
	require.NoError(t, err)
	require.Len(t, reparsed.Types[0].Decorators, 1)
	assert.Equal(t, []any{`say \"hi\"`}, reparsed.Types[0].Decorators[0].Args)
}

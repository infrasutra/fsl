package lsp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetPrepareRename_TypeName(t *testing.T) {
	doc := newDoc("type Article {\n  title: String!\n}")

	result := GetPrepareRename(doc, Position{Line: 0, Character: 6})
	require.NotNil(t, result, "should allow renaming type name")
	assert.Equal(t, "Article", result.Placeholder)
	assert.Equal(t, 0, result.Range.Start.Line)
}

func TestGetPrepareRename_EnumName(t *testing.T) {
	doc := newDoc("enum Status {\n  draft\n  published\n}")

	result := GetPrepareRename(doc, Position{Line: 0, Character: 6})
	require.NotNil(t, result, "should allow renaming enum name")
	assert.Equal(t, "Status", result.Placeholder)
}

func TestGetPrepareRename_FieldName_NotRenameable(t *testing.T) {
	doc := newDoc("type Post {\n  title: String!\n}")

	result := GetPrepareRename(doc, Position{Line: 1, Character: 3})
	assert.Nil(t, result, "field names should not be renameable")
}

func TestGetPrepareRename_EmptyPosition(t *testing.T) {
	doc := newDoc("type Post {\n  title: String!\n}")

	result := GetPrepareRename(doc, Position{Line: 2, Character: 0})
	assert.Nil(t, result, "closing brace position should not be renameable")
}

func TestGetPrepareRename_Keyword(t *testing.T) {
	doc := newDoc("type Post {\n  title: String!\n}")

	result := GetPrepareRename(doc, Position{Line: 0, Character: 1})
	assert.Nil(t, result, "keyword 'type' should not be renameable")
}

func TestGetRename_Type(t *testing.T) {
	doc := newDoc("type Article {\n  title: String!\n  author: Article\n}")

	edit := GetRename(doc, Position{Line: 0, Character: 6}, "BlogPost")
	require.NotNil(t, edit, "rename should produce edits")
	require.Contains(t, edit.Changes, doc.URI)

	edits := edit.Changes[doc.URI]
	assert.GreaterOrEqual(t, len(edits), 2, "should rename at least the definition and usage")

	for _, e := range edits {
		assert.Equal(t, "BlogPost", e.NewText)
	}
}

func TestGetRename_Enum(t *testing.T) {
	doc := newDoc("enum Status {\n  draft\n  published\n}\n\ntype Post {\n  status: Status\n}")

	edit := GetRename(doc, Position{Line: 0, Character: 6}, "PostStatus")
	require.NotNil(t, edit)

	edits := edit.Changes[doc.URI]
	assert.GreaterOrEqual(t, len(edits), 2, "should rename enum definition and field type reference")

	for _, e := range edits {
		assert.Equal(t, "PostStatus", e.NewText)
	}
}

func TestGetRename_NonRenameable(t *testing.T) {
	doc := newDoc("type Post {\n  title: String!\n}")

	edit := GetRename(doc, Position{Line: 1, Character: 3}, "heading")
	assert.Nil(t, edit, "field names should not produce rename edits")
}

func TestGetRename_NilDoc(t *testing.T) {
	doc := newDoc("type Post {\n  title: String!\n}")

	edit := GetRename(doc, Position{Line: 0, Character: 1}, "NewName")
	assert.Nil(t, edit, "keyword should not produce rename edits")
}

func TestFindRenameEdits_WholeWord(t *testing.T) {
	doc := newDoc("type Post {\n  title: String!\n  postId: Int\n}")

	edits := findRenameEdits(doc, "Post", "Article")

	for _, e := range edits {
		assert.Equal(t, e.Range.End.Character-e.Range.Start.Character, len("Post"))
		assert.Equal(t, "Article", e.NewText)
	}
}

func span(line, start, end int) Range {
	return Range{Start: Position{Line: line, Character: start}, End: Position{Line: line, Character: end}}
}

func TestRenameAndReferences_SkipStringsCommentsAndEnumValues(t *testing.T) {
	doc := newDoc(`@description("Hero banner")
type Hero {
  heading: String! @label("Hero")
}

// Hero blocks
enum Block {
  Hero
  Text
}

type Page {
	hero: Hero @relation
  block: Block
}
`)
	declaration, usage := span(1, 5, 9), span(12, 7, 11)
	pos := Position{Line: 1, Character: 6}

	edit := GetRename(doc, pos, "Banner")
	require.NotNil(t, edit)
	assert.Equal(t, []TextEdit{{Range: declaration, NewText: "Banner"}, {Range: usage, NewText: "Banner"}}, edit.Changes[doc.URI])

	tests := []struct {
		includeDeclaration bool
		want               []Range
	}{
		{true, []Range{declaration, usage}},
		{false, []Range{usage}},
	}
	for _, tt := range tests {
		var got []Range
		for _, loc := range GetReferences(doc, pos, tt.includeDeclaration) {
			got = append(got, loc.Range)
		}
		assert.Equal(t, tt.want, got, "includeDeclaration=%v", tt.includeDeclaration)
	}
}

func TestHandler_RenameAndReferencesSpanSchemaDirectory(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"a.fsl": "type Author {\n  name: String!\n}\n",
		"b.fsl": "type Book {\n  author: Author @relation\n}\n",
	}
	for name, content := range files {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
	}
	aURI := pathToURI(filepath.Join(dir, "a.fsl"), runtime.GOOS)
	bURI := pathToURI(filepath.Join(dir, "b.fsl"), runtime.GOOS)
	declaration, usage := span(0, 5, 11), span(1, 10, 16)

	tests := []struct {
		open string
		pos  Position
	}{
		{"a.fsl", declaration.Start},
		{"b.fsl", usage.Start},
	}
	for _, tt := range tests {
		t.Run("from "+tt.open, func(t *testing.T) {
			handler := NewHandler(&Server{documents: NewDocumentStore()})
			uri := pathToURI(filepath.Join(dir, tt.open), runtime.GOOS)
			handler.server.GetDocuments().Open(uri, files[tt.open], 1)
			at := TextDocumentPositionParams{TextDocument: TextDocumentIdentifier{URI: uri}, Position: tt.pos}

			prepared, err := handler.handlePrepareRename(mustJSON(t, at))
			require.NoError(t, err)
			require.NotNil(t, prepared.(*PrepareRenameResult))

			result, err := handler.handleRename(mustJSON(t, RenameParams{TextDocumentPositionParams: at, NewName: "Writer"}))
			require.NoError(t, err)
			edit := result.(*WorkspaceEdit)
			require.NotNil(t, edit)
			assert.Equal(t, map[string][]TextEdit{
				aURI: {{Range: declaration, NewText: "Writer"}},
				bURI: {{Range: usage, NewText: "Writer"}},
			}, edit.Changes)

			result, err = handler.handleReferences(mustJSON(t, ReferenceParams{TextDocumentPositionParams: at, Context: ReferenceContext{IncludeDeclaration: true}}))
			require.NoError(t, err)
			assert.Equal(t, []Location{{URI: aURI, Range: declaration}, {URI: bURI, Range: usage}}, result)
		})
	}
}

func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	return data
}

func TestRename_SlicesTargetsQuotedOrBare(t *testing.T) {
	doc := newDoc(`type Page {
  body: JSON! @slices(hero: "Hero", cta: Hero) @label("Hero")
}

type Hero {
  heading: String!
}
`)

	edit := GetRename(doc, Position{Line: 4, Character: 6}, "Banner")
	require.NotNil(t, edit)

	var got []Range
	for _, e := range edit.Changes[doc.URI] {
		got = append(got, e.Range)
	}
	assert.Equal(t, []Range{span(1, 29, 33), span(1, 41, 45), span(4, 5, 9)}, got)
}

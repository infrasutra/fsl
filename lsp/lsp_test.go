package lsp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/infrasutra/fsl/parser"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newDoc(content string) *Document {
	doc := NewDocument("file:///test.fsl", content, 1)
	doc.parse()
	return doc
}

const blogSchema = `
@icon("newspaper")
@description("Blog articles")
type Article {
  title: String! @maxLength(200)
  slug: String! @pattern("^[a-z0-9-]+$") @unique
  body: RichText
  views: Int @min(0)
  featured: Boolean @default(false)
  publishedAt: DateTime
  category: Category @relation
}

type Category {
  name: String!
  slug: String! @unique
}

enum Status {
  draft
  published
  archived
}
`

func TestNewDocument(t *testing.T) {
	doc := NewDocument("file:///test.fsl", "type Post { title: String! }", 1)
	assert.Equal(t, "file:///test.fsl", doc.URI)
	assert.Equal(t, "type Post { title: String! }", doc.Content)
	assert.Equal(t, 1, doc.Version)
}

func TestDocument_Parse(t *testing.T) {
	doc := newDoc("type Post { title: String! }")
	assert.NotNil(t, doc.GetSchema())
	assert.NotNil(t, doc.GetParseResult())
	assert.True(t, doc.GetParseResult().Valid)
}

func TestDocument_ParseInvalid(t *testing.T) {
	doc := newDoc("type Post { title: ")
	result := doc.GetParseResult()
	assert.NotNil(t, result)
	assert.False(t, result.Valid)
}

func TestDocument_GetWordAt(t *testing.T) {
	doc := newDoc("type Article {\n  title: String!\n}")

	t.Run("word on type name", func(t *testing.T) {
		word := doc.GetWordAt(Position{Line: 0, Character: 6})
		assert.Equal(t, "Article", word)
	})

	t.Run("word on field type", func(t *testing.T) {
		word := doc.GetWordAt(Position{Line: 1, Character: 10})
		assert.Equal(t, "String", word)
	})

	t.Run("empty position", func(t *testing.T) {
		word := doc.GetWordAt(Position{Line: 0, Character: 4})
		assert.Equal(t, "type", word)
	})
}

func TestDocument_GetLine(t *testing.T) {
	doc := newDoc("line0\nline1\nline2")
	assert.Equal(t, "line0", doc.GetLine(0))
	assert.Equal(t, "line1", doc.GetLine(1))
	assert.Equal(t, "line2", doc.GetLine(2))
	assert.Equal(t, "", doc.GetLine(99))
}

func TestDocumentStore(t *testing.T) {
	store := NewDocumentStore()

	t.Run("open and get", func(t *testing.T) {
		store.Open("file:///a.fsl", "type A { x: String! }", 1)
		doc := store.Get("file:///a.fsl")
		require.NotNil(t, doc)
		assert.Equal(t, "type A { x: String! }", doc.Content)
	})

	t.Run("update replaces content", func(t *testing.T) {
		store.Update("file:///a.fsl", "type A { y: Int! }", 2)
		doc := store.Get("file:///a.fsl")
		require.NotNil(t, doc)
		assert.Equal(t, "type A { y: Int! }", doc.Content)
		assert.Equal(t, 2, doc.Version)
	})

	t.Run("close removes document", func(t *testing.T) {
		store.Close("file:///a.fsl")
		doc := store.Get("file:///a.fsl")
		assert.Nil(t, doc)
	})

	t.Run("get nonexistent returns nil", func(t *testing.T) {
		assert.Nil(t, store.Get("file:///nonexistent.fsl"))
	})

	t.Run("all returns all open docs", func(t *testing.T) {
		store.Open("file:///x.fsl", "type X {}", 1)
		store.Open("file:///y.fsl", "type Y {}", 1)
		all := store.All()
		assert.Len(t, all, 2)
	})
}

func TestGetDiagnostics_ValidSchema(t *testing.T) {
	doc := newDoc("type Post { title: String! }")
	diags := GetDiagnostics(doc, []*Document{doc})
	assert.Empty(t, diags)
}

func TestGetDiagnostics_SyntaxError(t *testing.T) {
	doc := newDoc("type Post { title: ")
	diags := GetDiagnostics(doc, []*Document{doc})
	assert.NotEmpty(t, diags)
	assert.Equal(t, SeverityError, diags[0].Severity)
}

func TestGetDiagnostics_UnknownType(t *testing.T) {
	doc := newDoc("type Post { author: UnknownType! }")
	diags := GetDiagnostics(doc, []*Document{doc})
	assert.NotEmpty(t, diags)
}

func TestGetDiagnostics_EmptyDocument(t *testing.T) {
	doc := newDoc("")
	diags := GetDiagnostics(doc, []*Document{doc})
	assert.Empty(t, diags)
}

func TestGetDiagnostics_MultipleTypes(t *testing.T) {
	doc := newDoc(blogSchema)
	diags := GetDiagnostics(doc, []*Document{doc})

	for _, d := range diags {
		assert.NotEqual(t, SeverityError, d.Severity,
			"should not have errors, got: %v", d)
	}
}

func TestGetDiagnostics_CrossFileTypeReference(t *testing.T) {
	articleDoc := NewDocument("file:///article.fsl", "type Article {\n  author: Author! @relation\n}", 1)
	authorDoc := NewDocument("file:///author.fsl", "type Author {\n  name: String!\n}", 1)

	diags := GetDiagnostics(articleDoc, []*Document{articleDoc, authorDoc})
	for _, d := range diags {
		assert.NotEqual(t, SeverityError, d.Severity, "should not have unknown type error: %v", d)
	}
}

func TestConvertDiagnostic(t *testing.T) {
	t.Run("maps all fields", func(t *testing.T) {
		d := ConvertDiagnostic(fslDiag(1, 1, 5, 1, 10, "test error"))
		assert.Equal(t, SeverityError, d.Severity)
		assert.Equal(t, "test error", d.Message)

		assert.Equal(t, 0, d.Range.Start.Line)
		assert.Equal(t, 4, d.Range.Start.Character)
	})
}

func TestGetCompletions_FieldType(t *testing.T) {
	doc := newDoc("type Post {\n  title: \n}")
	completions := GetCompletions(doc, Position{Line: 1, Character: 9})
	require.NotNil(t, completions)
	assert.NotEmpty(t, completions.Items, "should suggest types after colon")
}

func TestGetCompletions_TopLevel(t *testing.T) {
	doc := newDoc("type Post {\n  title: String!\n}\n")
	completions := GetCompletions(doc, Position{Line: 3, Character: 0})
	require.NotNil(t, completions)

	hasType := false
	for _, item := range completions.Items {
		if item.Label == "type" {
			hasType = true
		}
	}
	assert.True(t, hasType, "should suggest 'type' keyword at top level")
}

func TestGetCompletions_Decorator(t *testing.T) {
	doc := newDoc("type Post {\n  title: String! @\n}")
	completions := GetCompletions(doc, Position{Line: 1, Character: 18})
	require.NotNil(t, completions)
	assert.NotEmpty(t, completions.Items, "should suggest decorators after @")

	hasSlices := false
	for _, item := range completions.Items {
		if item.Label == "@slices" {
			hasSlices = true
			break
		}
	}
	assert.True(t, hasSlices, "should suggest @slices decorator")
}

func TestGetBuiltinTypes(t *testing.T) {
	types := GetBuiltinTypes()
	assert.NotEmpty(t, types)
	assert.Contains(t, types, "String")
	assert.Contains(t, types, "Int")
	assert.Contains(t, types, "Float")
	assert.Contains(t, types, "Boolean")
	assert.Contains(t, types, "DateTime")
	assert.Contains(t, types, "RichText")
	assert.Contains(t, types, "JSON")
}

func TestGetHover_TypeKeyword(t *testing.T) {
	doc := newDoc(blogSchema)
	hover := GetHover(doc, Position{Line: 3, Character: 6})
	if hover != nil {
		assert.NotEmpty(t, hover.Contents.Value)
	}
}

func TestGetHover_FieldType(t *testing.T) {
	doc := newDoc("type Post {\n  title: String!\n}")
	hover := GetHover(doc, Position{Line: 1, Character: 10})
	if hover != nil {
		assert.Contains(t, hover.Contents.Value, "String")
	}
}

func TestGetHover_SlicesDecorator(t *testing.T) {
	doc := newDoc("type Page {\n  slices: JSON! @slices(hero: HeroSlice)\n}\n\ntype HeroSlice {\n  heading: String!\n}")
	hover := GetHover(doc, Position{Line: 1, Character: 17}) // @slices
	require.NotNil(t, hover)
	assert.Contains(t, hover.Contents.Value, "@slices")
	assert.Contains(t, hover.Contents.Value, "typed slice-zone")
}

func TestGetHover_NilOnWhitespace(t *testing.T) {
	doc := newDoc("type Post {\n\n}")
	hover := GetHover(doc, Position{Line: 1, Character: 0})

	if hover != nil {

		t.Logf("hover on empty line: %v", hover.Contents.Value)
	}
}

func TestGetDocumentSymbols_Types(t *testing.T) {
	doc := newDoc(blogSchema)
	symbols := GetDocumentSymbols(doc)
	require.NotEmpty(t, symbols)

	names := make(map[string]bool)
	for _, s := range symbols {
		names[s.Name] = true
	}
	assert.True(t, names["Article"], "should have Article symbol")
	assert.True(t, names["Category"], "should have Category symbol")
	assert.True(t, names["Status"], "should have Status enum symbol")
}

func TestGetDocumentSymbols_Fields(t *testing.T) {
	doc := newDoc("type Post {\n  title: String!\n  slug: String!\n}")
	symbols := GetDocumentSymbols(doc)
	require.Len(t, symbols, 1)

	assert.NotEmpty(t, symbols[0].Children, "type should have field children")

	fieldNames := make(map[string]bool)
	for _, child := range symbols[0].Children {
		fieldNames[child.Name] = true
	}
	assert.True(t, fieldNames["title"])
	assert.True(t, fieldNames["slug"])
}

func TestGetDocumentSymbols_EnumValues(t *testing.T) {
	doc := newDoc("enum Status {\n  draft\n  published\n  archived\n}")
	symbols := GetDocumentSymbols(doc)
	require.Len(t, symbols, 1)
	assert.Equal(t, "Status", symbols[0].Name)
	assert.NotEmpty(t, symbols[0].Children, "enum should have value children")
}

func TestGetDocumentSymbols_EmptyDocument(t *testing.T) {
	doc := newDoc("")
	symbols := GetDocumentSymbols(doc)
	assert.Empty(t, symbols)
}

func TestHandler_HandleInitialize_EnablesWorkspaceSymbolProvider(t *testing.T) {
	server := &Server{documents: NewDocumentStore()}
	handler := NewHandler(server)

	result, err := handler.handleInitialize(nil)
	require.NoError(t, err)
	assert.Equal(t, true, result.Capabilities.WorkspaceSymbolProvider)
	assert.Equal(t, true, result.Capabilities.DocumentFormattingProvider)
}

func TestHandler_HandleFormatting_ReturnsTextEdit(t *testing.T) {
	server := &Server{documents: NewDocumentStore()}
	handler := NewHandler(server)

	server.GetDocuments().Open("file:///models/article.fsl", `type Article{title:String!@maxLength(200)@minLength(1)}`, 1)

	params, err := json.Marshal(DocumentFormattingParams{
		TextDocument: TextDocumentIdentifier{URI: "file:///models/article.fsl"},
		Options:      FormattingOptions{TabSize: 2, InsertSpaces: true},
	})
	require.NoError(t, err)

	result, err := handler.handleFormatting(params)
	require.NoError(t, err)

	edits, ok := result.([]TextEdit)
	require.True(t, ok)
	require.Len(t, edits, 1)
	assert.Equal(t, "type Article {\n  title: String! @minLength(1) @maxLength(200)\n}\n", edits[0].NewText)
}

func TestHandler_HandleFormatting_InvalidSchemaReturnsNoEdits(t *testing.T) {
	server := &Server{documents: NewDocumentStore()}
	handler := NewHandler(server)

	server.GetDocuments().Open("file:///models/article.fsl", `type Article { title:`, 1)

	params, err := json.Marshal(DocumentFormattingParams{
		TextDocument: TextDocumentIdentifier{URI: "file:///models/article.fsl"},
		Options:      FormattingOptions{TabSize: 2, InsertSpaces: true},
	})
	require.NoError(t, err)

	result, err := handler.handleFormatting(params)
	require.NoError(t, err)

	edits, ok := result.([]TextEdit)
	require.True(t, ok)
	assert.Empty(t, edits)
}

func TestHandler_HandleWorkspaceSymbol_QueryAcrossDocuments(t *testing.T) {
	server := &Server{documents: NewDocumentStore()}
	handler := NewHandler(server)

	server.GetDocuments().Open("file:///models/article.fsl", `
type Article {
  title: String!
}

enum Status {
  draft
  published
}
`, 1)

	server.GetDocuments().Open("file:///models/category.fsl", `
type Category {
  name: String!
}
`, 1)

	params, err := json.Marshal(WorkspaceSymbolParams{Query: "category"})
	require.NoError(t, err)

	result, err := handler.handleRequest("workspace/symbol", params)
	require.NoError(t, err)

	symbols, ok := result.([]SymbolInformation)
	require.True(t, ok)
	require.Len(t, symbols, 1)

	assert.Equal(t, "Category", symbols[0].Name)
	assert.Equal(t, SymbolKindClass, symbols[0].Kind)
	assert.Equal(t, "file:///models/category.fsl", symbols[0].Location.URI)
}

func TestHandler_HandleWorkspaceSymbol_EmptyQueryReturnsAllTopLevelSymbols(t *testing.T) {
	server := &Server{documents: NewDocumentStore()}
	handler := NewHandler(server)

	server.GetDocuments().Open("file:///models/article.fsl", `
type Article {
  title: String!
}

enum Status {
  draft
  published
}
`, 1)

	server.GetDocuments().Open("file:///models/category.fsl", `
type Category {
  name: String!
}
`, 1)

	params, err := json.Marshal(WorkspaceSymbolParams{Query: ""})
	require.NoError(t, err)

	result, err := handler.handleWorkspaceSymbol(params)
	require.NoError(t, err)

	symbols, ok := result.([]SymbolInformation)
	require.True(t, ok)
	require.NotEmpty(t, symbols)

	names := make(map[string]bool)
	for _, symbol := range symbols {
		names[symbol.Name] = true
	}

	assert.True(t, names["Article"])
	assert.True(t, names["Category"])
	assert.True(t, names["Status"])
}

func TestWorkspaceSymbols(t *testing.T) {
	server := &Server{documents: NewDocumentStore()}
	handler := NewHandler(server)

	server.GetDocuments().Open("file:///workspace/article.fsl", `
type Article {
	title: String!
	name: String
}

enum Status {
	draft
	published
}
`, 1)

	server.GetDocuments().Open("file:///workspace/category.fsl", `
type  Category  {
	name  :  String!
}
`, 1)

	t.Run("find category with weird formatting", func(t *testing.T) {
		params, err := json.Marshal(WorkspaceSymbolParams{Query: "category"})
		require.NoError(t, err)

		result, err := handler.handleWorkspaceSymbol(params)
		require.NoError(t, err)

		symbols, ok := result.([]SymbolInformation)
		require.True(t, ok)
		require.Len(t, symbols, 1, "Should find Category even with weird formatting")
		assert.Equal(t, "Category", symbols[0].Name)
	})

	t.Run("find field with weird formatting", func(t *testing.T) {
		params, err := json.Marshal(WorkspaceSymbolParams{Query: "name"})
		require.NoError(t, err)

		result, err := handler.handleWorkspaceSymbol(params)
		require.NoError(t, err)

		symbols, ok := result.([]SymbolInformation)
		require.True(t, ok)
		require.Len(t, symbols, 2, "Should find both name fields")

		names := make(map[string]string)
		for _, s := range symbols {
			names[s.ContainerName] = s.Name
		}
		assert.Equal(t, "name", names["Article"])
		assert.Equal(t, "name", names["Category"])
	})

	t.Run("empty query returns all", func(t *testing.T) {
		params, err := json.Marshal(WorkspaceSymbolParams{Query: ""})
		require.NoError(t, err)

		result, err := handler.handleWorkspaceSymbol(params)
		require.NoError(t, err)

		symbols, ok := result.([]SymbolInformation)
		require.True(t, ok)

		assert.Len(t, symbols, 8)
	})
}

func TestGetDefinition_TypeReference(t *testing.T) {
	doc := newDoc(blogSchema)

	for i := range 20 {
		line := doc.GetLine(i)
		if line == "" {
			continue
		}
		if contains(line, "Category") && contains(line, "@relation") {
			def := GetDefinition(doc, Position{Line: i, Character: indexOf(line, "Category")})
			if def != nil {
				assert.Equal(t, "file:///test.fsl", def.URI)
				t.Logf("definition found at line %d", def.Range.Start.Line)
			}
			return
		}
	}
}

func TestGetReferences_TypeName(t *testing.T) {
	doc := newDoc(blogSchema)

	for i := range 20 {
		line := doc.GetLine(i)
		if isTypeDeclaration(line, "Category") {
			refs := GetReferences(doc, Position{Line: i, Character: indexOf(line, "Category")}, true)
			assert.GreaterOrEqual(t, len(refs), 1, "Category should have at least 1 reference")
			return
		}
	}
}

func TestFormatFieldType(t *testing.T) {
	assert.Equal(t, "String", formatFieldType("String", false, false))
	assert.Equal(t, "String!", formatFieldType("String", false, true))
	assert.Equal(t, "[String]", formatFieldType("String", true, false))
	assert.Equal(t, "[String]!", formatFieldType("String", true, true))
}

func TestFormatStringSlice(t *testing.T) {
	assert.Equal(t, `["a", "b"]`, formatStringSlice([]string{"a", "b"}))
	assert.Equal(t, `["x"]`, formatStringSlice([]string{"x"}))
	assert.Equal(t, "[]", formatStringSlice([]string{}))
}

func TestFormatDecoratorArg(t *testing.T) {
	assert.Equal(t, `"hello"`, formatDecoratorArg("hello"))
	assert.Equal(t, "42", formatDecoratorArg(42))
	assert.Equal(t, "42", formatDecoratorArg(float64(42)))
	assert.Equal(t, "3.14", formatDecoratorArg(3.14))
	assert.Equal(t, "true", formatDecoratorArg(true))
}

func TestIsTypeDeclaration(t *testing.T) {
	assert.True(t, isTypeDeclaration("type Article {", "Article"))
	assert.True(t, isTypeDeclaration("  type Article {", "Article"))
	assert.False(t, isTypeDeclaration("  author: Article @relation", "Article"))
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && indexOf(s, substr) >= 0
}

func indexOf(s, substr string) int {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}

func fslDiag(severity, startLine, startCol, endLine, endCol int, msg string) parser.Diagnostic {
	return parser.Diagnostic{
		Severity:    parser.DiagnosticSeverity(severity),
		Message:     msg,
		StartLine:   startLine,
		StartColumn: startCol,
		EndLine:     endLine,
		EndColumn:   endCol,
		Source:      "fsl",
	}
}

func TestGetDiagnostics_SectionsFromAnotherFile(t *testing.T) {
	sections := NewDocument("file:///sections.fsl", "type Hero { heading: String! }", 1)
	landing := NewDocument("file:///landing.fsl", "type Landing {\n  sections: JSON! @slices(hero: Hero)\n}", 1)
	assert.Empty(t, GetDiagnostics(landing, []*Document{sections, landing}))

	alone := NewDocument("file:///alone.fsl", "type Landing {\n  sections: JSON! @slices(hero: Hero)\n}", 1)
	assert.NotEmpty(t, GetDiagnostics(alone, []*Document{alone}))
}

func TestSchemaDirectoryDocuments(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "sections.fsl"), []byte("type Hero { heading: String! }"), 0o644))
	uri := pathToURI(filepath.Join(dir, "landing.fsl"), runtime.GOOS)
	landing := NewDocument(uri, "type Landing {\n  sections: JSON! @slices(hero: Hero)\n}", 1)
	elsewhere := NewDocument("file:///other/project/hero.fsl", "type Hero { title: String }", 1)

	docs := schemaDirectoryDocuments(landing, []*Document{landing, elsewhere})
	assert.Len(t, docs, 2)
	assert.Empty(t, GetDiagnostics(landing, docs))
}

func TestURIPathConversion(t *testing.T) {
	tests := []struct {
		goos string
		uri  string
		path string
	}{
		{"windows", "file:///C:/s/a.fsl", `C:\s\a.fsl`},
		{"windows", "file:///c%3A/My%20Schemas/a.fsl", `c:\My Schemas\a.fsl`},
		{"linux", "file:///home/u/My%20Schemas/a.fsl", "/home/u/My Schemas/a.fsl"},
		{"darwin", "file:///C:/s/a.fsl", "/C:/s/a.fsl"},
	}
	for _, tt := range tests {
		t.Run(tt.goos+" "+tt.uri, func(t *testing.T) {
			path, ok := uriToPath(tt.uri, tt.goos)
			require.True(t, ok)
			assert.Equal(t, tt.path, path)
			roundTrip, ok := uriToPath(pathToURI(path, tt.goos), tt.goos)
			require.True(t, ok)
			assert.Equal(t, tt.path, roundTrip)
		})
	}

	assert.Equal(t, "file:///C:/s/b.fsl", pathToURI(`C:\s\b.fsl`, "windows"))
	assert.Equal(t, "file:///C:/My%20Schemas/b.fsl", pathToURI(`C:\My Schemas\b.fsl`, "windows"))
	assert.Equal(t, "file:///home/u/b.fsl", pathToURI("/home/u/b.fsl", "linux"))

	_, ok := uriToPath("untitled:x", "windows")
	assert.False(t, ok)
}

func TestDocument_PositionOutsideLineIsClamped(t *testing.T) {
	doc := newDoc("type Post {\r  title: String\n}\n")
	tests := []struct {
		name      string
		pos       Position
		word      string
		wordRange Range
	}{
		{"past end after lone CR", Position{Line: 1, Character: 10}, "", Range{Start: Position{Line: 1, Character: 1}, End: Position{Line: 1, Character: 1}}},
		{"far past end", Position{Line: 0, Character: 1000}, "String", Range{Start: Position{Line: 0, Character: 21}, End: Position{Line: 0, Character: 27}}},
		{"negative", Position{Line: 0, Character: -5}, "type", Range{Start: Position{Line: 0, Character: 0}, End: Position{Line: 0, Character: 4}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.word, doc.GetWordAt(tt.pos))
			assert.Equal(t, tt.wordRange, doc.GetWordRange(tt.pos))
			assert.NotPanics(t, func() { GetCompletions(doc, tt.pos) })
			assert.NotPanics(t, func() { GetHover(doc, tt.pos) })
		})
	}
}

func frameMessages(t *testing.T, msgs ...any) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	for _, msg := range msgs {
		body, err := json.Marshal(msg)
		require.NoError(t, err)
		fmt.Fprintf(&buf, "Content-Length: %d\r\n\r\n%s", len(body), body)
	}
	return &buf
}

func readMessages(t *testing.T, out *bytes.Buffer) []*JSONRPCMessage {
	t.Helper()
	reader := NewServer(out, io.Discard)
	var msgs []*JSONRPCMessage
	for {
		msg, err := reader.readMessage()
		if errors.Is(err, io.EOF) {
			return msgs
		}
		require.NoError(t, err)
		msgs = append(msgs, msg)
	}
}

func TestServer_HoverPastLineEndAnswers(t *testing.T) {
	in := frameMessages(t,
		map[string]any{"jsonrpc": "2.0", "method": "textDocument/didOpen", "params": map[string]any{"textDocument": map[string]any{"uri": "untitled:x", "languageId": "fsl", "version": 1, "text": "type Post {\r  title: String\n}\n"}}},
		map[string]any{"jsonrpc": "2.0", "id": 2, "method": "textDocument/hover", "params": map[string]any{"textDocument": map[string]any{"uri": "untitled:x"}, "position": map[string]any{"line": 1, "character": 10}}},
	)
	var out bytes.Buffer
	require.NoError(t, NewServer(in, &out).Run(context.Background()))

	msgs := readMessages(t, &out)
	require.NotEmpty(t, msgs)
	last := msgs[len(msgs)-1]
	require.NotNil(t, last.ID)
	assert.JSONEq(t, "2", string(*last.ID))
	assert.Nil(t, last.Error)
}

func TestServer_RecoversFromHandlerPanic(t *testing.T) {
	var out bytes.Buffer
	server := NewServer(&bytes.Buffer{}, &out)
	server.documents = nil
	id := json.RawMessage("7")

	require.NotPanics(t, func() {
		server.handleMessage(&JSONRPCMessage{JSONRPC: "2.0", Method: "textDocument/didOpen", Params: json.RawMessage(`{"textDocument":{"uri":"file:///a.fsl","text":""}}`)})
	})
	assert.Zero(t, out.Len(), "a panicking notification must not produce a response")

	require.NotPanics(t, func() {
		server.handleMessage(&JSONRPCMessage{JSONRPC: "2.0", ID: &id, Method: "textDocument/hover", Params: json.RawMessage(`{"textDocument":{"uri":"file:///a.fsl"},"position":{"line":0,"character":0}}`)})
	})
	msgs := readMessages(t, &out)
	require.Len(t, msgs, 1)
	assert.JSONEq(t, "7", string(*msgs[0].ID))
	require.NotNil(t, msgs[0].Error)
	assert.Equal(t, -32603, msgs[0].Error.Code)
}

func TestDocument_UTF16Conversion(t *testing.T) {
	doc := newDoc("ö—🚀x")
	toUTF16 := []struct{ byteCol, want int }{{0, 0}, {2, 1}, {5, 2}, {9, 4}, {10, 5}, {12, 7}, {-1, -1}}
	for _, tt := range toUTF16 {
		assert.Equal(t, tt.want, doc.toUTF16(Position{Character: tt.byteCol}).Character, "byte column %d", tt.byteCol)
	}
	fromUTF16 := []struct{ units, want int }{{0, 0}, {1, 2}, {2, 5}, {3, 9}, {4, 9}, {5, 10}, {99, 10}, {-1, 0}}
	for _, tt := range fromUTF16 {
		assert.Equal(t, tt.want, doc.fromUTF16(Position{Character: tt.units}).Character, "utf-16 column %d", tt.units)
	}
}

func TestHandler_UTF16Positions(t *testing.T) {
	const uri = "untitled:unicode"
	handler := NewHandler(&Server{documents: NewDocumentStore()})
	handler.server.GetDocuments().Open(uri, "type Page {\n  body: JSON @label(\"Inhalt — Blöcke 🚀\") @slices(hero: Hero)\n}\n\ntype Hero { heading: String! @label(\"ö—🚀\") }", 1)
	doc := TextDocumentIdentifier{URI: uri}
	onUsage := TextDocumentPositionParams{TextDocument: doc, Position: Position{Line: 1, Character: 57}}

	hover, err := handler.handleHover(mustJSON(t, onUsage))
	require.NoError(t, err)
	require.NotNil(t, hover.(*Hover))
	assert.Contains(t, hover.(*Hover).Contents.Value, "## Hero")

	edit, err := handler.handleRename(mustJSON(t, RenameParams{TextDocumentPositionParams: onUsage, NewName: "Banner"}))
	require.NoError(t, err)
	require.NotNil(t, edit.(*WorkspaceEdit))
	assert.Equal(t, []TextEdit{{Range: span(1, 56, 60), NewText: "Banner"}, {Range: span(4, 5, 9), NewText: "Banner"}}, edit.(*WorkspaceEdit).Changes[uri])

	result, err := handler.handleDocumentSymbol(mustJSON(t, DocumentSymbolParams{TextDocument: doc}))
	require.NoError(t, err)
	symbols := result.([]DocumentSymbol)
	require.Len(t, symbols, 2)
	require.Len(t, symbols[0].Children, 1)
	assert.Equal(t, Position{Line: 1, Character: 61}, symbols[0].Children[0].Range.End)
	assert.Equal(t, Position{Line: 4, Character: 45}, symbols[1].Range.End)

	result, err = handler.handleFormatting(mustJSON(t, DocumentFormattingParams{TextDocument: doc}))
	require.NoError(t, err)
	edits := result.([]TextEdit)
	require.Len(t, edits, 1)
	assert.Equal(t, Position{Line: 4, Character: 45}, edits[0].Range.End)
}

func TestServer_DiagnosticsUseUTF16(t *testing.T) {
	in := frameMessages(t, map[string]any{"jsonrpc": "2.0", "method": "textDocument/didOpen", "params": map[string]any{"textDocument": map[string]any{"uri": "untitled:x", "languageId": "fsl", "version": 1, "text": "type Page { title: String @label(\"ö—🚀\") author: Missing }\n"}}})
	var out bytes.Buffer
	require.NoError(t, NewServer(in, &out).Run(context.Background()))

	msgs := readMessages(t, &out)
	require.Len(t, msgs, 1)
	var params PublishDiagnosticsParams
	require.NoError(t, json.Unmarshal(msgs[0].Params, &params))
	var ranges []Range
	for _, d := range params.Diagnostics {
		if strings.Contains(d.Message, "unknown type") {
			ranges = append(ranges, d.Range)
		}
	}
	assert.Equal(t, []Range{span(0, 49, 56)}, ranges)
}

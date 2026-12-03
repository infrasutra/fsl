package gosdk

import (
	"go/ast"
	"go/importer"
	goparser "go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"

	"github.com/infrasutra/fsl/parser"
	"github.com/infrasutra/fsl/sdk"
)

func typeCheck(t *testing.T, files map[string]string) {
	t.Helper()
	fset := token.NewFileSet()
	var parsed []*ast.File
	for name, src := range files {
		file, err := goparser.ParseFile(fset, name, src, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		parsed = append(parsed, file)
	}
	conf := types.Config{Importer: importer.Default()}
	if _, err := conf.Check("client", fset, parsed, nil); err != nil {
		t.Fatalf("generated code does not type-check: %v", err)
	}
}

func sampleSchema() *parser.CompiledSchema {
	return &parser.CompiledSchema{
		Name:     "Post",
		ApiID:    "post",
		SchemaID: "11111111-1111-1111-1111-111111111111",
		Enums: []parser.CompiledEnum{
			{Name: "PostStatus", Values: []string{"draft", "published"}},
		},
		Fields: []parser.CompiledField{
			{Name: "title", Type: parser.TypeString, Required: true},
			{Name: "body", Type: parser.TypeText, Required: false},
			{Name: "status", Type: "PostStatus", Required: true},
			{Name: "author", Type: "Author", IsRelation: true, RelationTo: "Author", Required: false},
		},
	}
}

func TestGenerateContentClientPaths(t *testing.T) {
	gen := New()
	generated, err := gen.Generate([]*parser.CompiledSchema{sampleSchema()}, sdk.GeneratorConfig{
		BaseURL:        "",
		WorkspaceAPIID: "demo-workspace",
		IncludeClient:  true,
		TargetAPI:      "content",
		PackageName:    "client",
	})
	if err != nil {
		t.Fatalf("Generate() error: %v", err)
	}

	client, ok := generated.Files["client.go"]
	if !ok {
		t.Fatalf("client.go not generated")
	}

	checks := []string{
		"func NewFluxClient(config ClientConfig, workspaceAPIID string) *FluxClient",
		"headers[\"X-API-Key\"] = config.APIKey",
		"/api/v1/content/%s/post",
		"func (c *FluxClient) GetPostBySlug(ctx context.Context, slug string)",
		"func (c *FluxClient) GetPostByID(ctx context.Context, id string)",
	}

	for _, check := range checks {
		if !strings.Contains(client, check) {
			t.Fatalf("client.go missing expected content: %q", check)
		}
	}

	if strings.Contains(client, "Authorization") {
		t.Fatalf("content client should not include Authorization header")
	}
}

func TestGenerateModels(t *testing.T) {
	gen := New()
	generated, err := gen.Generate([]*parser.CompiledSchema{sampleSchema()}, sdk.GeneratorConfig{
		IncludeClient: false,
		TargetAPI:     "content",
		PackageName:   "client",
	})
	if err != nil {
		t.Fatalf("Generate() error: %v", err)
	}

	models, ok := generated.Files["models.go"]
	if !ok {
		t.Fatalf("models.go not generated")
	}

	checks := []string{
		"type Post struct {",
		"Title string `json:\"title\"`",
		"Body *string `json:\"body,omitempty\"`",
		"Status PostStatus `json:\"status\"`",
		"Author *Author `json:\"author,omitempty\"`",
		"type CreatePostInput struct {",
		"type UpdatePostInput struct {",
		"type PostFilter struct {",
		"type PostStatus string",
		"type PostDocument = DocumentResponse[Post]",
	}

	for _, check := range checks {
		if !strings.Contains(models, check) {
			t.Fatalf("models.go missing expected content: %q", check)
		}
	}
}

func TestGenerateTypedSlices(t *testing.T) {
	gen := New()

	schema := &parser.CompiledSchema{
		Name:  "Page",
		ApiID: "page",
		Fields: []parser.CompiledField{
			{Name: "title", Type: parser.TypeString, Required: true},
			{
				Name:     "slices",
				Type:     parser.TypeJSON,
				Required: true,
				Slices: []parser.CompiledSliceType{
					{Type: "hero", Schema: "HeroSlice"},
				},
			},
		},
		Components: []parser.CompiledComponent{
			{
				Name: "HeroSlice",
				Fields: []parser.CompiledField{
					{Name: "heading", Type: parser.TypeString, Required: true},
				},
			},
		},
	}

	generated, err := gen.Generate([]*parser.CompiledSchema{schema}, sdk.GeneratorConfig{
		IncludeClient: false,
		TargetAPI:     "content",
		PackageName:   "client",
	})
	if err != nil {
		t.Fatalf("Generate() error: %v", err)
	}

	models := generated.Files["models.go"]

	checks := []string{
		"type PageHeroSlice struct {",
		"type PageSlicesSlice struct {",
		"Slices []PageSlicesSlice `json:\"slices\"`",
	}

	for _, check := range checks {
		if !strings.Contains(models, check) {
			t.Fatalf("models.go missing expected content: %q", check)
		}
	}
}

func TestGenerateSliceComponentsCompile(t *testing.T) {
	tests := []struct {
		name       string
		components []parser.CompiledComponent
		want       string
	}{
		{
			name: "inline enum",
			components: []parser.CompiledComponent{{
				Name:   "Banner",
				Fields: []parser.CompiledField{{Name: "align", Type: "Enum", InlineEnum: []string{"left", "center"}}},
			}},
			want: "Align *string `json:\"align,omitempty\"`",
		},
		{
			name: "nested slices",
			components: []parser.CompiledComponent{
				{
					Name: "Banner",
					Fields: []parser.CompiledField{{
						Name: "questions", Type: parser.TypeJSON, Required: true,
						Slices: []parser.CompiledSliceType{{Type: "question", Schema: "Question"}},
					}},
				},
				{Name: "Question", Fields: []parser.CompiledField{{Name: "answer", Type: parser.TypeText, Required: true}}},
			},
			want: "type LandingQuestionsSlice struct {",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			schema := &parser.CompiledSchema{
				Name:  "Landing",
				ApiID: "landing",
				Fields: []parser.CompiledField{{
					Name: "sections", Type: parser.TypeJSON, Required: true,
					Slices: []parser.CompiledSliceType{{Type: "banner", Schema: "Banner"}},
				}},
				Components: tt.components,
			}
			generated, err := New().Generate([]*parser.CompiledSchema{schema}, sdk.GeneratorConfig{TargetAPI: "content", PackageName: "client"})
			if err != nil {
				t.Fatalf("Generate: %v", err)
			}
			models := generated.Files["models.go"]
			if !strings.Contains(models, tt.want) {
				t.Fatalf("models.go missing %q", tt.want)
			}
			typeCheck(t, generated.Files)
		})
	}
}

func TestGenerateBuiltInTypeNameCollisions(t *testing.T) {
	for _, name := range []string{"Document", "Content"} {
		for _, target := range []string{"content", "cms"} {
			t.Run(name+"/"+target, func(t *testing.T) {
				schema := &parser.CompiledSchema{
					Name:     name,
					ApiID:    strings.ToLower(name),
					SchemaID: "11111111-1111-1111-1111-111111111111",
					Fields:   []parser.CompiledField{{Name: "title", Type: parser.TypeString, Required: true}},
				}
				generated, err := New().Generate([]*parser.CompiledSchema{schema}, sdk.GeneratorConfig{TargetAPI: target, PackageName: "client", IncludeClient: true})
				if err != nil {
					t.Fatalf("Generate: %v", err)
				}
				typeCheck(t, generated.Files)
			})
		}
	}
}

func TestGenerateSharedEnumOnce(t *testing.T) {
	page := func(name string) *parser.CompiledSchema {
		return &parser.CompiledSchema{Name: name, ApiID: strings.ToLower(name), Enums: []parser.CompiledEnum{{Name: "Tone", Values: []string{"calm", "bold"}}}}
	}
	generated, err := New().Generate([]*parser.CompiledSchema{page("Home"), page("About")}, sdk.GeneratorConfig{})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	for name, content := range generated.Files {
		if n := strings.Count(content, "type Tone string"); n > 1 {
			t.Fatalf("%s declares Tone %d times", name, n)
		}
	}
}

func TestGeneratePackageNameIsValidGo(t *testing.T) {
	tests := map[string]string{
		"":            "client",
		"client":      "client",
		"flux-client": "fluxclient",
		".":           "client",
		"type":        "client",
		"2fa":         "client",
		"my_sdk":      "my_sdk",
	}
	for in, want := range tests {
		t.Run(in, func(t *testing.T) {
			generated, err := New().Generate([]*parser.CompiledSchema{sampleSchema()}, sdk.GeneratorConfig{PackageName: in})
			if err != nil {
				t.Fatal(err)
			}
			for name, file := range generated.Files {
				if !strings.Contains(file, "\npackage "+want+"\n") {
					t.Errorf("%s: want package %s", name, want)
				}
			}
		})
	}
}

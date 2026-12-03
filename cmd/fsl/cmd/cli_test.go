package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func buildCLI(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "fsl")
	cmd := exec.Command("go", "build", "-o", binary, "../")
	cmd.Dir = "."
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "failed to build CLI: %s", string(out))
	return binary
}

func TestCLI_Version(t *testing.T) {
	bin := buildCLI(t)
	out, err := exec.Command(bin, "--version").CombinedOutput()
	require.NoError(t, err)
	assert.Contains(t, string(out), "fsl version")
}

func TestCLI_Help(t *testing.T) {
	bin := buildCLI(t)
	out, err := exec.Command(bin, "--help").CombinedOutput()
	require.NoError(t, err)
	output := string(out)
	assert.Contains(t, output, "validate")
	assert.Contains(t, output, "generate")
	assert.Contains(t, output, "lsp")
	assert.Contains(t, output, "migrate")
	assert.Contains(t, output, "template")
	assert.Contains(t, output, "init")
	assert.Contains(t, output, "format")
}

func TestCLI_FormatFile(t *testing.T) {
	bin := buildCLI(t)

	dir := t.TempDir()
	fslFile := filepath.Join(dir, "schema.fsl")
	err := os.WriteFile(fslFile, []byte(`type Article{title:String!@maxLength(200)@minLength(1)}`), 0o644)
	require.NoError(t, err)

	out, err := exec.Command(bin, "format", fslFile).CombinedOutput()
	require.NoError(t, err, "format should succeed: %s", string(out))

	formatted, err := os.ReadFile(fslFile)
	require.NoError(t, err)
	assert.Equal(t, "type Article {\n  title: String! @minLength(1) @maxLength(200)\n}\n", string(formatted))
}

func TestCLI_FormatCheck(t *testing.T) {
	bin := buildCLI(t)

	dir := t.TempDir()
	fslFile := filepath.Join(dir, "schema.fsl")
	err := os.WriteFile(fslFile, []byte(`type Article{title:String!@maxLength(200)@minLength(1)}`), 0o644)
	require.NoError(t, err)

	out, err := exec.Command(bin, "format", "--check", fslFile).CombinedOutput()
	assert.Error(t, err)
	assert.Contains(t, string(out), "would format")
	assert.Contains(t, string(out), "need formatting")
}

func TestCLI_ValidateValid(t *testing.T) {
	bin := buildCLI(t)

	dir := t.TempDir()
	fslFile := filepath.Join(dir, "test.fsl")
	err := os.WriteFile(fslFile, []byte(`type Post {
  title: String! @maxLength(200)
  slug: String! @pattern("^[a-z0-9-]+$")
  body: RichText
}
`), 0o644)
	require.NoError(t, err)

	out, err := exec.Command(bin, "validate", fslFile).CombinedOutput()
	require.NoError(t, err, "validate should succeed: %s", string(out))
	assert.Contains(t, string(out), "✓")
}

func TestCLI_ValidateInvalid(t *testing.T) {
	bin := buildCLI(t)

	dir := t.TempDir()
	fslFile := filepath.Join(dir, "bad.fsl")
	err := os.WriteFile(fslFile, []byte(`type Post { title: `), 0o644)
	require.NoError(t, err)

	out, err := exec.Command(bin, "validate", fslFile).CombinedOutput()
	assert.Error(t, err, "validate should fail for invalid FSL")
	assert.Contains(t, string(out), "✗")
}

func TestCLI_ValidateNonexistent(t *testing.T) {
	bin := buildCLI(t)
	_, err := exec.Command(bin, "validate", "/nonexistent/file.fsl").CombinedOutput()
	assert.Error(t, err)
}

func TestCLI_ValidateDirectory(t *testing.T) {
	bin := buildCLI(t)

	dir := t.TempDir()
	err := os.WriteFile(filepath.Join(dir, "a.fsl"), []byte(`type A { x: String! }`), 0o644)
	require.NoError(t, err)
	err = os.WriteFile(filepath.Join(dir, "b.fsl"), []byte(`type B { y: Int }`), 0o644)
	require.NoError(t, err)

	out, err := exec.Command(bin, "validate", dir).CombinedOutput()
	require.NoError(t, err, "validate directory should succeed: %s", string(out))
	assert.Contains(t, string(out), "✓")
}

func TestCLI_ValidateDirectoryCrossFileRelations(t *testing.T) {
	bin := buildCLI(t)

	dir := t.TempDir()
	err := os.WriteFile(filepath.Join(dir, "article.fsl"), []byte(`type Article {
  title: String!
  author: Author! @relation
}`), 0o644)
	require.NoError(t, err)

	err = os.WriteFile(filepath.Join(dir, "author.fsl"), []byte(`type Author {
  name: String!
}`), 0o644)
	require.NoError(t, err)

	out, err := exec.Command(bin, "validate", dir).CombinedOutput()
	require.NoError(t, err, "validate cross-file relations should succeed: %s", string(out))
	assert.Contains(t, string(out), "Validation passed")
}

func TestCLI_ValidateJSON(t *testing.T) {
	bin := buildCLI(t)

	dir := t.TempDir()
	fslFile := filepath.Join(dir, "test.fsl")
	err := os.WriteFile(fslFile, []byte(`type Post { title: String! }`), 0o644)
	require.NoError(t, err)

	out, err := exec.Command(bin, "validate", "--format=json", fslFile).CombinedOutput()
	require.NoError(t, err, "validate JSON should succeed: %s", string(out))
	assert.Contains(t, string(out), `"valid"`)
}

func TestCLI_Init(t *testing.T) {
	bin := buildCLI(t)

	dir := t.TempDir()
	projectDir := filepath.Join(dir, "my-project")

	out, err := exec.Command(bin, "init", projectDir).CombinedOutput()
	require.NoError(t, err, "init should succeed: %s", string(out))

	assert.FileExists(t, filepath.Join(projectDir, ".fsl.yaml"))
	assert.FileExists(t, filepath.Join(projectDir, "README.md"))
	assert.DirExists(t, filepath.Join(projectDir, "schemas"))
	assert.FileExists(t, filepath.Join(projectDir, "schemas", "example.fsl"))
}

func TestCLI_GenerateTypescript(t *testing.T) {
	bin := buildCLI(t)

	dir := t.TempDir()
	fslFile := filepath.Join(dir, "schema.fsl")
	err := os.WriteFile(fslFile, []byte(`type Product {
  name: String! @maxLength(200)
  price: Float! @min(0)
  sku: String! @pattern("^[A-Z0-9-]+$")
  active: Boolean @default(true)
}
`), 0o644)
	require.NoError(t, err)

	outDir := filepath.Join(dir, "sdk")
	out, err := exec.Command(bin, "generate", "typescript",
		"--schema", fslFile,
		"--output", outDir,
	).CombinedOutput()
	require.NoError(t, err, "generate should succeed: %s", string(out))

	assert.DirExists(t, outDir)
	entries, err := os.ReadDir(outDir)
	require.NoError(t, err)
	assert.NotEmpty(t, entries, "SDK output should contain files")

	hasTS := false
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".ts" {
			hasTS = true
			break
		}
	}
	assert.True(t, hasTS, "should generate at least one .ts file")
}

func TestCLI_GenerateOpenAPI(t *testing.T) {
	bin := buildCLI(t)

	dir := t.TempDir()
	fslFile := filepath.Join(dir, "schema.fsl")
	err := os.WriteFile(fslFile, []byte(`type Product {
  name: String! @maxLength(200)
  price: Float! @min(0)
}
`), 0o644)
	require.NoError(t, err)

	outDir := filepath.Join(dir, "definitions")
	out, err := exec.Command(bin, "generate", "openapi",
		"--schema", fslFile,
		"--output", outDir,
	).CombinedOutput()
	require.NoError(t, err, "generate openapi should succeed: %s", string(out))

	openapiFile := filepath.Join(outDir, "openapi.json")
	assert.FileExists(t, openapiFile)

	content, err := os.ReadFile(openapiFile)
	require.NoError(t, err)
	assert.Contains(t, string(content), `"openapi": "3.0.3"`)
	assert.Contains(t, string(content), `"Product"`)
}

func TestCLI_GenerateJSONSchema(t *testing.T) {
	bin := buildCLI(t)

	dir := t.TempDir()
	fslFile := filepath.Join(dir, "schema.fsl")
	err := os.WriteFile(fslFile, []byte(`type Product {
  name: String!
  tags: [String] @minItems(1)
}
`), 0o644)
	require.NoError(t, err)

	outDir := filepath.Join(dir, "definitions")
	out, err := exec.Command(bin, "generate", "openapi",
		"--format", "jsonschema",
		"--schema", fslFile,
		"--output", outDir,
	).CombinedOutput()
	require.NoError(t, err, "generate jsonschema should succeed: %s", string(out))

	jsonSchemaFile := filepath.Join(outDir, "jsonschema.json")
	assert.FileExists(t, jsonSchemaFile)

	content, err := os.ReadFile(jsonSchemaFile)
	require.NoError(t, err)
	assert.Contains(t, string(content), `"$schema": "https://json-schema.org/draft/2020-12/schema"`)
	assert.Contains(t, string(content), `"$defs"`)
}

func TestCLI_MigratePreview(t *testing.T) {
	bin := buildCLI(t)

	dir := t.TempDir()
	err := os.WriteFile(filepath.Join(dir, "schema.fsl"), []byte(`type Post { title: String! }`), 0o644)
	require.NoError(t, err)

	out, err := exec.Command(bin, "migrate", "preview", "--schema", dir).CombinedOutput()
	require.NoError(t, err, "migrate preview should succeed: %s", string(out))
	assert.Contains(t, string(out), "Post")
}

func TestCLI_MigrateCheck(t *testing.T) {
	bin := buildCLI(t)

	dir := t.TempDir()
	err := os.WriteFile(filepath.Join(dir, "schema.fsl"), []byte(`type Post {
  title: String!
  body: RichText
}
`), 0o644)
	require.NoError(t, err)

	out, _ := exec.Command(bin, "migrate", "check", "--schema", dir).CombinedOutput()
	assert.NotEmpty(t, string(out))
}

func TestCLI_PullKeepsFilesInsideOutputDir(t *testing.T) {
	bin := buildCLI(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":[{"slug":"../escaped","content":"type A { a: String }"},{"slug":"post","content":"type Post { title: String }"}]}`)
	}))
	t.Cleanup(srv.Close)

	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")
	cmd := exec.Command(bin, "pull", "--output", outDir)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "FSL_API_URL="+srv.URL, "FSL_API_KEY=test")
	out, err := cmd.CombinedOutput()

	require.Error(t, err, "pull must fail when a schema cannot be written: %s", out)
	assert.NoFileExists(t, filepath.Join(dir, "escaped.fsl"))
	assert.FileExists(t, filepath.Join(outDir, "post.fsl"))
}

func TestCLI_InitKeepsExistingFiles(t *testing.T) {
	bin := buildCLI(t)

	dir := t.TempDir()
	existing := map[string]string{
		".fsl.yaml":  "workspace:\n  api_key: secret\n",
		"README.md":  "# Mine\n",
		".gitignore": ".env\n",
	}
	for name, content := range existing {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
	}

	out, err := exec.Command(bin, "init", dir).CombinedOutput()
	require.NoError(t, err, "init should succeed: %s", out)

	for name, content := range existing {
		got, err := os.ReadFile(filepath.Join(dir, name))
		require.NoError(t, err)
		assert.Equal(t, content, string(got), name)
	}
	assert.FileExists(t, filepath.Join(dir, "schemas", "example.fsl"))
}

func TestCLI_ValidateJSONFailsOnInvalidSchema(t *testing.T) {
	bin := buildCLI(t)

	fslFile := filepath.Join(t.TempDir(), "bad.fsl")
	require.NoError(t, os.WriteFile(fslFile, []byte(`type Post { title: Strin }`), 0o644))

	stdout, err := exec.Command(bin, "validate", "--format=json", fslFile).Output()
	require.Error(t, err)

	var report ValidationReport
	require.NoError(t, json.Unmarshal(stdout, &report), "stdout must stay valid JSON: %s", stdout)
	assert.Equal(t, 0, report.ValidFiles)
}

func TestCLI_TemplateValidateFailsOnInvalidTemplate(t *testing.T) {
	bin := buildCLI(t)

	file := filepath.Join(t.TempDir(), "bad.yaml")
	require.NoError(t, os.WriteFile(file, []byte("name: Bad\ncategory: bogus\nfsl: \"type A { a: String }\"\n"), 0o644))

	out, err := exec.Command(bin, "template", "validate", file).CombinedOutput()
	require.Error(t, err, "template validate must fail: %s", out)
}

func TestCLI_LSPExitsOnSIGTERM(t *testing.T) {
	bin := buildCLI(t)

	cmd := exec.Command(bin, "lsp", "--stdio")
	stdin, err := cmd.StdinPipe()
	require.NoError(t, err)
	t.Cleanup(func() { stdin.Close() })
	stdout, err := cmd.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())

	initialize := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`
	_, err = fmt.Fprintf(stdin, "Content-Length: %d\r\n\r\n%s", len(initialize), initialize)
	require.NoError(t, err)
	_, err = stdout.Read(make([]byte, 64))
	require.NoError(t, err, "server should answer initialize")

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	require.NoError(t, cmd.Process.Signal(syscall.SIGTERM))

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		cmd.Process.Kill()
		t.Fatal("fsl lsp ignored SIGTERM")
	}
}

func TestResolveMigrationsDir(t *testing.T) {
	writeMigration := func(t *testing.T, dir, name string) {
		t.Helper()
		require.NoError(t, os.MkdirAll(dir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("{}"), 0o644))
	}

	tests := []struct {
		name  string
		setup func(t *testing.T, root string)
		want  string
	}{
		{
			name: "migrations inside the schema directory",
			setup: func(t *testing.T, root string) {
				writeMigration(t, filepath.Join(root, "schemas", "migrations"), "20260101000000_init.json")
			},
			want: filepath.Join("schemas", "migrations"),
		},
		{
			name: "migrations beside the schema directory",
			setup: func(t *testing.T, root string) {
				writeMigration(t, filepath.Join(root, "migrations"), "20260101000000_init.json")
			},
			want: "migrations",
		},
		{
			name: "unrelated json beside the schema directory is ignored",
			setup: func(t *testing.T, root string) {
				writeMigration(t, filepath.Join(root, "migrations"), "seed.json")
			},
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			require.NoError(t, os.MkdirAll(filepath.Join(root, "schemas"), 0o755))
			tt.setup(t, root)

			withSlash := resolveMigrationsDir(filepath.Join(root, "schemas") + string(filepath.Separator))
			withoutSlash := resolveMigrationsDir(filepath.Join(root, "schemas"))
			if tt.want == "" {
				assert.Equal(t, filepath.Join(root, "schemas", "migrations"), withSlash)
				assert.Equal(t, filepath.Join(root, "migrations"), withoutSlash)
				return
			}
			assert.Equal(t, filepath.Join(root, tt.want), withSlash)
			assert.Equal(t, filepath.Join(root, tt.want), withoutSlash)
		})
	}
}

func TestParseSeedJSONKeepsLargeIntegers(t *testing.T) {
	docs, err := parseSeedJSON([]byte(`[{"schema":"post","data":{"tweetId":1234567890123456789}}]`))
	require.NoError(t, err)

	payload, err := json.Marshal(docs[0].Data)
	require.NoError(t, err)
	assert.JSONEq(t, `{"tweetId":1234567890123456789}`, string(payload))
	assert.Contains(t, string(payload), "1234567890123456789")

	_, err = parseSeedJSON([]byte(`[] trailing`))
	assert.Error(t, err)
}

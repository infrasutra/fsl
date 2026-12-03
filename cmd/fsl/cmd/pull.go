package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

var pullOutput string

var pullCmd = &cobra.Command{
	Use:   "pull",
	Short: "Pull schemas from the CMS server",
	Long: `Download FSL schemas from the CMS server to a local directory.

Schemas are written as .fsl files using the schema name as the filename.
Existing files with the same name will be overwritten.

Examples:
  # Pull schemas into the configured schema directory
  fsl pull

  # Pull schemas into a custom directory
  fsl pull --output ./downloaded-schemas`,
	RunE: runPull,
}

func init() {
	rootCmd.AddCommand(pullCmd)
	pullCmd.Flags().StringVar(&pullOutput, "output", "", "Directory to write downloaded schemas (defaults to configured schema directory)")
}

type schemaListItem struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Content string `json:"content"`
	Slug    string `json:"slug"`
}

func runPull(cmd *cobra.Command, args []string) error {
	outputDir := pullOutput
	if outputDir == "" {
		outputDir = GetSchemaDirectory()
	}

	client, err := newAPIClient()
	if err != nil {
		return err
	}

	body, err := client.apiRequest("GET", "/api/v1/schemas", nil)
	if err != nil {
		return fmt.Errorf("failed to fetch schemas: %w", err)
	}

	schemas, err := unmarshalListResponse[schemaListItem](body, "schemas", "data")
	if err != nil {
		return err
	}

	if len(schemas) == 0 {
		fmt.Println("No schemas found on the server.")
		return nil
	}

	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return fmt.Errorf("failed to create output directory %s: %w", outputDir, err)
	}

	root, err := os.OpenRoot(outputDir)
	if err != nil {
		return fmt.Errorf("failed to open output directory %s: %w", outputDir, err)
	}
	defer root.Close()

	downloaded, failed := 0, 0
	for _, schema := range schemas {
		filename := schemaFilename(schema)

		if err := root.WriteFile(filename, []byte(schema.Content), 0o644); err != nil {
			fmt.Printf("\033[31m✗\033[0m %s — write failed: %v\n", filename, err)
			failed++
			continue
		}

		fmt.Printf("\033[32m✓\033[0m %s\n", filepath.Join(outputDir, filename))
		downloaded++
	}

	fmt.Println()
	if failed > 0 {
		return fmt.Errorf("pull completed with errors: %d downloaded, %d failed", downloaded, failed)
	}
	fmt.Printf("\033[32mPull complete:\033[0m %d schema(s) downloaded to %s\n", downloaded, outputDir)
	return nil
}

func schemaFilename(s schemaListItem) string {
	base := s.Slug
	if base == "" {
		base = s.Name
	}
	if base == "" {
		base = s.ID
	}
	if filepath.Ext(base) != ".fsl" {
		base += ".fsl"
	}
	return base
}

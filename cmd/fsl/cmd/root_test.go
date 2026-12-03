package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFindConfigFile(t *testing.T) {
	tests := []struct {
		name  string
		files []string
		want  string
	}{
		{name: "prefers .fsl.yaml over .fsl.yml", files: []string{".fsl.yaml", ".fsl.yml"}, want: ".fsl.yaml"},
		{name: "prefers .fsl.yml over legacy .fluxcms.yaml", files: []string{".fsl.yml", ".fluxcms.yaml"}, want: ".fsl.yml"},
		{name: "prefers legacy .fluxcms.yaml over .fluxcms.yml", files: []string{".fluxcms.yaml", ".fluxcms.yml"}, want: ".fluxcms.yaml"},
		{name: "falls back to legacy .fluxcms.yml", files: []string{".fluxcms.yml"}, want: ".fluxcms.yml"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			for _, name := range tt.files {
				require.NoError(t, os.WriteFile(filepath.Join(root, name), []byte("version: \"1\"\n"), 0o644))
			}

			nested := filepath.Join(root, "a", "b")
			require.NoError(t, os.MkdirAll(nested, 0o755))

			assert.Equal(t, filepath.Join(root, tt.want), findConfigFile(nested))
		})
	}
}

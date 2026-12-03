package cmd

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"time"

	"github.com/infrasutra/fsl/lsp"
	"github.com/spf13/cobra"
)

var (
	lspStdio  bool
	lspSocket string
)

var lspCmd = &cobra.Command{
	Use:   "lsp",
	Short: "Start the FSL Language Server Protocol server",
	Long: `Start the FSL Language Server for editor integration.

The LSP server provides:
  - Real-time error diagnostics
  - Autocomplete for types and decorators
  - Hover information
  - Go-to-definition
  - Document symbols outline

Examples:
  # Start with stdio transport (default, for editors)
  fsl lsp --stdio

  # Start with socket transport
  fsl lsp --socket=:9999`,
	RunE: runLSP,
}

func init() {
	rootCmd.AddCommand(lspCmd)
	lspCmd.Flags().BoolVar(&lspStdio, "stdio", true, "Use stdio transport")
	lspCmd.Flags().StringVar(&lspSocket, "socket", "", "Use socket transport on specified address (e.g., :9999)")
}

func runLSP(cmd *cobra.Command, args []string) error {
	if lspSocket != "" {
		return runSocketServer(lspSocket)
	}
	return lsp.NewServer(os.Stdin, os.Stdout).Run(context.Background())
}

func runSocketServer(addr string) error {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("failed to listen on %s: %w", addr, err)
	}
	defer listener.Close()

	fmt.Fprintf(os.Stderr, "FSL LSP server listening on %s\n", addr)

	for {
		conn, err := listener.Accept()
		if errors.Is(err, net.ErrClosed) {
			return nil
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to accept connection: %v\n", err)
			time.Sleep(100 * time.Millisecond)
			continue
		}

		go func(c net.Conn) {
			defer c.Close()
			lsp.NewServer(c, c).Run(context.Background())
		}(conn)
	}
}

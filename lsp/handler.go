package lsp

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

var Version = "dev"

const workspaceSymbolResultLimit = 200

// Handler handles LSP requests and notifications
type Handler struct {
	server      *Server
	initialized bool
}

// NewHandler creates a new LSP handler
func NewHandler(server *Server) *Handler {
	return &Handler{
		server: server,
	}
}

// Handle processes an incoming message
func (h *Handler) Handle(msg *JSONRPCMessage) *JSONRPCMessage {

	if msg.ID == nil {
		h.handleNotification(msg.Method, msg.Params)
		return nil
	}

	result, err := h.handleRequest(msg.Method, msg.Params)
	if err != nil {
		return &JSONRPCMessage{
			JSONRPC: "2.0",
			ID:      msg.ID,
			Error: &JSONRPCError{
				Code:    -32603,
				Message: err.Error(),
			},
		}
	}

	resultJSON, _ := json.Marshal(result)
	return &JSONRPCMessage{
		JSONRPC: "2.0",
		ID:      msg.ID,
		Result:  resultJSON,
	}
}

func (h *Handler) handleRequest(method string, params json.RawMessage) (interface{}, error) {
	switch method {
	case "initialize":
		return h.handleInitialize(params)
	case "shutdown":
		return h.handleShutdown()
	case "textDocument/completion":
		return h.handleCompletion(params)
	case "textDocument/hover":
		return h.handleHover(params)
	case "textDocument/definition":
		return h.handleDefinition(params)
	case "textDocument/documentSymbol":
		return h.handleDocumentSymbol(params)
	case "workspace/symbol":
		return h.handleWorkspaceSymbol(params)
	case "textDocument/references":
		return h.handleReferences(params)
	case "textDocument/prepareRename":
		return h.handlePrepareRename(params)
	case "textDocument/rename":
		return h.handleRename(params)
	case "textDocument/formatting":
		return h.handleFormatting(params)
	default:
		return nil, nil
	}
}

func (h *Handler) handleNotification(method string, params json.RawMessage) {
	switch method {
	case "initialized":
		h.initialized = true
	case "exit":
		h.server.Shutdown()
	case "textDocument/didOpen":
		h.handleDidOpen(params)
	case "textDocument/didChange":
		h.handleDidChange(params)
	case "textDocument/didClose":
		h.handleDidClose(params)
	case "textDocument/didSave":
		h.handleDidSave(params)
	}
}

func (h *Handler) handleInitialize(params json.RawMessage) (*InitializeResult, error) {
	return &InitializeResult{
		Capabilities: ServerCapabilities{
			TextDocumentSync: &TextDocumentSyncOptions{
				OpenClose: true,
				Change:    SyncKindFull,
				Save: &SaveOptions{
					IncludeText: true,
				},
			},
			CompletionProvider: &CompletionOptions{
				TriggerCharacters: []string{"@", ":", " "},
				ResolveProvider:   false,
			},
			HoverProvider:              true,
			DefinitionProvider:         true,
			DocumentSymbolProvider:     true,
			WorkspaceSymbolProvider:    true,
			ReferencesProvider:         true,
			DocumentFormattingProvider: true,
			RenameProvider: &RenameOptions{
				PrepareProvider: true,
			},
		},
		ServerInfo: &ServerInfo{
			Name:    "fsl-lsp",
			Version: Version,
		},
	}, nil
}

func (h *Handler) handleShutdown() (interface{}, error) {
	return nil, nil
}

func (h *Handler) handleDidOpen(params json.RawMessage) {
	var p DidOpenTextDocumentParams
	if err := json.Unmarshal(params, &p); err != nil {
		return
	}

	h.server.GetDocuments().Open(p.TextDocument.URI, p.TextDocument.Text, p.TextDocument.Version)
	h.publishDiagnostics(p.TextDocument.URI)
}

func (h *Handler) handleDidChange(params json.RawMessage) {
	var p DidChangeTextDocumentParams
	if err := json.Unmarshal(params, &p); err != nil {
		return
	}

	if len(p.ContentChanges) > 0 {
		lastChange := p.ContentChanges[len(p.ContentChanges)-1]
		h.server.GetDocuments().Update(p.TextDocument.URI, lastChange.Text, p.TextDocument.Version)
	}

	h.publishDiagnostics(p.TextDocument.URI)
}

func (h *Handler) handleDidClose(params json.RawMessage) {
	var p DidCloseTextDocumentParams
	if err := json.Unmarshal(params, &p); err != nil {
		return
	}

	h.server.GetDocuments().Close(p.TextDocument.URI)
}

func (h *Handler) handleDidSave(params json.RawMessage) {
	var p DidSaveTextDocumentParams
	if err := json.Unmarshal(params, &p); err != nil {
		return
	}

	h.publishDiagnostics(p.TextDocument.URI)
}

func (h *Handler) handleCompletion(params json.RawMessage) (interface{}, error) {
	var p CompletionParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, err
	}

	doc := h.server.GetDocuments().Get(p.TextDocument.URI)
	if doc == nil {
		return &CompletionList{Items: []CompletionItem{}}, nil
	}

	return GetCompletions(doc, doc.fromUTF16(p.Position)), nil
}

func (h *Handler) handleHover(params json.RawMessage) (interface{}, error) {
	var p TextDocumentPositionParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, err
	}

	doc := h.server.GetDocuments().Get(p.TextDocument.URI)
	if doc == nil {
		return nil, nil
	}

	return GetHover(doc, doc.fromUTF16(p.Position)), nil
}

func (h *Handler) handleDefinition(params json.RawMessage) (interface{}, error) {
	var p TextDocumentPositionParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, err
	}

	doc := h.server.GetDocuments().Get(p.TextDocument.URI)
	if doc == nil {
		return nil, nil
	}

	location := GetDefinition(doc, doc.fromUTF16(p.Position))
	if location != nil {
		location.Range = doc.rangeToUTF16(location.Range)
	}
	return location, nil
}

func (h *Handler) handleDocumentSymbol(params json.RawMessage) (interface{}, error) {
	var p DocumentSymbolParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, err
	}

	doc := h.server.GetDocuments().Get(p.TextDocument.URI)
	if doc == nil {
		return []DocumentSymbol{}, nil
	}

	symbols := GetDocumentSymbols(doc)
	doc.symbolsToUTF16(symbols)
	return symbols, nil
}

func (h *Handler) handleWorkspaceSymbol(params json.RawMessage) (interface{}, error) {
	var p WorkspaceSymbolParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, err
	}

	query := strings.ToLower(strings.TrimSpace(p.Query))
	results := make([]SymbolInformation, 0)

	for _, doc := range h.server.GetDocuments().All() {
		symbols := GetDocumentSymbols(doc)
		doc.symbolsToUTF16(symbols)
		if collectWorkspaceSymbols(doc.URI, symbols, "", query, &results) {
			break
		}
	}

	sort.Slice(results, func(i, j int) bool {
		if results[i].Name != results[j].Name {
			return results[i].Name < results[j].Name
		}
		if results[i].Location.URI != results[j].Location.URI {
			return results[i].Location.URI < results[j].Location.URI
		}
		if results[i].Location.Range.Start.Line != results[j].Location.Range.Start.Line {
			return results[i].Location.Range.Start.Line < results[j].Location.Range.Start.Line
		}
		return results[i].Location.Range.Start.Character < results[j].Location.Range.Start.Character
	})

	return results, nil
}

func collectWorkspaceSymbols(uri string, symbols []DocumentSymbol, containerName, query string, results *[]SymbolInformation) bool {
	for _, symbol := range symbols {
		if query == "" || strings.Contains(strings.ToLower(symbol.Name), query) {
			*results = append(*results, SymbolInformation{
				Name:          symbol.Name,
				Kind:          symbol.Kind,
				Tags:          symbol.Tags,
				Deprecated:    symbol.Deprecated,
				ContainerName: containerName,
				Location: Location{
					URI:   uri,
					Range: symbol.SelectionRange,
				},
			})

			if len(*results) >= workspaceSymbolResultLimit {
				return true
			}
		}

		if len(symbol.Children) > 0 {
			if collectWorkspaceSymbols(uri, symbol.Children, symbol.Name, query, results) {
				return true
			}
		}
	}

	return false
}

func (h *Handler) handleReferences(params json.RawMessage) (interface{}, error) {
	var p ReferenceParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, err
	}

	doc := h.server.GetDocuments().Get(p.TextDocument.URI)
	if doc == nil {
		return []Location{}, nil
	}

	docs := h.schemaDocuments(doc)
	locations := referencesIn(doc, doc.fromUTF16(p.Position), p.Context.IncludeDeclaration, docs)
	byURI := documentsByURI(docs)
	for i, location := range locations {
		locations[i].Range = byURI[location.URI].rangeToUTF16(location.Range)
	}
	return locations, nil
}

func (h *Handler) handlePrepareRename(params json.RawMessage) (interface{}, error) {
	var p TextDocumentPositionParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, err
	}

	doc := h.server.GetDocuments().Get(p.TextDocument.URI)
	if doc == nil {
		return nil, nil
	}

	result := prepareRenameIn(doc, doc.fromUTF16(p.Position), h.schemaDocuments(doc))
	if result != nil {
		result.Range = doc.rangeToUTF16(result.Range)
	}
	return result, nil
}

func (h *Handler) handleRename(params json.RawMessage) (interface{}, error) {
	var p RenameParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, err
	}

	doc := h.server.GetDocuments().Get(p.TextDocument.URI)
	if doc == nil {
		return nil, nil
	}

	docs := h.schemaDocuments(doc)
	edit := renameIn(doc, doc.fromUTF16(p.Position), p.NewName, docs)
	if edit == nil {
		return edit, nil
	}
	byURI := documentsByURI(docs)
	for uri, edits := range edit.Changes {
		for i, e := range edits {
			edits[i].Range = byURI[uri].rangeToUTF16(e.Range)
		}
	}
	return edit, nil
}

func (h *Handler) schemaDocuments(doc *Document) []*Document {
	docs := schemaDirectoryDocuments(doc, h.server.GetDocuments().All())
	sort.Slice(docs, func(i, j int) bool { return docs[i].URI < docs[j].URI })
	return docs
}

func (h *Handler) publishDiagnostics(uri string) {
	if h.server.GetDocuments().Get(uri) == nil {
		return
	}
	open := h.server.GetDocuments().All()
	for _, doc := range open {
		if doc.URI == uri || documentDirectory(doc.URI) == documentDirectory(uri) {
			diagnostics := GetDiagnostics(doc, schemaDirectoryDocuments(doc, open))
			for i, d := range diagnostics {
				diagnostics[i].Range = doc.rangeToUTF16(d.Range)
			}
			h.server.PublishDiagnostics(doc.URI, diagnostics)
		}
	}
}

func documentDirectory(uri string) string {
	if path, ok := documentPath(uri); ok {
		return filepath.Dir(path)
	}
	return ""
}

func documentPath(uri string) (string, bool) {
	return uriToPath(uri, runtime.GOOS)
}

func uriToPath(uri, goos string) (string, bool) {
	parsed, err := url.Parse(uri)
	if err != nil || parsed.Scheme != "file" {
		return "", false
	}
	path := parsed.Path
	if goos != "windows" {
		return path, true
	}
	if len(path) >= 3 && path[0] == '/' && path[2] == ':' {
		path = path[1:]
	}
	return strings.ReplaceAll(path, "/", `\`), true
}

func pathToURI(path, goos string) string {
	if goos == "windows" {
		path = "/" + strings.ReplaceAll(path, `\`, "/")
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}

func schemaDirectoryDocuments(doc *Document, open []*Document) []*Document {
	dir := documentDirectory(doc.URI)
	docs := []*Document{}
	seen := map[string]bool{}
	for _, other := range open {
		if documentDirectory(other.URI) == dir {
			docs = append(docs, other)
			if path, ok := documentPath(other.URI); ok {
				seen[path] = true
			}
		}
	}
	if dir == "" {
		return docs
	}
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		if entry.IsDir() || filepath.Ext(path) != ".fsl" || seen[path] {
			continue
		}
		if content, err := os.ReadFile(path); err == nil {
			docs = append(docs, NewDocument(pathToURI(path, runtime.GOOS), string(content), 0))
		}
	}
	return docs
}

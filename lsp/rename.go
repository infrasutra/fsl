package lsp

// PrepareRenameResult represents the result of a prepare rename request
type PrepareRenameResult struct {
	Range       Range  `json:"range"`
	Placeholder string `json:"placeholder"`
}

// RenameParams represents rename request parameters
type RenameParams struct {
	TextDocumentPositionParams
	NewName string `json:"newName"`
}

// WorkspaceEdit represents changes to many resources managed in the workspace
type WorkspaceEdit struct {
	Changes map[string][]TextEdit `json:"changes,omitempty"`
}

// GetPrepareRename checks if a symbol at the given position can be renamed
func GetPrepareRename(doc *Document, pos Position) *PrepareRenameResult {
	return prepareRenameIn(doc, pos, []*Document{doc})
}

func prepareRenameIn(doc *Document, pos Position, docs []*Document) *PrepareRenameResult {
	word := doc.GetWordAt(pos)
	if !declaresTypeOrEnum(docs, word) {
		return nil
	}
	return &PrepareRenameResult{Range: doc.GetWordRange(pos), Placeholder: word}
}

// GetRename computes workspace edits to rename a symbol
func GetRename(doc *Document, pos Position, newName string) *WorkspaceEdit {
	return renameIn(doc, pos, newName, []*Document{doc})
}

func renameIn(doc *Document, pos Position, newName string, docs []*Document) *WorkspaceEdit {
	word := doc.GetWordAt(pos)
	if !declaresTypeOrEnum(docs, word) {
		return nil
	}

	changes := map[string][]TextEdit{}
	for _, d := range docs {
		if edits := findRenameEdits(d, word, newName); len(edits) > 0 {
			changes[d.URI] = edits
		}
	}
	if len(changes) == 0 {
		return nil
	}
	return &WorkspaceEdit{Changes: changes}
}

func declaresTypeOrEnum(docs []*Document, name string) bool {
	for _, d := range docs {
		schema := d.GetSchema()
		if schema == nil {
			continue
		}
		for _, t := range schema.Types {
			if t.Name == name {
				return true
			}
		}
		for _, e := range schema.Enums {
			if e.Name == name {
				return true
			}
		}
	}
	return false
}

// findRenameEdits finds all occurrences of oldName and creates text edits to replace with newName
func findRenameEdits(doc *Document, oldName, newName string) []TextEdit {
	var edits []TextEdit
	for _, match := range findIdentifiers(doc, oldName) {
		edits = append(edits, TextEdit{Range: match.rng, NewText: newName})
	}
	return edits
}

package lsp

import (
	"strings"

	"github.com/infrasutra/fsl/parser"
)

// GetDefinition returns the definition location for a symbol
func GetDefinition(doc *Document, pos Position) *Location {
	word := doc.GetWordAt(pos)
	if word == "" {
		return nil
	}

	schema := doc.GetSchema()
	if schema == nil {
		return nil
	}

	for _, t := range schema.Types {
		if t.Name == word {
			loc := findTypeDefinition(doc, t.Name)
			if loc != nil {
				return loc
			}
		}
	}

	for _, e := range schema.Enums {
		if e.Name == word {
			loc := findEnumDefinition(doc, e.Name)
			if loc != nil {
				return loc
			}
		}
	}

	return nil
}

// GetReferences returns all references to a symbol
func GetReferences(doc *Document, pos Position, includeDeclaration bool) []Location {
	return referencesIn(doc, pos, includeDeclaration, []*Document{doc})
}

func referencesIn(doc *Document, pos Position, includeDeclaration bool, docs []*Document) []Location {
	word := doc.GetWordAt(pos)
	if !declaresTypeOrEnum(docs, word) {
		return nil
	}

	var locations []Location
	for _, d := range docs {
		locations = append(locations, findTypeReferences(d, word, includeDeclaration)...)
	}
	return locations
}

func findTypeDefinition(doc *Document, typeName string) *Location {
	for i, line := range doc.Lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "type ") {
			rest := strings.TrimPrefix(trimmed, "type ")
			parts := strings.Fields(rest)
			if len(parts) > 0 && parts[0] == typeName {
				col := strings.Index(line, typeName)
				return &Location{
					URI: doc.URI,
					Range: Range{
						Start: Position{Line: i, Character: col},
						End:   Position{Line: i, Character: col + len(typeName)},
					},
				}
			}
		}
	}
	return nil
}

func findEnumDefinition(doc *Document, enumName string) *Location {
	for i, line := range doc.Lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "enum ") {
			rest := strings.TrimPrefix(trimmed, "enum ")
			parts := strings.Fields(rest)
			if len(parts) > 0 && parts[0] == enumName {
				col := strings.Index(line, enumName)
				return &Location{
					URI: doc.URI,
					Range: Range{
						Start: Position{Line: i, Character: col},
						End:   Position{Line: i, Character: col + len(enumName)},
					},
				}
			}
		}
	}
	return nil
}

func findTypeReferences(doc *Document, typeName string, includeDeclaration bool) []Location {
	var locations []Location
	for _, match := range findIdentifiers(doc, typeName) {
		if includeDeclaration || !match.declaration {
			locations = append(locations, Location{URI: doc.URI, Range: match.rng})
		}
	}
	return locations
}

type identifierMatch struct {
	rng         Range
	declaration bool
}

func findIdentifiers(doc *Document, name string) []identifierMatch {
	var matches []identifierMatch
	lexer := parser.NewLexer(doc.Content)
	var prev parser.TokenType
	var prevLiteral string
	afterEnum, inEnum, inSlices := false, false, false
	for tok := lexer.NextToken(); tok.Type != parser.TokenEOF || tok.Literal != ""; prev, prevLiteral, tok = tok.Type, tok.Literal, lexer.NextToken() {
		switch {
		case inEnum:
			inEnum = tok.Type != parser.TokenRBrace
		case tok.Type == parser.TokenEnumKeyword:
			afterEnum = true
		case tok.Type == parser.TokenLBrace:
			inEnum, afterEnum = afterEnum, false
		case tok.Type == parser.TokenLParen:
			inSlices = prev == parser.TokenIdent && prevLiteral == parser.DecSlices
		case tok.Type == parser.TokenRParen:
			inSlices = false
		case tok.Type == parser.TokenString && inSlices && tok.Literal == name:
			start := Position{Line: tok.Line - 1, Character: tok.Column}
			matches = append(matches, identifierMatch{
				rng: Range{Start: start, End: Position{Line: start.Line, Character: start.Character + len(name)}},
			})
		case tok.Type == parser.TokenIdent && tok.Literal == name:
			start := Position{Line: tok.Line - 1, Character: tok.Column - 1}
			matches = append(matches, identifierMatch{
				rng:         Range{Start: start, End: Position{Line: start.Line, Character: start.Character + len(name)}},
				declaration: prev == parser.TokenTypeKeyword || prev == parser.TokenEnumKeyword,
			})
		}
	}
	return matches
}

func isTypeDeclaration(line, typeName string) bool {
	f := strings.Fields(line)
	return len(f) >= 2 && (f[0] == "type" || f[0] == "enum") && (f[1] == typeName || strings.HasPrefix(f[1], typeName+"{"))
}

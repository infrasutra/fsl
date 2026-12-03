package parser

import (
	"fmt"
	"strconv"
	"strings"
)

type Parser struct {
	lexer   *Lexer
	curTok  Token
	peekTok Token
	errors  []string
}

func NewParser(lexer *Lexer) *Parser {
	p := &Parser{
		lexer:  lexer,
		errors: []string{},
	}
	p.nextToken()
	p.nextToken()
	return p
}

func (p *Parser) nextToken() {
	p.curTok = p.peekTok
	p.peekTok = p.lexer.NextToken()
	if p.curTok.Type == TokenEOF && p.curTok.Literal != "" {
		p.error(fmt.Sprintf("unexpected character %q", p.curTok.Literal))
	}
}

func (p *Parser) ParseSchema() (*Schema, error) {
	schema := &Schema{
		Types: []TypeDef{},
		Enums: []EnumDef{},
	}

	for p.curTok.Type != TokenEOF {
		if p.curTok.Type == TokenAt || p.curTok.Type == TokenTypeKeyword {
			typeDef, err := p.parseTypeDef()
			if err != nil {
				return nil, err
			}
			schema.Types = append(schema.Types, *typeDef)
		} else if p.curTok.Type == TokenEnumKeyword {
			enumDef, err := p.parseEnumDef()
			if err != nil {
				return nil, err
			}
			schema.Enums = append(schema.Enums, *enumDef)
		} else {
			return nil, p.error(fmt.Sprintf("expected 'type', 'enum', or '@', got %s", p.curTok.Type))
		}
	}

	if len(p.errors) > 0 {
		return nil, fmt.Errorf("%s", strings.Join(p.errors, "; "))
	}

	return schema, nil
}

func (p *Parser) parseEnumDef() (*EnumDef, error) {
	if p.curTok.Type != TokenEnumKeyword {
		return nil, p.error(fmt.Sprintf("expected 'enum' keyword, got %s", p.curTok.Type))
	}
	p.nextToken()

	if p.curTok.Type != TokenIdent {
		return nil, p.error(fmt.Sprintf("expected enum name, got %s", p.curTok.Type))
	}
	enumDef := &EnumDef{
		Name:   p.curTok.Literal,
		Values: []string{},
	}
	p.nextToken()

	if p.curTok.Type != TokenLBrace {
		return nil, p.error(fmt.Sprintf("expected '{', got %s", p.curTok.Type))
	}
	p.nextToken()

	for p.curTok.Type != TokenRBrace && p.curTok.Type != TokenEOF {
		if p.curTok.Type != TokenIdent {
			return nil, p.error(fmt.Sprintf("expected enum value, got %s", p.curTok.Type))
		}
		enumDef.Values = append(enumDef.Values, p.curTok.Literal)
		p.nextToken()

		if p.curTok.Type == TokenComma {
			p.nextToken()
		}
	}

	if p.curTok.Type != TokenRBrace {
		return nil, p.error(fmt.Sprintf("expected '}', got %s", p.curTok.Type))
	}
	p.nextToken()

	return enumDef, nil
}

func (p *Parser) parseTypeDef() (*TypeDef, error) {
	typeDef := &TypeDef{
		Decorators: []Decorator{},
		Fields:     []FieldDef{},
	}

	for p.curTok.Type == TokenAt {
		decorator, err := p.parseDecorator()
		if err != nil {
			return nil, err
		}
		typeDef.Decorators = append(typeDef.Decorators, *decorator)
	}

	if p.curTok.Type != TokenTypeKeyword {
		return nil, p.error(fmt.Sprintf("expected 'type' keyword, got %s", p.curTok.Type))
	}
	p.nextToken()

	if p.curTok.Type != TokenIdent {
		return nil, p.error(fmt.Sprintf("expected type name, got %s", p.curTok.Type))
	}
	typeDef.Name = p.curTok.Literal
	p.nextToken()

	if p.curTok.Type != TokenLBrace {
		return nil, p.error(fmt.Sprintf("expected '{', got %s", p.curTok.Type))
	}
	p.nextToken()

	for p.curTok.Type != TokenRBrace && p.curTok.Type != TokenEOF {
		field, err := p.parseFieldDef()
		if err != nil {
			return nil, err
		}
		typeDef.Fields = append(typeDef.Fields, *field)
	}

	if p.curTok.Type != TokenRBrace {
		return nil, p.error(fmt.Sprintf("expected '}', got %s", p.curTok.Type))
	}
	p.nextToken()

	return typeDef, nil
}

func (p *Parser) parseFieldDef() (*FieldDef, error) {
	field := &FieldDef{
		Decorators: make(map[string]any),
	}

	if p.curTok.Type != TokenIdent {
		return nil, p.error(fmt.Sprintf("expected field name, got %s", p.curTok.Type))
	}
	field.Name = p.curTok.Literal
	p.nextToken()

	if p.curTok.Type != TokenColon {
		return nil, p.error(fmt.Sprintf("expected ':', got %s", p.curTok.Type))
	}
	p.nextToken()

	if p.curTok.Type == TokenLBracket {
		field.Array = true
		p.nextToken()

		if p.curTok.Type == TokenString {
			inlineEnum, err := p.parseInlineEnum()
			if err != nil {
				return nil, err
			}
			field.InlineEnum = inlineEnum
			field.Type = "Enum"
		} else if p.curTok.Type != TokenIdent {
			return nil, p.error(fmt.Sprintf("expected type name, got %s", p.curTok.Type))
		} else {
			field.Type = p.curTok.Literal
			p.nextToken()
		}

		if p.curTok.Type == TokenBang {
			field.Required = true
			p.nextToken()
		}

		if p.curTok.Type != TokenRBracket {
			return nil, p.error(fmt.Sprintf("expected ']', got %s", p.curTok.Type))
		}
		p.nextToken()

		if p.curTok.Type == TokenBang {
			field.ArrayReq = true
			p.nextToken()
		}
	} else if p.curTok.Type == TokenString {
		inlineEnum, err := p.parseInlineEnum()
		if err != nil {
			return nil, err
		}
		field.InlineEnum = inlineEnum
		field.Type = "Enum"

		if p.curTok.Type == TokenBang {
			field.Required = true
			p.nextToken()
		}
	} else {
		if p.curTok.Type != TokenIdent {
			return nil, p.error(fmt.Sprintf("expected type name, got %s", p.curTok.Type))
		}
		field.Type = p.curTok.Literal
		p.nextToken()

		if p.curTok.Type == TokenBang {
			field.Required = true
			p.nextToken()
		}
	}

	for p.curTok.Type == TokenAt {
		decorator, err := p.parseDecorator()
		if err != nil {
			return nil, err
		}
		field.Decorators[decorator.Name] = p.decoratorArgsToValue(decorator.Args)

		if decorator.Name == DecRelation {
			field.IsRelation = true
		}
	}

	return field, nil
}

func (p *Parser) parseInlineEnum() ([]string, error) {
	values := []string{}

	if p.curTok.Type != TokenString {
		return nil, p.error(fmt.Sprintf("expected string for enum value, got %s", p.curTok.Type))
	}
	values = append(values, p.curTok.Literal)
	p.nextToken()

	for p.curTok.Type == TokenPipe {
		p.nextToken()

		if p.curTok.Type != TokenString {
			return nil, p.error(fmt.Sprintf("expected string after '|', got %s", p.curTok.Type))
		}
		values = append(values, p.curTok.Literal)
		p.nextToken()
	}

	return values, nil
}

func (p *Parser) parseDecorator() (*Decorator, error) {
	if p.curTok.Type != TokenAt {
		return nil, p.error(fmt.Sprintf("expected '@', got %s", p.curTok.Type))
	}
	p.nextToken()

	if p.curTok.Type != TokenIdent {
		return nil, p.error(fmt.Sprintf("expected decorator name, got %s", p.curTok.Type))
	}

	decorator := &Decorator{
		Name: p.curTok.Literal,
		Args: []any{},
	}
	p.nextToken()

	if p.curTok.Type == TokenLParen {
		p.nextToken()

		for p.curTok.Type != TokenRParen && p.curTok.Type != TokenEOF {
			arg, err := p.parseDecoratorArg()
			if err != nil {
				return nil, err
			}
			decorator.Args = append(decorator.Args, arg)

			if p.curTok.Type == TokenComma {
				p.nextToken()
			}
		}

		if p.curTok.Type != TokenRParen {
			return nil, p.error(fmt.Sprintf("expected ')', got %s", p.curTok.Type))
		}
		p.nextToken()
	}

	return decorator, nil
}

func (p *Parser) parseDecoratorArg() (any, error) {
	switch p.curTok.Type {
	case TokenString:
		val := p.curTok.Literal
		p.nextToken()
		return val, nil
	case TokenNumber:
		val := p.curTok.Literal
		p.nextToken()
		if intVal, err := strconv.ParseInt(val, 10, 64); err == nil {
			return intVal, nil
		}
		if floatVal, err := strconv.ParseFloat(val, 64); err == nil {
			return floatVal, nil
		}
		return nil, p.error(fmt.Sprintf("invalid number: %s", val))
	case TokenBool:
		val := p.curTok.Literal == "true"
		p.nextToken()
		return val, nil
	case TokenIdent:
		key := p.curTok.Literal
		p.nextToken()
		if p.curTok.Type == TokenColon {
			p.nextToken()
			if p.curTok.Type == TokenIdent && p.peekTok.Type == TokenColon {
				return nil, p.error("nested named arguments are not supported")
			}
			value, err := p.parseDecoratorArg()
			if err != nil {
				return nil, err
			}
			return map[string]any{key: value}, nil
		}
		return key, nil
	default:
		return nil, p.error(fmt.Sprintf("unexpected token in decorator argument: %s", p.curTok.Type))
	}
}

func (p *Parser) decoratorArgsToValue(args []any) any {
	if len(args) == 0 {
		return true
	}
	if len(args) == 1 {
		return args[0]
	}
	merged := make(map[string]any)
	hasMap := false
	for _, arg := range args {
		if m, ok := arg.(map[string]any); ok {
			hasMap = true
			for k, v := range m {
				merged[k] = v
			}
		}
	}
	if hasMap {
		return merged
	}
	return args
}

func (p *Parser) error(msg string) error {
	errMsg := fmt.Sprintf("parser error at line %d, column %d: %s", p.curTok.Line, p.curTok.Column, msg)
	p.errors = append(p.errors, errMsg)
	return fmt.Errorf("%s", errMsg)
}

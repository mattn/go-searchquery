package searchquery

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// TokenType represents the type of a token
type TokenType int

const (
	TokenTerm TokenType = iota // Regular term or phrase (e.g., "hello" or "hello world")
	TokenAND
	TokenOR
	TokenLParen
	TokenRParen
	TokenEOF
	TokenNOT // "-" prefix (e.g., -hello, -"hello world", -(a OR b))
)

// Token represents a parsed token
type Token struct {
	Type  TokenType
	Value string // Used only for Term tokens (including phrases)
	Pos   int    // Byte position in the input string
}

// TermNode represents a term or phrase node in the AST
type TermNode struct {
	Phrase string // Full phrase if it contains spaces
}

// IsNode implements Node interface
func (TermNode) IsNode() {}

// AndNode and OrNode represent boolean operator nodes
type AndNode struct {
	Left, Right Node
}

// IsNode implements Node interface
func (AndNode) IsNode() {}

type OrNode struct {
	Left, Right Node
}

// IsNode implements Node interface
func (OrNode) IsNode() {}

// NotNode represents an excluded term or group ("-term").
type NotNode struct {
	Child Node
}

// IsNode implements Node interface
func (NotNode) IsNode() {}

// Node is the interface for AST nodes
type Node interface {
	IsNode()
}

// LookupFunc is a callback function for token lookup/transformation
// If it returns an empty string, the token is treated as if it doesn't exist
type LookupFunc func(token string) string

// ParserOption is a functional option for Parser
type ParserOption func(*Parser)

// WithLookup sets a lookup function for token transformation
func WithLookup(fn LookupFunc) ParserOption {
	return func(p *Parser) {
		p.lookup = fn
	}
}

// Parser parses the query string
type Parser struct {
	input   string
	tokens  []Token
	current int
	lookup  LookupFunc
}

// NewParser creates a new parser instance
func NewParser(query string, opts ...ParserOption) *Parser {
	p := &Parser{input: strings.TrimSpace(query)}
	for _, opt := range opts {
		opt(p)
	}
	p.tokenize()
	return p
}

// isDelim reports whether r ends an unquoted term or keyword.
func isDelim(r rune) bool {
	return unicode.IsSpace(r) || r == '(' || r == ')'
}

// keywordAt reports whether input[i:] starts with keyword kw followed by a
// delimiter or the end of input.
func keywordAt(input string, i int, kw string) bool {
	if !strings.HasPrefix(input[i:], kw) {
		return false
	}
	if i+len(kw) == len(input) {
		return true
	}
	r, _ := utf8.DecodeRuneInString(input[i+len(kw):])
	return isDelim(r)
}

// tokenize splits the query into tokens
func (p *Parser) tokenize() {
	input := p.input
	i := 0
	for i < len(input) {
		r, size := utf8.DecodeRuneInString(input[i:])
		if unicode.IsSpace(r) { // includes U+3000 IDEOGRAPHIC SPACE
			i += size
			continue
		}

		if r == '(' {
			p.tokens = append(p.tokens, Token{Type: TokenLParen, Pos: i})
			i++
			continue
		}
		if r == ')' {
			p.tokens = append(p.tokens, Token{Type: TokenRParen, Pos: i})
			i++
			continue
		}

		// Match AND or OR (case-sensitive, uppercase only)
		if keywordAt(input, i, "AND") {
			p.tokens = append(p.tokens, Token{Type: TokenAND, Pos: i})
			i += 3
			continue
		}
		if keywordAt(input, i, "OR") {
			p.tokens = append(p.tokens, Token{Type: TokenOR, Pos: i})
			i += 2
			continue
		}

		// "-" directly followed by a term, phrase or group negates it.
		// A "-" inside a term (e.g., go-sqlite3) is not affected.
		if r == '-' && i+1 < len(input) {
			if next, _ := utf8.DecodeRuneInString(input[i+1:]); !unicode.IsSpace(next) && next != ')' {
				p.tokens = append(p.tokens, Token{Type: TokenNOT, Pos: i})
				i++
				continue
			}
		}

		// Quoted phrase or unquoted term
		var term string
		startPos := i
		if r == '"' {
			i++ // skip opening quote
			start := i
			for i < len(input) && input[i] != '"' {
				i++
			}
			// An unclosed quote takes the remaining text as the term.
			term = input[start:i]
			if i < len(input) {
				i++ // skip closing quote
			}
		} else {
			// Regular term (key:value extensions are treated as terms and ignored)
			for i < len(input) {
				r, size := utf8.DecodeRuneInString(input[i:])
				if isDelim(r) {
					break
				}
				i += size
			}
			term = input[startPos:i]
		}
		if term != "" {
			term = p.applyLookup(term)
		}
		if term == "" {
			// A removed term also drops the "-" that negated it.
			if n := len(p.tokens); n > 0 && p.tokens[n-1].Type == TokenNOT {
				p.tokens = p.tokens[:n-1]
			}
			continue
		}
		p.tokens = append(p.tokens, Token{Type: TokenTerm, Value: term, Pos: startPos})
	}
	p.tokens = append(p.tokens, Token{Type: TokenEOF, Pos: len(input)})
}

// applyLookup applies the lookup function to a term if set
func (p *Parser) applyLookup(term string) string {
	if p.lookup != nil {
		return p.lookup(term)
	}
	return term
}

// Parse builds the AST.
//
// Precedence, from strongest to weakest:
//
//	-x         NOT (prefix)
//	a AND b    explicit AND
//	a OR b     OR
//	a b        implicit AND (juxtaposition)
//
// So "a b OR c" means a AND (b OR c), as on X and Google, while
// "a AND b OR c" means (a AND b) OR c.
func (p *Parser) Parse() (Node, error) {
	p.current = 0
	if p.peek().Type == TokenEOF {
		return nil, fmt.Errorf("invalid expression")
	}
	node, err := p.parseImplicitAnd()
	if err != nil {
		return nil, err
	}
	if tok := p.peek(); tok.Type != TokenEOF {
		if tok.Type == TokenRParen {
			return nil, fmt.Errorf("mismatched parentheses at position %d", tok.Pos)
		}
		return nil, fmt.Errorf("unexpected token at position %d", tok.Pos)
	}
	return node, nil
}

func startsOperand(t TokenType) bool {
	return t == TokenTerm || t == TokenLParen || t == TokenNOT
}

func (p *Parser) parseImplicitAnd() (Node, error) {
	left, err := p.parseOr()
	if err != nil {
		return nil, err
	}
	for startsOperand(p.peek().Type) {
		right, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		left = &AndNode{Left: left, Right: right}
	}
	return left, nil
}

func (p *Parser) parseOr() (Node, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.peek().Type == TokenOR {
		p.next()
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		left = &OrNode{Left: left, Right: right}
	}
	return left, nil
}

func (p *Parser) parseAnd() (Node, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for p.peek().Type == TokenAND {
		p.next()
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		left = &AndNode{Left: left, Right: right}
	}
	return left, nil
}

func (p *Parser) parseUnary() (Node, error) {
	if p.peek().Type == TokenNOT {
		p.next()
		child, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &NotNode{Child: child}, nil
	}
	return p.parsePrimary()
}

func (p *Parser) parsePrimary() (Node, error) {
	tok := p.next()
	switch tok.Type {
	case TokenTerm:
		return &TermNode{Phrase: tok.Value}, nil
	case TokenLParen:
		if p.peek().Type == TokenRParen {
			return nil, fmt.Errorf("empty parentheses at position %d", tok.Pos)
		}
		node, err := p.parseImplicitAnd()
		if err != nil {
			return nil, err
		}
		if p.peek().Type != TokenRParen {
			return nil, fmt.Errorf("mismatched parentheses at position %d", tok.Pos)
		}
		p.next()
		return node, nil
	case TokenRParen:
		return nil, fmt.Errorf("mismatched parentheses at position %d", tok.Pos)
	default:
		return nil, fmt.Errorf("invalid expression at position %d", tok.Pos)
	}
}

// peek returns the current token without consuming it
func (p *Parser) peek() Token {
	if p.current >= len(p.tokens) {
		return Token{Type: TokenEOF, Pos: len(p.input)}
	}
	return p.tokens[p.current]
}

// next consumes and returns the current token
func (p *Parser) next() Token {
	tok := p.peek()
	if p.current < len(p.tokens) {
		p.current++
	}
	return tok
}

// Match determines whether the event content matches the query
func Match(content, query string) (bool, error) {
	if query == "" {
		return true, nil
	}
	parser := NewParser(query)
	ast, err := parser.Parse()
	if err != nil {
		return false, err
	}
	contentLower := strings.ToLower(content)
	return eval(ast, contentLower), nil
}

// eval recursively evaluates the AST against the lowercase content
func eval(node Node, contentLower string) bool {
	switch n := node.(type) {
	case *TermNode:
		termLower := strings.ToLower(n.Phrase)
		if strings.Contains(n.Phrase, " ") || strings.HasPrefix(n.Phrase, "\"") {
			// Exact phrase match (contiguous sequence)
			phraseLower := strings.ToLower(n.Phrase)
			return strings.Contains(contentLower, phraseLower)
		}
		// Single term: substring match
		return strings.Contains(contentLower, termLower)
	case *AndNode:
		return eval(n.Left, contentLower) && eval(n.Right, contentLower)
	case *OrNode:
		return eval(n.Left, contentLower) || eval(n.Right, contentLower)
	case *NotNode:
		return !eval(n.Child, contentLower)
	default:
		return false
	}
}

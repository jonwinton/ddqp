package ddqp

import (
	"io"

	"github.com/alecthomas/participle/v2/lexer"
)

// lexRules returns the token rules shared by every lexer state.
//
// afterOperand is the action for every token except ")" and "}", which use
// afterClose. In the "AfterClose" state it pops back to "Root".
func lexRules(afterOperand, afterClose lexer.Action) []lexer.Rule {
	return []lexer.Rule{
		{Name: "String", Pattern: `"(\\"|[^"])*"|'[^']*'`, Action: afterOperand},
		{Name: "SpaceAggregatorCondition", Pattern: `v:[ \t]*v[ \t]*[<>=]+[ \t]*-?([0-9]*[.])?[0-9]+`, Action: afterOperand},
		{Name: "ComparisonOperator", Pattern: `:>[=]?|:<[=]?|:~`, Action: afterOperand},
		{Name: "Ident", Pattern: `[a-zA-Z0-9_][\w\d\-\*\./]*`, Action: afterOperand},
		{Name: "FilterIdent", Pattern: `[*/$-][\w\d*\-\.\/]+`, Action: afterOperand},
		{Name: "Float", Pattern: `[+-]?([0-9]*[.])?[0-9]+`, Action: afterOperand},
		{Name: "Int", Pattern: `\d+`, Action: afterOperand},
		{Name: "Close", Pattern: `[)}]`, Action: afterClose},
		{Name: "Punct", Pattern: `[-[!@#$%^&*()+_={}\|:;"'<,>.?\/]|]`, Action: afterOperand},
		{Name: "EOL", Pattern: `[\n\r]+`},
		{Name: "whitespace", Pattern: `[ \t]+`},
	}
}

// This is the primary lexer for all parsers.
//
// After a closing ")" or "}" the lexer is in the "AfterClose" state, where
// a "*", "/", "+" or "-" is always an operator. Without it an operator glued
// to the next operand, such as the "*100" in "(a{*}) *100", would lex as one
// FilterIdent or Float token and lose the operand.
var statefulLex = lexer.MustStateful(lexer.Rules{
	"Root": lexRules(nil, lexer.Push("AfterClose")),
	"AfterClose": append(
		[]lexer.Rule{{Name: "Operator", Pattern: `[*/+-]`, Action: lexer.Pop()}},
		lexRules(lexer.Pop(), nil)...,
	),
})

// colonWordName is the token type of a word such as "or" or "in" that directly
// follows a colon inside a filter, as in the value "prefix:or". Such a word is
// part of a value. A word set apart by whitespace, as in "x:a OR y:b", is an
// operator and stays an Ident.
const colonWordName = "ColonWord"

var colonWords = map[string]bool{
	"AND": true, "OR": true, "NOT": true, "IN": true,
	"and": true, "or": true, "not": true, "in": true,
}

// lex is the primary lexer for all parsers. It wraps statefulLex and retypes
// the operator words that touch a preceding colon inside "{...}".
var lex lexer.Definition = colonWordDefinition{statefulLex}

type colonWordDefinition struct {
	lexer.Definition
}

func (d colonWordDefinition) Symbols() map[string]lexer.TokenType {
	symbols := map[string]lexer.TokenType{}
	next := lexer.TokenType(0)
	for name, t := range d.Definition.Symbols() {
		symbols[name] = t
		if t >= next {
			next = t + 1
		}
	}
	symbols[colonWordName] = next
	return symbols
}

func (d colonWordDefinition) Lex(filename string, r io.Reader) (lexer.Lexer, error) {
	inner, err := d.Definition.Lex(filename, r)
	if err != nil {
		return nil, err
	}
	return d.wrap(inner), nil
}

func (d colonWordDefinition) LexString(filename string, s string) (lexer.Lexer, error) {
	inner, err := d.Definition.(lexer.StringDefinition).LexString(filename, s)
	if err != nil {
		return nil, err
	}
	return d.wrap(inner), nil
}

func (d colonWordDefinition) wrap(inner lexer.Lexer) lexer.Lexer {
	symbols := d.Definition.Symbols()
	return &colonWordLexer{
		inner:     inner,
		ident:     symbols["Ident"],
		punct:     symbols["Punct"],
		closeTok:  symbols["Close"],
		colonWord: d.Symbols()[colonWordName],
	}
}

type colonWordLexer struct {
	inner                  lexer.Lexer
	ident, punct, closeTok lexer.TokenType
	colonWord              lexer.TokenType
	depth                  int
	prevColon              bool
	prevColonEnd           int
}

func (l *colonWordLexer) Next() (lexer.Token, error) {
	tok, err := l.inner.Next()
	if err != nil {
		return tok, err
	}
	touchesColon := l.prevColon && tok.Pos.Offset == l.prevColonEnd
	l.prevColon = false

	switch {
	case tok.Type == l.punct && tok.Value == "{":
		l.depth++
	case tok.Type == l.closeTok && tok.Value == "}" && l.depth > 0:
		l.depth--
	case tok.Type == l.punct && tok.Value == ":":
		l.prevColon = true
		l.prevColonEnd = tok.Pos.Offset + 1
	case tok.Type == l.ident && touchesColon && l.depth > 0 && colonWords[tok.Value]:
		tok.Type = l.colonWord
	}

	return tok, nil
}

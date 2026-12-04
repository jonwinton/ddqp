package ddqp

import (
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
var lex = lexer.MustStateful(lexer.Rules{
	"Root": lexRules(nil, lexer.Push("AfterClose")),
	"AfterClose": append(
		[]lexer.Rule{{Name: "Operator", Pattern: `[*/+-]`, Action: lexer.Pop()}},
		lexRules(lexer.Pop(), nil)...,
	),
})

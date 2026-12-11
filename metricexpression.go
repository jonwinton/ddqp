package ddqp

import (
	"fmt"
	"strings"

	"github.com/alecthomas/participle/v2"
	"github.com/alecthomas/participle/v2/lexer"
)

type Operator int

const (
	OpMul Operator = iota
	OpDiv
	OpAdd
	OpSub
)

var operatorMap = map[string]Operator{"+": OpAdd, "-": OpSub, "*": OpMul, "/": OpDiv}

func (o *Operator) Capture(s []string) error {
	*o = operatorMap[s[0]]
	return nil
}

type ExprValue struct {
	Subexpression         *MetricExpression            `  "(" @@ ")"`
	ExprAggregatorFuction *ExpressionAggregatorFuction `| (?! Ident "(" SpaceAggregatorCondition) @@`
	MetricQuery           *MetricQuery                 `| @@`
	Number                *float64                     `| @(Ident | Float)`
}

func (expr *ExprValue) GetQueries() []string {
	strs := []string{}
	if expr.Subexpression != nil {
		m := expr.Subexpression.GetQueries()
		for _, v := range m {
			strs = append(strs, v)
		}
		return strs
	}

	if expr.MetricQuery != nil {
		strs = append(strs, expr.MetricQuery.String())
		return strs
	}

	return []string{}
}

type Factor struct {
	// Negative is set when the factor starts with a minus, as in "-1 * x" and
	// "-diff(x)".
	Negative bool       `@"-"?`
	Base     *ExprValue `@@`
}

func (f *Factor) GetQueries() []string {
	return f.Base.GetQueries()
}

type OpFactor struct {
	Operator Operator `@("*" | "/")`
	Factor   *Factor  `@@`
}

type Term struct {
	Left  *Factor     `@@`
	Right []*OpFactor `@@*`
}

func (t *Term) GetQueries() []string {
	queries := t.Left.GetQueries()

	for _, v := range t.Right {
		queries = append(queries, v.Factor.GetQueries()...)
	}

	return queries
}

type OpTerm struct {
	Operator Operator `@("+" | "-")`
	Term     *Term    `@@`
}

type MetricExpression struct {
	Pos lexer.Position

	GroupedExpression *GroupedExpression `parser:"@@"`
}

type ExpressionAggregatorFuction struct {
	Pos lexer.Position

	Name string `parser:"@Ident '('"`
	// Body is the first argument, nil for a call with no arguments. Every later
	// argument needs a Body before it, so "fn(,1)" is not a call.
	Body *GroupedExpression `parser:"( @@"`
	// Args are the literal arguments right after Body. The first argument that
	// is not a literal ends them.
	Args []*Value `parser:"( ',' (?! Ident '=') (?= (Ident | String | Float | Int | FilterIdent) (',' | ')')) @@ )*"`
	// More are the positional arguments from the first one that is not a
	// literal, such as the second query of max(a{*}, b{*}), in order.
	More []*FunctionArg `parser:"( ',' (?! Ident '=') @@ )*"`
	// KwArgs are the keyword arguments, such as direction='both', which follow the positional arguments.
	KwArgs []*KeywordArg `parser:"( ',' @@ )* )? ')'"`
}

// FunctionArg is a positional argument of an ExpressionAggregatorFuction after
// its literal ones. Exactly one field is set.
type FunctionArg struct {
	Pos lexer.Position

	// Group is a group clause such as { host, env } or { * }.
	Group *GroupClause `parser:"@@"`
	// Value is a literal, such as 'p99' or 0.
	Value *Value `parser:"| (?= (Ident | String | Float | Int | FilterIdent) (',' | ')')) @@"`
	// Expr is an expression, such as sum:m{*} or abs(a - b).
	Expr *GroupedExpression `parser:"| @@"`
}

// GroupClause is the "{ host, env }" that names the tags a function groups by.
// A "*" key means every tag.
type GroupClause struct {
	Pos lexer.Position

	Keys []string `parser:"'{' ( @(Ident | MixAnd | MixOr | MixNot | MixIn | '*') ( ',' @(Ident | MixAnd | MixOr | MixNot | MixIn | '*') )* )? '}'"`
}

func (g *GroupClause) String() string {
	return "{" + strings.Join(g.Keys, ",") + "}"
}

func (a *FunctionArg) String() string {
	switch {
	case a.Group != nil:
		return a.Group.String()
	case a.Value != nil:
		return a.Value.String()
	}
	return a.Expr.String()
}

type GroupedExpression struct {
	Pos lexer.Position

	Left  *Term     `@@`
	Right []*OpTerm `@@*`
}

func (me *MetricExpression) GetQueries() map[string]string {
	queries := me.GroupedExpression.Left.GetQueries()

	for _, v := range me.GroupedExpression.Right {
		rightQueries := v.Term.GetQueries()

		queries = append(queries, rightQueries...)
	}

	queryMap := make(map[string]string)
	for key, value := range queries {
		queryMap[toCharStr(key+1)] = value
	}
	return queryMap
}

func toCharStr(i int) string {
	const abc = "abcdefghijklmnopqrstuvwxyz"
	return abc[i-1 : i]
}

// NewMetricExpressionParser returns a Parser which is capable of interpretting
// a metric expression.
func NewMetricExpressionParser() *MetricExpressionParser {
	mep := &MetricExpressionParser{
		parser: participle.MustBuild[MetricExpression](
			participle.Lexer(lex),
		),
	}

	return mep
}

// Display

func (o Operator) String() string {
	switch o {
	case OpMul:
		return "*"
	case OpDiv:
		return "/"
	case OpSub:
		return "-"
	case OpAdd:
		return "+"
	}
	panic("unsupported operator")
}

func (expr *ExprValue) String() string {
	if expr.Number != nil {
		return formatFloatNoExp(*expr.Number)
	}
	if expr.MetricQuery != nil {
		return expr.MetricQuery.String()
	}
	if expr.ExprAggregatorFuction != nil {
		return expr.ExprAggregatorFuction.String()
	}
	return "(" + expr.Subexpression.String() + ")"
}

func (f *Factor) String() string {
	if f.Negative {
		return "-" + f.Base.String()
	}
	return f.Base.String()
}

func (o *OpFactor) String() string {
	return fmt.Sprintf("%s %s", o.Operator, o.Factor)
}

func (t *Term) String() string {
	out := []string{t.Left.String()}
	for _, r := range t.Right {
		out = append(out, r.String())
	}
	return strings.Join(out, " ")
}

func (o *OpTerm) String() string {
	return fmt.Sprintf("%s %s", o.Operator, o.Term)
}

func (me *MetricExpression) String() string {
	return me.GroupedExpression.String()
}

func (me *ExpressionAggregatorFuction) String() string {
	parts := []string{}
	if me.Body != nil {
		parts = append(parts, me.Body.String())
	}
	for _, v := range me.Args {
		parts = append(parts, v.String())
	}
	for _, a := range me.More {
		parts = append(parts, a.String())
	}
	for _, kw := range me.KwArgs {
		parts = append(parts, kw.String())
	}
	return fmt.Sprintf("%s(%s)", me.Name, strings.Join(parts, ", "))
}

func (ge *GroupedExpression) String() string {
	out := []string{ge.Left.String()}
	for _, r := range ge.Right {
		out = append(out, r.String())
	}
	return strings.Join(out, " ")
}

// MetricExpressionParser is parser returned when calling NewMetricExpressionParser.
type MetricExpressionParser struct {
	parser *participle.Parser[MetricExpression]
}

// Parse sanitizes the query string and returns the AST and any error.
func (mep *MetricExpressionParser) Parse(expr string) (*MetricExpression, error) {
	// checked on the raw input: normalizing a line break would change the literal
	if err := refuseQuotedLineBreak(expr); err != nil {
		return nil, err
	}
	// a line break separates tokens, as a space does
	sanitized := strings.ReplaceAll(expr, "\n", " ")
	// return the raw parsed outpu
	return parseKeywordSafe(mep.parser, sanitized)
}

// MetricExpressionFormula breaks down a query into its formulaic parts
type MetricExpressionFormula struct {
	Expressions map[string]string
	Formula     string
}

func NewMetricExpressionFormula(expr *MetricExpression) *MetricExpressionFormula {
	exprFormula := &MetricExpressionFormula{
		Expressions: map[string]string{},
		Formula:     "",
	}

	exprFormula.Expressions = expr.GetQueries()

	formula := expr.String()

	for key, value := range exprFormula.Expressions {
		formula = strings.ReplaceAll(formula, value, key)
	}

	exprFormula.Formula = formula
	return exprFormula
}

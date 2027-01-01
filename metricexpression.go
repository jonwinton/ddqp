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

// GetQueries returns the metric queries in the value, in order, including
// those inside function arguments.
func (expr *ExprValue) GetQueries() []string {
	return collectQueries(expr.render)
}

type Factor struct {
	// Negative is set when the factor starts with a minus, as in "-1 * x" and
	// "-diff(x)".
	Negative bool       `@"-"?`
	Base     *ExprValue `@@`
}

func (f *Factor) GetQueries() []string {
	return collectQueries(f.render)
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
	return collectQueries(t.render)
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
	Args []*Value `parser:"( ',' (?! Ident '=') (?= (Ident | String | Float | Int | FilterIdent | '*') (',' | ')')) @@ )*"`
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
	Value *Value `parser:"| (?= (Ident | String | Float | Int | FilterIdent | '*') (',' | ')')) @@"`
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
	return a.render((*MetricQuery).String)
}

func (a *FunctionArg) render(name queryNamer) string {
	switch {
	case a.Group != nil:
		return a.Group.String()
	case a.Value != nil:
		return a.Value.String()
	}
	return a.Expr.render(name)
}

type GroupedExpression struct {
	Pos lexer.Position

	Left  *Term     `@@`
	Right []*OpTerm `@@*`
}

// GetQueries returns the metric queries in the expression by formula key, as
// NewMetricExpressionFormula names them.
func (me *MetricExpression) GetQueries() map[string]string {
	return NewMetricExpressionFormula(me).Expressions
}

// queryNamer renders a metric query inside an expression: as its own text for
// String, or as its key for a formula.
type queryNamer func(*MetricQuery) string

// collectQueries renders a node and returns the text of every metric query it
// met, in order.
func collectQueries(render func(queryNamer) string) []string {
	queries := []string{}
	render(func(q *MetricQuery) string {
		queries = append(queries, q.String())
		return ""
	})
	return queries
}

// formulaKey returns the i-th key, counting from 0: a to z, then aa, ab and on,
// as spreadsheet columns do.
func formulaKey(i int) string {
	key := ""
	for i++; i > 0; i = (i - 1) / 26 {
		key = string(rune('a'+(i-1)%26)) + key
	}
	return key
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

// Each String below renders through render, which NewMetricExpressionFormula
// also uses to put query keys in place of the queries.

func (expr *ExprValue) String() string {
	return expr.render((*MetricQuery).String)
}

func (expr *ExprValue) render(name queryNamer) string {
	switch {
	case expr.Number != nil:
		return formatFloatNoExp(*expr.Number)
	case expr.MetricQuery != nil:
		return name(expr.MetricQuery)
	case expr.ExprAggregatorFuction != nil:
		return expr.ExprAggregatorFuction.render(name)
	}
	return "(" + expr.Subexpression.GroupedExpression.render(name) + ")"
}

func (f *Factor) String() string {
	return f.render((*MetricQuery).String)
}

func (f *Factor) render(name queryNamer) string {
	if f.Negative {
		return "-" + f.Base.render(name)
	}
	return f.Base.render(name)
}

func (o *OpFactor) String() string {
	return fmt.Sprintf("%s %s", o.Operator, o.Factor)
}

func (t *Term) String() string {
	return t.render((*MetricQuery).String)
}

func (t *Term) render(name queryNamer) string {
	out := []string{t.Left.render(name)}
	for _, r := range t.Right {
		out = append(out, r.Operator.String(), r.Factor.render(name))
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
	return me.render((*MetricQuery).String)
}

func (me *ExpressionAggregatorFuction) render(name queryNamer) string {
	parts := []string{}
	if me.Body != nil {
		parts = append(parts, me.Body.render(name))
	}
	for _, v := range me.Args {
		parts = append(parts, v.String())
	}
	for _, a := range me.More {
		parts = append(parts, a.render(name))
	}
	for _, kw := range me.KwArgs {
		parts = append(parts, kw.String())
	}
	return fmt.Sprintf("%s(%s)", me.Name, strings.Join(parts, ", "))
}

func (ge *GroupedExpression) String() string {
	return ge.render((*MetricQuery).String)
}

func (ge *GroupedExpression) render(name queryNamer) string {
	out := []string{ge.Left.render(name)}
	for _, r := range ge.Right {
		out = append(out, r.Operator.String(), r.Term.render(name))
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

// NewMetricExpressionFormula gives each metric query in expr, including those
// inside function arguments, a key (a to z, then aa, ab and on) in the order
// the queries appear, and writes the formula with the keys in their place. A
// query that appears twice gets two keys.
func NewMetricExpressionFormula(expr *MetricExpression) *MetricExpressionFormula {
	expressions := map[string]string{}
	formula := expr.GroupedExpression.render(func(q *MetricQuery) string {
		key := formulaKey(len(expressions))
		expressions[key] = q.String()
		return key
	})
	return &MetricExpressionFormula{Expressions: expressions, Formula: formula}
}

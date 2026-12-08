package ddqp

import (
	"testing"

	"github.com/alecthomas/participle/v2"
	"github.com/alecthomas/repr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newMetricExpressionParser() *participle.Parser[MetricExpression] {
	return participle.MustBuild[MetricExpression](
		participle.Lexer(lex),
		participle.Unquote("String"),
	)
}

func Test_MetricExpressionCanParse(t *testing.T) {
	parser := newMetricExpressionParser()

	tests := []struct {
		name     string
		query    string
		wantErr  bool
		printAST bool // For debugging, can opt in to print AST
	}{
		{
			name:     "addition",
			query:    "sum:metric.name{foo:bar} + sum:metric.name_two{foo:bar}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "tag values with colons",
			query:    "sum:app.requests{url:https://example.com/a} / sum:app.requests{step:job::retry}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "bare tags",
			query:    "sum:app.errors{!c} / sum:app.requests{c}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "function with keyword arguments",
			query:    "anomalies(avg:app.requests{*}, basic, 2, direction=both, interval=60) / sum:app.requests{*}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "metric names and tag values starting with rem",
			query:    "sum:remote.cpu{method:removeitem} / sum:remote.memory{*}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "subtraction",
			query:    "sum:metric.name{foo:bar} - sum:metric.name_two{foo:bar} - 0.1",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "multiplication",
			query:    "sum:metric.name{foo:bar} * sum:metric.name_two{foo:bar}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "division",
			query:    "sum:metric.name{foo:bar} / sum:metric.name_two{foo:bar}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "parens",
			query:    "(sum:metric.name{foo:bar} - sum:metric.name_two{foo:bar}) / sum:metric.name_two{foo:bar}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "filters with slashes",
			query:    "sum:metric.name{foo:bar/hello} / sum:metric.name_two{foo:bar}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "parens division with int multiplication",
			query:    "(sum:metric.name{foo:bar/hello} / sum:metric.name_two{baz:bang}) / 100",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "complex expression with multiple operators",
			query:    "sum:metric.name{foo:bar} * sum:metric.name_two{foo:bar} + sum:metric.name_three{foo:bar} - 50",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "nested parentheses",
			query:    "(sum:metric.name{foo:bar} - (sum:metric.name_two{foo:bar} * 2)) / 10",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "complex filters in expression",
			query:    "sum:metric.name{env:prod AND service:api} - sum:metric.name{env:staging AND service:api}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "multiple arithmetic operations with constants",
			query:    "sum:metric.name{*} * 2",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "expression with grouping in metrics",
			query:    "sum:metric.name{foo:bar} / sum:metric.name_two{foo:bar}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "expression with numeric values in filters",
			query:    "sum:metric.name{code:200} / sum:metric.name_two{code:200}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "math expression in the metric query",
			query:    "sum:metric.name{foo:bar} * 100",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "multiple math expressions in the metric query",
			query:    "max:metric.name{foo:bar} * 1000 * 1000 * 10",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "multiple math expressions in the metric query with grouping and other math expressions",
			query:    "max:metric.name{foo:bar} / (1000 * 1000) + (10 - 10)",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "multiple queries with math expressions in the metric query with grouping and other math expressions",
			query:    "(max:metric.name{foo:bar} / (1000 * 1000) + (10 - 10)) + (sum:metric.name{foo:bar} * 1000)",
			wantErr:  false,
			printAST: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ast, err := parser.ParseString("", tt.query)
			if (err != nil) != tt.wantErr {
				require.NoError(t, err)
			}

			if tt.printAST {
				repr.Println(ast)
			}

			// Assert equal stingification
			assert.Equal(t, tt.query, ast.String())
		})
	}
}

func Test_MetricExpressionFormula(t *testing.T) {
	parser := newMetricExpressionParser()

	tests := []struct {
		name             string
		query            string
		formula          string // Expected formula or empty if we don't care about exact mapping
		expressions      map[string]string
		wantErr          bool
		printAST         bool // For debugging, can opt in to print AST
		skipFormulaCheck bool // Skip formula assertion for cases where map ordering matters
	}{
		{
			name:    "addition formula",
			query:   "sum:metric.name{foo:bar} + sum:metric.name_two{foo:bar, baz:bang}",
			formula: "a + b",
			expressions: map[string]string{
				"a": "sum:metric.name{foo:bar}",
				"b": "sum:metric.name_two{foo:bar, baz:bang}",
			},
			wantErr:  false,
			printAST: false,
		},
		{
			name:    "addition and division formula",
			query:   "(sum:metric.name{foo:bar} + sum:metric.name_two{foo:bar}) / sum:metric.name_three{*}",
			formula: "(a + b) / c",
			expressions: map[string]string{
				"a": "sum:metric.name{foo:bar}",
				"b": "sum:metric.name_two{foo:bar}",
				"c": "sum:metric.name_three{*}",
			},
			wantErr:          false,
			printAST:         false,
			skipFormulaCheck: true,
		},
		{
			name:    "calculate percent",
			query:   "(sum:metric.name{foo:bar} / sum:metric.name_two{foo:bar}) * 100",
			formula: "(a / b) * 100",
			expressions: map[string]string{
				"a": "sum:metric.name{foo:bar}",
				"b": "sum:metric.name_two{foo:bar}",
			},
			wantErr:          false,
			printAST:         true,
			skipFormulaCheck: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ast, err := parser.ParseString("", tt.query)
			if (err != nil) != tt.wantErr {
				require.NoError(t, err)
			}

			expr := NewMetricExpressionFormula(ast)
			if !tt.skipFormulaCheck {
				assert.Equal(t, tt.formula, expr.Formula)
			}
			// For expressions, we should check content equality as the key assignment could vary
			expressionsEqual := true
			if len(expr.Expressions) != len(tt.expressions) {
				expressionsEqual = false
			} else {
				// Check if all expected expressions exist in result
				for _, expectedVal := range tt.expressions {
					found := false
					for _, actualVal := range expr.Expressions {
						if expectedVal == actualVal {
							found = true
							break
						}
					}
					if !found {
						expressionsEqual = false
						break
					}
				}
			}
			if !expressionsEqual {
				t.Logf("Expected expressions: %v\nActual expressions: %v", tt.expressions, expr.Expressions)
			}
			assert.True(t, expressionsEqual, "Expressions maps should contain the same values (might have different keys)")
		})
	}
}

func Test_MetricExpression_OperatorGluedToOperand(t *testing.T) {
	parser := NewMetricExpressionParser()

	tests := []struct {
		name  string
		query string
		want  string
	}{
		{
			name:  "multiply by a number after a group",
			query: "(sum:app.errors{*} / sum:app.requests{*}) *100",
			want:  "(sum:app.errors{*} / sum:app.requests{*}) * 100",
		},
		{
			name:  "multiply by a number with no space after a group",
			query: "(sum:app.errors{*} / sum:app.requests{*})*100",
			want:  "(sum:app.errors{*} / sum:app.requests{*}) * 100",
		},
		{
			name:  "add a number after a group",
			query: "(sum:app.errors{*}) +1",
			want:  "(sum:app.errors{*}) + 1",
		},
		{
			name:  "subtract a number after a group",
			query: "(sum:app.errors{*}) -1",
			want:  "(sum:app.errors{*}) - 1",
		},
		{
			name:  "divide by a query after a group",
			query: "(sum:app.errors{*})/sum:app.requests{*}",
			want:  "(sum:app.errors{*}) / sum:app.requests{*}",
		},
		{
			name:  "divide by a query after a filter",
			query: "sum:app.errors{*}/sum:app.requests{*}",
			want:  "sum:app.errors{*} / sum:app.requests{*}",
		},
		{
			name:  "operator after a function call",
			query: "sum:app.errors{*}.as_count()/sum:app.requests{*}.as_count()",
			want:  "sum:app.errors{*}.as_count() / sum:app.requests{*}.as_count()",
		},
		{
			name:  "subtract a query after a group",
			query: "(sum:app.errors{*})-sum:app.requests{*}",
			want:  "(sum:app.errors{*}) - sum:app.requests{*}",
		},
		{
			name:  "add a leading-dot decimal after a group",
			query: "(sum:app.requests{*})+.5",
			want:  "(sum:app.requests{*}) + 0.5",
		},
		{
			name:  "add a spaced leading-dot decimal after a group",
			query: "(sum:app.requests{*}) + .5",
			want:  "(sum:app.requests{*}) + 0.5",
		},
		{
			name:  "operator after nested groups",
			query: "((sum:app.errors{*}))*2",
			want:  "((sum:app.errors{*})) * 2",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ast, err := parser.Parse(tt.query)
			require.NoError(t, err)
			assert.Equal(t, tt.want, ast.String())
		})
	}
}

func Test_MetricExpression_CountCondition(t *testing.T) {
	parser := NewMetricExpressionParser()

	tests := []struct {
		name  string
		query string
		want  string
	}{
		{
			name:  "condition as the numerator",
			query: "count(v: v<5):app.latency{*} / count:app.latency{*}",
			want:  "count(v: v<5):app.latency{*} / count:app.latency{*}",
		},
		{
			name:  "condition as the denominator",
			query: "count:app.latency{*} / count(v: v>=1.5):app.latency{*}",
			want:  "count:app.latency{*} / count(v: v>=1.5):app.latency{*}",
		},
		{
			name:  "condition without spaces",
			query: "count(v:v<5):app.latency{*} / count:app.latency{*}",
			want:  "count(v:v<5):app.latency{*} / count:app.latency{*}",
		},
		{
			name:  "condition inside a group",
			query: "(count(v: v<5):app.latency{env:prod}) * 100",
			want:  "(count(v: v<5):app.latency{env:prod}) * 100",
		},
		{
			name:  "condition inside an expression function",
			query: "default_zero(count(v: v<5):app.latency{*}) / count:app.latency{*}",
			want:  "default_zero(count(v: v<5):app.latency{*}) / count:app.latency{*}",
		},
		{
			name:  "aggregator function still takes an expression body",
			query: "default_zero(sum:app.a{*}) / count:app.latency{*}",
			want:  "default_zero(sum:app.a{*}) / count:app.latency{*}",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ast, err := parser.Parse(tt.query)
			require.NoError(t, err)
			assert.Equal(t, tt.want, ast.String())
		})
	}
}

func Test_MetricExpression_KeywordArgs(t *testing.T) {
	parser := NewMetricExpressionParser()

	query := "default_zero(anomalies(avg:app.requests{*}, 'basic', 2, direction='both') + sum:app.errors{*}, 0, window=5)"
	ast, err := parser.Parse(query)
	require.NoError(t, err)
	assert.Equal(t, query, ast.String())

	fn := ast.GroupedExpression.Left.Left.Base.ExprAggregatorFuction
	require.NotNil(t, fn)
	require.Len(t, fn.Args, 1)
	require.Len(t, fn.KwArgs, 1)
	assert.Equal(t, "window", fn.KwArgs[0].Name)
	assert.Equal(t, "5", fn.KwArgs[0].Value.String())
}

func Test_MetricExpression_LineBreakIsASpace(t *testing.T) {
	parser := NewMetricExpressionParser()

	tests := []struct {
		name  string
		query string
		want  string
	}{
		{
			name:  "after an operator",
			query: "100 *\nsum:app.errors{*}.as_count() /\nsum:app.requests{*}.as_count()",
			want:  "100 * sum:app.errors{*}.as_count() / sum:app.requests{*}.as_count()",
		},
		{
			name:  "before an operator and in a group",
			query: "(sum:app.errors{*}\n  / sum:app.requests{*})\n* 100",
			want:  "(sum:app.errors{*} / sum:app.requests{*}) * 100",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ast, err := parser.Parse(tt.query)
			require.NoError(t, err)
			assert.Equal(t, tt.want, ast.String())
		})
	}

	t.Run("the other parsers", func(t *testing.T) {
		query := "sum:app.errors{env:a\n AND k:b}.as_count()"
		want := "sum:app.errors{env:a AND k:b}.as_count()"

		mq, err := NewMetricQueryParser().Parse(query)
		require.NoError(t, err)
		assert.Equal(t, want, mq.String())

		gq, err := NewGenericParser().Parse(query)
		require.NoError(t, err)
		assert.Equal(t, want, gq.String())

		mm, err := NewMetricMonitorParser().Parse("avg(last_5m):" + query + "\n> 1")
		require.NoError(t, err)
		assert.Equal(t, "avg(last_5m):"+want+" > 1", mm.String())
	})
}

func Test_MetricExpression_NumberGluedToOperator(t *testing.T) {
	parser := NewMetricExpressionParser()

	tests := []struct {
		name  string
		query string
		want  string
	}{
		{
			name:  "two factors after a query",
			query: "sum:app.errors{*}*1000*1000",
			want:  "sum:app.errors{*} * 1000 * 1000",
		},
		{
			name:  "two factors after a group",
			query: "(sum:app.errors{*} by {host})*1000*1000",
			want:  "(sum:app.errors{*} by {host}) * 1000 * 1000",
		},
		{
			name:  "divisor and decimal",
			query: "sum:app.errors{*}*60/1.5",
			want:  "sum:app.errors{*} * 60 / 1.5",
		},
		{
			name:  "number glued to a query",
			query: "2*sum:app.errors{*}",
			want:  "2 * sum:app.errors{*}",
		},
		{
			name:  "number then a group",
			query: "1000*(sum:app.errors{*} + sum:app.requests{*})",
			want:  "1000 * (sum:app.errors{*} + sum:app.requests{*})",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ast, err := parser.Parse(tt.query)
			require.NoError(t, err)
			assert.Equal(t, tt.want, ast.String())
		})
	}
}

// A literal function argument that holds a "/" or a "*" is one word, not
// arithmetic, so it parses the same in the query and the expression parsers.
func Test_MetricExpression_LiteralArgumentKeepsOperatorChars(t *testing.T) {
	queries := []string{
		"fn(sum:app.errors{*}, 1/path)",
		"fn(sum:app.errors{*}, 1/2)",
		"fn(sum:app.errors{*}, 2*3, 1/path)",
		"fn(sum:app.errors{*}, 1/2, direction='both')",
	}
	for _, query := range queries {
		t.Run(query, func(t *testing.T) {
			mq, err := NewMetricQueryParser().Parse(query)
			require.NoError(t, err)
			assert.Equal(t, query, mq.String())
			require.NotNil(t, mq.AggregatorFuction)
			assert.NotEmpty(t, mq.AggregatorFuction.Args)

			me, err := NewMetricExpressionParser().Parse(query)
			require.NoError(t, err)
			assert.Equal(t, query, me.String())
			// the whole call is one operand, as in the query parser
			assert.Empty(t, me.GroupedExpression.Left.Right)
			assert.Empty(t, me.GroupedExpression.Right)
			fn := me.GroupedExpression.Left.Left.Base.ExprAggregatorFuction
			require.NotNil(t, fn)
			assert.NotEmpty(t, fn.Args)
			assert.Empty(t, fn.More)
		})
	}

	t.Run("arithmetic after the first argument still splits", func(t *testing.T) {
		me, err := NewMetricExpressionParser().Parse("fn(sum:app.errors{*}, 0*sum:app.requests{*})")
		require.NoError(t, err)
		assert.Equal(t, "fn(sum:app.errors{*}, 0 * sum:app.requests{*})", me.String())
	})
}

func Test_MetricExpression_UnaryMinus(t *testing.T) {
	parser := NewMetricExpressionParser()

	tests := []struct {
		name  string
		query string
		want  string
	}{
		{
			name:  "minus one times a query",
			query: "-1 * avg:app.errors{*}",
			want:  "-1 * avg:app.errors{*}",
		},
		{
			name:  "minus a function call",
			query: "-diff(sum:app.errors{*})",
			want:  "-diff(sum:app.errors{*})",
		},
		{
			name:  "inside a call",
			query: "clamp_min(-1 * avg:app.errors{*}, 0)",
			want:  "clamp_min(-1 * avg:app.errors{*}, 0)",
		},
		{
			name:  "inside a group and after an operator",
			query: "(sum:app.errors{*} + -0.5 * sum:app.requests{*}) / -avg:app.load{*}",
			want:  "(sum:app.errors{*} + -0.5 * sum:app.requests{*}) / -avg:app.load{*}",
		},
		{
			name:  "binary minus is unchanged",
			query: "sum:app.errors{*} - 1",
			want:  "sum:app.errors{*} - 1",
		},
		{
			name:  "a negative argument stays an argument",
			query: "clamp_min(avg:app.errors{*}, -1)",
			want:  "clamp_min(avg:app.errors{*}, -1)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ast, err := parser.Parse(tt.query)
			require.NoError(t, err)
			assert.Equal(t, tt.want, ast.String())
		})
	}

	t.Run("the sign is on the factor", func(t *testing.T) {
		ast, err := parser.Parse("-1 * avg:app.errors{*}")
		require.NoError(t, err)
		factor := ast.GroupedExpression.Left.Left
		assert.True(t, factor.Negative)
		require.NotNil(t, factor.Base.Number)
		assert.Equal(t, 1.0, *factor.Base.Number)
	})
}

func Test_MetricExpression_ExpressionArguments(t *testing.T) {
	parser := NewMetricExpressionParser()

	tests := []struct {
		name  string
		query string
		want  string
	}{
		{
			name:  "two queries",
			query: "max(max:app.a{*}, max:app.b{*}) / 60000",
			want:  "max(max:app.a{*}, max:app.b{*}) / 60000",
		},
		{
			name:  "wrapped queries",
			query: "max(abs(sum:app.a{*} - sum:app.b{*}), abs(sum:app.a{*} - sum:app.c{*}))",
			want:  "max(abs(sum:app.a{*} - sum:app.b{*}), abs(sum:app.a{*} - sum:app.c{*}))",
		},
		{
			name:  "expressions then a literal",
			query: "maximum(max:app.a{*}, 0 * sum:app.b{*}, 'fmax')",
			want:  "maximum(max:app.a{*}, 0 * sum:app.b{*}, 'fmax')",
		},
		{
			name:  "group by clause",
			query: "count(cutoff_min(max:app.a{*} by {pod}, 3), { pod })",
			want:  "count(cutoff_min(max:app.a{*} by {pod}, 3), {pod})",
		},
		{
			name:  "literals then a group",
			query: "percentile(max:app.a{*} by {pod}, 'p99', { pod, env })",
			want:  "percentile(max:app.a{*} by {pod}, 'p99', {pod,env})",
		},
		{
			name:  "star group",
			query: "percentile(max:app.a{*}, 'p99', { * })",
			want:  "percentile(max:app.a{*}, 'p99', {*})",
		},
		{
			name:  "arithmetic body and a group",
			query: "sum(max:app.a{*} by {n} * max:app.b{*} by {n} / sum:app.c{*} by {n}, { n })",
			want:  "sum(max:app.a{*} by {n} * max:app.b{*} by {n} / sum:app.c{*} by {n}, {n})",
		},
		{
			name:  "nested calls as arguments",
			query: "if_else(is_greater(count:app.a{*}, 0), default_zero(count:app.a{*}), cutoff_min(count:app.a{*}, 1))",
			want:  "if_else(is_greater(count:app.a{*}, 0), default_zero(count:app.a{*}), cutoff_min(count:app.a{*}, 1))",
		},
		{
			name:  "expressions then a keyword argument",
			query: "f(sum:app.a{*}, sum:app.b{*}, mode='x')",
			want:  "f(sum:app.a{*}, sum:app.b{*}, mode='x')",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ast, err := parser.Parse(tt.query)
			require.NoError(t, err)
			assert.Equal(t, tt.want, ast.String())

			again, err := parser.Parse(ast.String())
			require.NoError(t, err)
			assert.Equal(t, ast.String(), again.String())
		})
	}

	t.Run("argument shapes", func(t *testing.T) {
		ast, err := parser.Parse("f(sum:app.a{*}, 1, sum:app.b{*}, 'x', { k })")
		require.NoError(t, err)
		call := ast.GroupedExpression.Left.Left.Base.ExprAggregatorFuction
		require.NotNil(t, call)
		require.Len(t, call.Args, 1)
		require.Len(t, call.More, 3)
		assert.NotNil(t, call.More[0].Expr)
		assert.NotNil(t, call.More[1].Value)
		assert.NotNil(t, call.More[2].Group)
		assert.Equal(t, []string{"k"}, call.More[2].Group.Keys)
	})

	t.Run("literal arguments keep their shape", func(t *testing.T) {
		ast, err := parser.Parse("moving_rollup(sum:app.a{*}, 300, 'sum')")
		require.NoError(t, err)
		call := ast.GroupedExpression.Left.Left.Base.ExprAggregatorFuction
		require.Len(t, call.Args, 2)
		assert.Empty(t, call.More)
	})

	t.Run("unclosed group is an error", func(t *testing.T) {
		_, err := parser.Parse("count(sum:app.a{*}, { pod )")
		require.Error(t, err)
	})
}

func Test_MetricExpression_EmptyArguments(t *testing.T) {
	parser := NewMetricExpressionParser()

	ast, err := parser.Parse("(time() - max:app.a{*}) / 60")
	require.NoError(t, err)
	assert.Equal(t, "(time() - max:app.a{*}) / 60", ast.String())

	call := ast.GroupedExpression.Left.Left.Base.Subexpression.GroupedExpression.Left.Left.Base.ExprAggregatorFuction
	require.NotNil(t, call)
	assert.Equal(t, "time", call.Name)
	assert.Nil(t, call.Body)

	_, err = parser.Parse("max(sum:app.a{*}")
	require.Error(t, err)

	// An argument after a missing first argument is not a call.
	for _, q := range []string{"fn(,1)", "fn(, a{*})", "fn(,)", "fn(,'p99')", "fn(,x='1')"} {
		_, err = parser.Parse(q)
		require.Error(t, err, q)
	}
	ast, err = parser.Parse("fn(a{*}, 1)")
	require.NoError(t, err)
	assert.Equal(t, "fn(a{*}, 1)", ast.String())
}

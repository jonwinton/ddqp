package ddqp

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/participle/v2/lexer"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Test_Filter_DeepNestingLexesInLinearTime checks that tracking open
// parentheses costs constant time per token, so a filter with very many
// unclosed "(" is rejected quickly instead of taking quadratic time.
func Test_Filter_DeepNestingLexesInLinearTime(t *testing.T) {
	query := "sum:app.requests{" + strings.Repeat("(", 200000)
	start := time.Now()
	_, err := NewMetricQueryParser().Parse(query)
	require.Error(t, err)
	assert.Less(t, time.Since(start), 5*time.Second)
}

// shapeCase is one filter body, such as "k:v, !x:y", that every parser must
// accept. wantPrinted is the filter as String() prints it, and wantAST is the
// parsed filter with every position left zero.
type shapeCase struct {
	name        string
	filter      string
	wantPrinted string
	wantAST     *MetricFilter
}

var positionType = reflect.TypeOf(lexer.Position{})

// zeroPositions clears every lexer.Position under v so that two ASTs compare
// equal when they differ only in where their tokens were found.
func zeroPositions(v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			zeroPositions(v.Elem())
		}
	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			zeroPositions(v.Index(i))
		}
	case reflect.Struct:
		if v.Type() == positionType {
			v.Set(reflect.Zero(v.Type()))
			return
		}
		for i := 0; i < v.NumField(); i++ {
			zeroPositions(v.Field(i))
		}
	}
}

func withoutPositions[T any](ast *T) *T {
	zeroPositions(reflect.ValueOf(ast))
	return ast
}

func strVal(s string) *FilterValue {
	return &FilterValue{SimpleValue: &Value{Identifier: &s}}
}

func simpleParam(negative bool, key string, sep FilterSeparator, value *FilterValue) *Param {
	return &Param{SimpleFilter: &SimpleFilter{
		Negative:        negative,
		FilterKey:       key,
		FilterSeparator: &sep,
		FilterValue:     value,
	}}
}

func wildVal(s string) *FilterValue {
	return &FilterValue{SimpleValue: &Value{Wildcard: &s}}
}

func ptr[T any](v T) *T { return &v }

func commaParam() *Param {
	return &Param{Separator: &FilterValueSeparator{Comma: true}}
}

func andParam() *Param {
	return &Param{Separator: &FilterValueSeparator{And: true}}
}

// filterOf pulls the filter of the first metric query out of a parsed query.
func filterOf(mq *MetricQuery) *MetricFilter {
	return mq.Query.Filters
}

// assertFilterShapes runs every case through the MetricQuery, MetricExpression
// and MetricMonitor parsers. Each must produce wantAST, print wantPrinted, and
// print text that parses back to the same AST.
func assertFilterShapes(t *testing.T, cases []shapeCase) {
	t.Helper()

	queryParser := NewMetricQueryParser()
	exprParser := NewMetricExpressionParser()
	monitorParser := NewMetricMonitorParser()

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			query := "sum:app.requests{" + tc.filter + "}"

			t.Run("MetricQuery", func(t *testing.T) {
				ast, err := queryParser.Parse(query)
				require.NoError(t, err)
				assert.Equal(t, tc.wantAST, withoutPositions(filterOf(ast)))
				assert.Equal(t, tc.wantPrinted, ast.Query.Filters.String())

				again, err := queryParser.Parse(ast.String())
				require.NoError(t, err)
				assert.Equal(t, withoutPositions(ast), withoutPositions(again))
			})

			t.Run("MetricExpression", func(t *testing.T) {
				expr := query + " / sum:app.requests{*}"
				ast, err := exprParser.Parse(expr)
				require.NoError(t, err)
				mq := ast.GroupedExpression.Left.Left.Base.MetricQuery
				require.NotNil(t, mq)
				assert.Equal(t, tc.wantAST, withoutPositions(filterOf(mq)))

				again, err := exprParser.Parse(ast.String())
				require.NoError(t, err)
				assert.Equal(t, withoutPositions(ast), withoutPositions(again))
			})

			t.Run("MetricMonitor", func(t *testing.T) {
				ast, err := monitorParser.Parse("avg(last_5m):" + query + " > 1")
				require.NoError(t, err)
				assert.Equal(t, tc.wantAST, withoutPositions(filterOf(ast.MetricQuery)))

				again, err := monitorParser.Parse(ast.String())
				require.NoError(t, err)
				assert.Equal(t, withoutPositions(ast), withoutPositions(again))
			})
		})
	}
}

func Test_Filter_EmptyValue(t *testing.T) {
	colon := FilterSeparator{Colon: true}
	empty := func(negative bool, key string) *Param {
		return simpleParam(negative, key, colon, nil)
	}

	assertFilterShapes(t, []shapeCase{
		{
			name:        "empty value",
			filter:      "k:",
			wantPrinted: "k:",
			wantAST:     &MetricFilter{Left: empty(false, "k")},
		},
		{
			name:        "negated empty value",
			filter:      "!k:",
			wantPrinted: "!k:",
			wantAST:     &MetricFilter{Left: empty(true, "k")},
		},
		{
			name:        "empty values followed by a space, a comma and a brace",
			filter:      "env:prod, !k: , !x:",
			wantPrinted: "env:prod, !k:, !x:",
			wantAST: &MetricFilter{
				Left: simpleParam(false, "env", colon, strVal("prod")),
				Parameters: []*Param{
					commaParam(), empty(true, "k"),
					commaParam(), empty(true, "x"),
				},
			},
		},
		{
			name:        "empty value before a comma",
			filter:      "k:, a:b",
			wantPrinted: "k:, a:b",
			wantAST: &MetricFilter{
				Left:       empty(false, "k"),
				Parameters: []*Param{commaParam(), simpleParam(false, "a", colon, strVal("b"))},
			},
		},
		{
			name:        "empty value before an operator word",
			filter:      "k: and a:b",
			wantPrinted: "k: AND a:b",
			wantAST: &MetricFilter{
				Left:       empty(false, "k"),
				Parameters: []*Param{andParam(), simpleParam(false, "a", colon, strVal("b"))},
			},
		},
		{
			name:        "empty value last in a group",
			filter:      "(a:b AND k:)",
			wantPrinted: "(a:b AND k:)",
			wantAST: &MetricFilter{
				Left: &Param{GroupedFilter: &GroupedFilter{Parameters: []*Param{
					simpleParam(false, "a", colon, strVal("b")), andParam(), empty(false, "k"),
				}}},
			},
		},
		{
			name:        "a bare tag is not an empty value",
			filter:      "k, !x",
			wantPrinted: "k, !x",
			wantAST: &MetricFilter{
				Left:       &Param{BareTag: &BareTag{Key: "k"}},
				Parameters: []*Param{commaParam(), {BareTag: &BareTag{Negative: true, Key: "x"}}},
			},
		},
	})
}

func Test_Filter_EmptyValueIsNotBareTag(t *testing.T) {
	ast, err := NewMetricQueryParser().Parse("sum:app.requests{k:, k}")
	require.NoError(t, err)
	filter := ast.Query.Filters

	require.NotNil(t, filter.Left.SimpleFilter)
	assert.Nil(t, filter.Left.BareTag)
	assert.Equal(t, "k", filter.Left.SimpleFilter.FilterKey)
	assert.True(t, filter.Left.SimpleFilter.FilterValue.IsEmpty())

	require.NotNil(t, filter.Parameters[1].BareTag)
	assert.Nil(t, filter.Parameters[1].SimpleFilter)
}

// Only a colon may be followed by no value. A comparison, IN or NOT with
// nothing after it, an empty list and an empty group are errors, not panics.
func Test_Filter_EmptyOperandIsRejected(t *testing.T) {
	filters := []string{
		"k:>", "k:<", "k:>=", "k:<=", "k:~",
		"k IN", "k NOT IN", "k not in",
		"k in)", "k IN ()", "k NOT IN ()", "k:()", "k:>()", "k:~()", "k not in ( )",
		"(k IN ())", "(k:<)", "(a:b, k:<=)", "(k:~())", "(k IN (()))",
		"a:b AND (k NOT IN ())", "a:b AND (k:>)", "((k:<))",
		"()", "(), a:b", "a:b AND (())",
	}

	queryParser := NewMetricQueryParser()
	exprParser := NewMetricExpressionParser()
	monitorParser := NewMetricMonitorParser()

	for _, filter := range filters {
		t.Run(filter, func(t *testing.T) {
			query := "sum:app.requests{" + filter + "}"

			_, err := queryParser.Parse(query)
			assert.Error(t, err)
			_, err = exprParser.Parse(query + " / sum:app.requests{*}")
			assert.Error(t, err)
			_, err = monitorParser.Parse("avg(last_5m):" + query + " > 1")
			assert.Error(t, err)
		})
	}
}

// A comparison or IN followed by a comma or an operator word takes that word
// as its value, as it did before empty colon values were accepted. These
// filters must keep parsing and print text that parses back.
func Test_Filter_SeparatorValueStillParses(t *testing.T) {
	filters := []string{"k:>, a:b", "k:> OR a:b", "k IN, a:b", "(k:> OR)", "k:~ AND a:b"}

	queryParser := NewMetricQueryParser()
	exprParser := NewMetricExpressionParser()
	monitorParser := NewMetricMonitorParser()

	for _, filter := range filters {
		t.Run(filter, func(t *testing.T) {
			query := "sum:app.requests{" + filter + "}"

			ast, err := queryParser.Parse(query)
			require.NoError(t, err)
			again, err := queryParser.Parse(ast.String())
			require.NoError(t, err)
			assert.Equal(t, withoutPositions(ast), withoutPositions(again))
			_, err = exprParser.Parse(query + " / sum:app.requests{*}")
			require.NoError(t, err)
			_, err = monitorParser.Parse("avg(last_5m):" + query + " > 1")
			require.NoError(t, err)
		})
	}
}

// A lone "-" or "/" and a value that starts with a dot are accepted only right
// after a plain tag separator. After a comparison, in an IN list or after a
// colon inside a value they are still errors.
func Test_Filter_PunctuationValueNeedsTagSeparator(t *testing.T) {
	filters := []string{
		"k:>a:-", "k:~a:/", "k IN (a:-)", "k NOT IN (a:.*)", "k NOT a:/",
		"k:IN (a:-)", "k:IN (a:/)", "k:foo (a:-)",
	}

	queryParser := NewMetricQueryParser()
	exprParser := NewMetricExpressionParser()
	monitorParser := NewMetricMonitorParser()

	for _, filter := range filters {
		t.Run(filter, func(t *testing.T) {
			query := "sum:app.requests{" + filter + "}"

			_, err := queryParser.Parse(query)
			assert.Error(t, err)
			_, err = exprParser.Parse(query + " / sum:app.requests{*}")
			assert.Error(t, err)
			_, err = monitorParser.Parse("avg(last_5m):" + query + " > 1")
			assert.Error(t, err)
		})
	}
}

// A tag that follows AND, NOT, a comma or a grouping parenthesis is still a
// tag, so its lone "-" and "/" values parse and print back unchanged.
func Test_Filter_PunctuationValueAfterOperators(t *testing.T) {
	filters := []string{
		"a:b AND k:-",
		"a:b AND NOT k:.x",
		"a:b, k:-, !z:/",
		"(x:y AND !z:/)",
		"a:b AND (k:- OR !z:.*)",
	}

	queryParser := NewMetricQueryParser()

	for _, filter := range filters {
		t.Run(filter, func(t *testing.T) {
			ast, err := queryParser.Parse("sum:app.requests{" + filter + "}")
			require.NoError(t, err)
			assert.Equal(t, filter, ast.Query.Filters.String())
		})
	}
}

func Test_Filter_PunctuationValues(t *testing.T) {
	colon := FilterSeparator{Colon: true}

	assertFilterShapes(t, []shapeCase{
		{
			name:        "lone dash",
			filter:      "!code:-",
			wantPrinted: "!code:-",
			wantAST:     &MetricFilter{Left: simpleParam(true, "code", colon, wildVal("-"))},
		},
		{
			name:        "lone dash before a comma",
			filter:      "k:-, a:b",
			wantPrinted: "k:-, a:b",
			wantAST: &MetricFilter{
				Left:       simpleParam(false, "k", colon, wildVal("-")),
				Parameters: []*Param{commaParam(), simpleParam(false, "a", colon, strVal("b"))},
			},
		},
		{
			name:        "lone slash",
			filter:      "k:/",
			wantPrinted: "k:/",
			wantAST:     &MetricFilter{Left: simpleParam(false, "k", colon, wildVal("/"))},
		},
		{
			name:        "value starting with a dot and a wildcard",
			filter:      "k:.*",
			wantPrinted: "k:.*",
			wantAST:     &MetricFilter{Left: simpleParam(false, "k", colon, wildVal(".*"))},
		},
		{
			name:        "value starting with a dot and a word",
			filter:      "k:.x",
			wantPrinted: "k:.x",
			wantAST:     &MetricFilter{Left: simpleParam(false, "k", colon, wildVal(".x"))},
		},
		{
			name:        "value starting with a dot and containing dots and a wildcard",
			filter:      "k:.x.y*, !z:.hidden",
			wantPrinted: "k:.x.y*, !z:.hidden",
			wantAST: &MetricFilter{
				Left:       simpleParam(false, "k", colon, wildVal(".x.y*")),
				Parameters: []*Param{commaParam(), simpleParam(true, "z", colon, wildVal(".hidden"))},
			},
		},
		{
			name:        "value starting with a dot and ending in a colon part",
			filter:      "k:.x:y",
			wantPrinted: "k:.x:y",
			wantAST:     &MetricFilter{Left: simpleParam(false, "k", colon, wildVal(".x:y"))},
		},
		{
			name:        "dash value then an operator word",
			filter:      "k:- OR a:b",
			wantPrinted: "k:- OR a:b",
			wantAST: &MetricFilter{
				Left:       simpleParam(false, "k", colon, wildVal("-")),
				Parameters: []*Param{{Separator: &FilterValueSeparator{Or: true}}, simpleParam(false, "a", colon, strVal("b"))},
			},
		},
	})
}

func Test_Filter_KeywordAsValue(t *testing.T) {
	colon := FilterSeparator{Colon: true}

	assertFilterShapes(t, []shapeCase{
		{
			name:        "in as a value",
			filter:      "country:in",
			wantPrinted: "country:in",
			wantAST:     &MetricFilter{Left: simpleParam(false, "country", colon, strVal("in"))},
		},
		{
			name:        "and as a value",
			filter:      "k:and",
			wantPrinted: "k:and",
			wantAST:     &MetricFilter{Left: simpleParam(false, "k", colon, strVal("and"))},
		},
		{
			name:        "not and or as values",
			filter:      "k:not, x:or",
			wantPrinted: "k:not, x:or",
			wantAST: &MetricFilter{
				Left:       simpleParam(false, "k", colon, strVal("not")),
				Parameters: []*Param{commaParam(), simpleParam(false, "x", colon, strVal("or"))},
			},
		},
		{
			name:        "word as a value before an operator word",
			filter:      "country:in AND k:not",
			wantPrinted: "country:in AND k:not",
			wantAST: &MetricFilter{
				Left: simpleParam(false, "country", colon, strVal("in")),
				Parameters: []*Param{
					andParam(), simpleParam(false, "k", colon, strVal("not")),
				},
			},
		},
		{
			name:        "word as a value in an IN list element",
			filter:      "k IN (a:or, b)",
			wantPrinted: "k IN (a:or, b)",
			wantAST: &MetricFilter{
				Left: simpleParam(false, "k", FilterSeparator{In: true}, &FilterValue{ListValue: []*Value{
					{Identifier: ptr("a:or")},
					{Separator: &FilterValueSeparator{Comma: true}},
					{Identifier: ptr("b")},
				}}),
			},
		},
	})
}

func Test_Filter_TemplateVariable(t *testing.T) {
	assertFilterShapes(t, []shapeCase{
		{
			name:        "template variable alone",
			filter:      "$env",
			wantPrinted: "$env",
			wantAST:     &MetricFilter{Left: &Param{BareTag: &BareTag{Key: "$env"}}},
		},
		{
			name:        "template variable with a filter",
			filter:      "$env, !$region, k:v",
			wantPrinted: "$env, !$region, k:v",
			wantAST: &MetricFilter{
				Left: &Param{BareTag: &BareTag{Key: "$env"}},
				Parameters: []*Param{
					commaParam(),
					{BareTag: &BareTag{Negative: true, Key: "$region"}},
					commaParam(), simpleParam(false, "k", FilterSeparator{Colon: true}, strVal("v")),
				},
			},
		},
	})
}

func inList(values ...string) *FilterValue {
	list := []*Value{}
	for i, v := range values {
		if i > 0 {
			list = append(list, &Value{Separator: &FilterValueSeparator{Comma: true}})
		}
		list = append(list, &Value{Identifier: ptr(v)})
	}
	return &FilterValue{ListValue: list}
}

func Test_Filter_InAsInListItem(t *testing.T) {
	assertFilterShapes(t, []shapeCase{
		{
			name:        "lower case in as an item",
			filter:      "c IN (au, gb, in)",
			wantPrinted: "c IN (au, gb, in)",
			wantAST:     &MetricFilter{Left: simpleParam(false, "c", FilterSeparator{In: true}, inList("au", "gb", "in"))},
		},
		{
			name:        "IN as an item of a NOT IN list",
			filter:      "c NOT IN (ad, IN, is)",
			wantPrinted: "c NOT IN (ad, IN, is)",
			wantAST:     &MetricFilter{Left: simpleParam(false, "c", FilterSeparator{NotIn: true}, inList("ad", "IN", "is"))},
		},
		{
			name:        "next filter after the list is not affected",
			filter:      "c IN (in) AND d:e",
			wantPrinted: "c IN (in) AND d:e",
			wantAST: &MetricFilter{
				Left:       simpleParam(false, "c", FilterSeparator{In: true}, inList("in")),
				Parameters: []*Param{andParam(), simpleParam(false, "d", FilterSeparator{Colon: true}, strVal("e"))},
			},
		},
	})
}

func Test_Filter_LeadingDashNegation(t *testing.T) {
	colon := FilterSeparator{Colon: true}
	x := simpleParam(false, "x", colon, strVal("1"))
	notY := simpleParam(true, "y", colon, strVal("2"))

	assertFilterShapes(t, []shapeCase{
		{
			name:        "after a comma",
			filter:      "x:1,-y:2",
			wantPrinted: "x:1, !y:2",
			wantAST:     &MetricFilter{Left: x, Parameters: []*Param{commaParam(), notY}},
		},
		{
			name:        "first in the filter",
			filter:      "-y:2, x:1",
			wantPrinted: "!y:2, x:1",
			wantAST:     &MetricFilter{Left: notY, Parameters: []*Param{commaParam(), x}},
		},
		{
			name:        "after AND and in a group",
			filter:      "x:1 AND (-y:2)",
			wantPrinted: "x:1 AND (!y:2)",
			wantAST: &MetricFilter{Left: x, Parameters: []*Param{
				andParam(), {GroupedFilter: &GroupedFilter{Parameters: []*Param{notY}}},
			}},
		},
		{
			name:        "dotted key and a space after the colon",
			filter:      "-a.b: v, x:1",
			wantPrinted: "!a.b:v, x:1",
			wantAST: &MetricFilter{
				Left:       simpleParam(true, "a.b", colon, strVal("v")),
				Parameters: []*Param{commaParam(), x},
			},
		},
		{
			name:        "bare tag",
			filter:      "x:1, -flag",
			wantPrinted: "x:1, !flag",
			wantAST: &MetricFilter{
				Left:       x,
				Parameters: []*Param{commaParam(), {BareTag: &BareTag{Negative: true, Key: "flag"}}},
			},
		},
		{
			name:        "a dash in a value is not a negation",
			filter:      "x:-1, y:a-b, z:-",
			wantPrinted: "x:-1, y:a-b, z:-",
			wantAST: &MetricFilter{
				Left: simpleParam(false, "x", colon, wildVal("-1")),
				Parameters: []*Param{
					commaParam(), simpleParam(false, "y", colon, strVal("a-b")),
					commaParam(), simpleParam(false, "z", colon, wildVal("-")),
				},
			},
		},
	})
}

func Test_Filter_TemplateVariableAsKey(t *testing.T) {
	colon := FilterSeparator{Colon: true}
	x := simpleParam(false, "x", colon, strVal("1"))

	assertFilterShapes(t, []shapeCase{
		{
			name:        "a variable as a key",
			filter:      "$tier:alpha, x:1",
			wantPrinted: "$tier:alpha, x:1",
			wantAST: &MetricFilter{
				Left:       simpleParam(false, "$tier", colon, strVal("alpha")),
				Parameters: []*Param{commaParam(), x},
			},
		},
		{
			name:        "a negated variable as a key",
			filter:      "x:1, !$zone:*-spare",
			wantPrinted: "x:1, !$zone:*-spare",
			wantAST: &MetricFilter{
				Left:       x,
				Parameters: []*Param{commaParam(), simpleParam(true, "$zone", colon, wildVal("*-spare"))},
			},
		},
		{
			name:        "a variable with no colon is a bare tag",
			filter:      "$env, x:1",
			wantPrinted: "$env, x:1",
			wantAST: &MetricFilter{
				Left:       &Param{BareTag: &BareTag{Key: "$env"}},
				Parameters: []*Param{commaParam(), x},
			},
		},
		{
			name:        "a variable as a value",
			filter:      "x:$env",
			wantPrinted: "x:$env",
			wantAST:     &MetricFilter{Left: simpleParam(false, "x", colon, wildVal("$env"))},
		},
		{
			name:        "a variable inside a value stays in the value",
			filter:      "x:shared-$ENV, y:1",
			wantPrinted: "x:shared-$ENV, y:1",
			wantAST: &MetricFilter{
				Left:       simpleParam(false, "x", colon, strVal("shared-$ENV")),
				Parameters: []*Param{commaParam(), simpleParam(false, "y", colon, strVal("1"))},
			},
		},
		{
			name:        "a variable as the key of an IN list",
			filter:      "$tag IN (a, b)",
			wantPrinted: "$tag IN (a, b)",
			wantAST:     &MetricFilter{Left: simpleParam(false, "$tag", FilterSeparator{In: true}, inList("a", "b"))},
		},
		{
			name:        "a variable as the key of a NOT IN list",
			filter:      "$tag NOT IN (a)",
			wantPrinted: "$tag NOT IN (a)",
			wantAST:     &MetricFilter{Left: simpleParam(false, "$tag", FilterSeparator{NotIn: true}, inList("a"))},
		},
		{
			name:        "a variable inside a key stays in the key",
			filter:      "k$v:1",
			wantPrinted: "k$v:1",
			wantAST:     &MetricFilter{Left: simpleParam(false, "k$v", colon, strVal("1"))},
		},
	})
}

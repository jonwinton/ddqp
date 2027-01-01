package ddqp

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A metric name with no aggregator that starts with a number and a slash, as
// in "2/path{*}", stays whole. A "*" is ambiguous: "sum:2*b{*}" names a metric,
// but with no aggregator "2*b{*}" stays the multiplication "2 * b{*}".
func Test_MetricExpression_NumericUnaggregatedMetricName(t *testing.T) {
	cases := map[string]string{
		"2/path{*}":           "2/path{*}",
		"2/path {*}":          "2/path{*}",
		"1/path{*} + 2":       "1/path{*} + 2",
		"a{*} / 2/path{*}":    "a{*} / 2/path{*}",
		"fn(2/path{*})":       "fn(2/path{*})",
		"fn(a{*}, 2/path{*})": "fn(a{*}, 2/path{*})",
		"2*b{*}":              "2 * b{*}",
		"2*3{*}":              "2 * 3{*}",
		"-1*a{*}":             "-1 * a{*}",
		"fn(-1*a{*})":         "fn(-1 * a{*})",
		"1/2*a{*}":            "1 / 2 * a{*}",
	}
	assertExpressions(t, cases)
}

// Arithmetic inside a group, or in the first argument of a function, which is
// an expression, is split into its operands, while a whole later argument or
// method argument stays one literal.
func Test_MetricExpression_ParenthesizedArithmetic(t *testing.T) {
	cases := map[string]string{
		"(1/2)":                "(1 / 2)",
		"(2*3)":                "(2 * 3)",
		"(2.5*3)":              "(2.5 * 3)",
		"(1+2)*a{*}":           "(1 + 2) * a{*}",
		"(1 -2)":               "(1 - 2)",
		"(2-1)":                "(2 - 1)",
		"(a{*})/(2*3)":         "(a{*}) / (2 * 3)",
		"a{*}*(1/2)":           "a{*} * (1 / 2)",
		"abs(1/2)":             "abs(1 / 2)",
		"fn(a{*}, (1/2)*b{*})": "fn(a{*}, (1 / 2) * b{*})",
		"fn(a{*}, 1/2)":        "fn(a{*}, 1/2)",
		"a{*}.fn(1/2)":         "a{*}.fn(1/2)",
	}
	assertExpressions(t, cases)
}

// A minus is unary in a group, in the first argument of a function and in any
// later argument that goes on past the number, while a whole negative later
// argument or method argument stays one literal.
func Test_MetricExpression_UnaryMinusInGroupsAndLaterArgs(t *testing.T) {
	cases := map[string]string{
		"a{*} * (-1)":           "a{*} * (-1)",
		"abs(-1)":               "abs(-1)",
		"abs(-1e-2)":            "abs(-0.01)",
		"fn(a{*}, -b{*})":       "fn(a{*}, -b{*})",
		"fn(a{*}, -1 * b{*})":   "fn(a{*}, -1 * b{*})",
		"fn(a{*}, b{*}, -c{*})": "fn(a{*}, b{*}, -c{*})",
		"fn(a{*}, -1)":          "fn(a{*}, -1)",
		"fn(a{*}, 2, -1)":       "fn(a{*}, 2, -1)",
		"fn(a{*}, x=-1)":        "fn(a{*}, x=-1)",
		"a{*}.timeshift(-900)":  "a{*}.timeshift(-900)",
		"a{*}.rollup(sum, -60)": "a{*}.rollup(sum,-60)",
	}
	assertExpressions(t, cases)
}

// There is no unary plus: a "+1" that follows no operand is a number.
func Test_MetricExpression_PlusSignedNumber(t *testing.T) {
	cases := map[string]string{
		"+1":             "1",
		"abs(+1)":        "abs(1)",
		"2 * +3":         "2 * 3",
		"1e-2":           "0.01",
		"fn(a{*}, 1e-2)": "fn(a{*}, 1e-2)",
	}
	assertExpressions(t, cases)
}

// An unaggregated metric name that starts with a number works in a monitor.
func Test_MetricMonitor_NumericUnaggregatedMetricName(t *testing.T) {
	mm, err := NewMetricMonitorParser().Parse("avg(last_5m):2/path{*} > 1")
	require.NoError(t, err)
	assert.Equal(t, "avg(last_5m):2/path{*} > 1", mm.String())
}

func assertExpressions(t *testing.T, cases map[string]string) {
	t.Helper()
	for query, want := range cases {
		t.Run(query, func(t *testing.T) {
			me, err := NewMetricExpressionParser().Parse(query)
			require.NoError(t, err)
			assert.Equal(t, want, me.String())
		})
	}
}

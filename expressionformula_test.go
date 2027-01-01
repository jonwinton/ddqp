package ddqp

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A bare "*" is a literal argument, as it was before function calls took
// expression arguments.
func Test_MetricExpression_WildcardLiteralArgument(t *testing.T) {
	queries := []string{
		"fn(sum:m{*}, *)",
		"fn(sum:m{*}, *, 1)",
		"fn(sum:m{*}, 1, *)",
		"fn(sum:m{*}, sum:n{*}, *)",
	}
	for _, query := range queries {
		t.Run(query, func(t *testing.T) {
			me, err := NewMetricExpressionParser().Parse(query)
			require.NoError(t, err)
			assert.Equal(t, query, me.String())
		})
	}
}

func Test_MetricExpressionFormula_FunctionArguments(t *testing.T) {
	tests := []struct {
		query string
		want  MetricExpressionFormula
	}{
		{
			query: "abs(sum:a{*} - sum:b{*}) / sum:a{*}",
			want: MetricExpressionFormula{
				Formula:     "abs(a - b) / c",
				Expressions: map[string]string{"a": "sum:a{*}", "b": "sum:b{*}", "c": "sum:a{*}"},
			},
		},
		{
			query: "max(sum:a{*}, sum:b{*})",
			want: MetricExpressionFormula{
				Formula:     "max(a, b)",
				Expressions: map[string]string{"a": "sum:a{*}", "b": "sum:b{*}"},
			},
		},
		{
			query: "fn(fn2(sum:a{*}), sum:b{*}, fn3(sum:c{*} * 2, 'x'))",
			want: MetricExpressionFormula{
				Formula:     "fn(fn2(a), b, fn3(c * 2, 'x'))",
				Expressions: map[string]string{"a": "sum:a{*}", "b": "sum:b{*}", "c": "sum:c{*}"},
			},
		},
		{
			query: "top(sum:m{*} by {host}, 10, 'mean', 'desc')",
			want: MetricExpressionFormula{
				Formula:     "top(a, 10, 'mean', 'desc')",
				Expressions: map[string]string{"a": "sum:m{*} by {host}"},
			},
		},
		{
			// the first query's text is a prefix of the second one's
			query: "sum:m{*} + sum:m{*} by {host}",
			want: MetricExpressionFormula{
				Formula:     "a + b",
				Expressions: map[string]string{"a": "sum:m{*}", "b": "sum:m{*} by {host}"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			me, err := NewMetricExpressionParser().Parse(tt.query)
			require.NoError(t, err)
			assert.Equal(t, tt.want, *NewMetricExpressionFormula(me))
		})
	}
}

func Test_MetricExpression_GetQueriesKeysEachOccurrence(t *testing.T) {
	me, err := NewMetricExpressionParser().Parse("sum:a{*} + max(sum:a{*}, sum:b{*})")
	require.NoError(t, err)

	want := map[string]string{"a": "sum:a{*}", "b": "sum:a{*}", "c": "sum:b{*}"}
	assert.Equal(t, want, me.GetQueries())
	assert.Equal(t, "a + max(b, c)", NewMetricExpressionFormula(me).Formula)
}

func Test_MetricExpressionFormula_KeysPastZ(t *testing.T) {
	query := "sum:m0{*}"
	for i := 1; i < 28; i++ {
		query += " + sum:m" + strconv.Itoa(i) + "{*}"
	}
	me, err := NewMetricExpressionParser().Parse(query)
	require.NoError(t, err)

	formula := NewMetricExpressionFormula(me)

	assert.Len(t, formula.Expressions, 28)
	assert.Equal(t, "sum:m25{*}", formula.Expressions["z"])
	assert.Equal(t, "sum:m26{*}", formula.Expressions["aa"])
	assert.Equal(t, "sum:m27{*}", formula.Expressions["ab"])
	assert.Contains(t, formula.Formula, "+ z + aa + ab")
}

func Test_formulaKey(t *testing.T) {
	keys := map[int]string{0: "a", 25: "z", 26: "aa", 51: "az", 52: "ba", 701: "zz", 702: "aaa"}
	for i, want := range keys {
		assert.Equal(t, want, formulaKey(i))
	}
}

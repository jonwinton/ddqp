package ddqp

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A keyword value, and the first argument of a method call, are literals too.
func Test_MetricExpression_LiteralKeywordAndMethodArguments(t *testing.T) {
	queries := []string{
		"fn(sum:app.errors{*}, x=1/2)",
		"fn(sum:app.errors{*}, x=1/path)",
		"fn(sum:app.errors{*}, x=1/2*3)",
		"fn(sum:app.errors{*}, x=2*3, y=3/4)",
		"fn(sum:app.errors{*}, 1/2, x=2*3)",
		"sum:app.errors{*}.fn(1/path)",
		"sum:app.errors{*}.fn(1/2)",
		"sum:app.errors{*}.fn(1/2,3/4)",
		"sum:app.errors{*}.fn(2*3).fn2(4/5)",
	}
	for _, query := range queries {
		t.Run(query, func(t *testing.T) {
			mq, err := NewMetricQueryParser().Parse(query)
			require.NoError(t, err)
			assert.Equal(t, query, mq.String())

			me, err := NewMetricExpressionParser().Parse(query)
			require.NoError(t, err)
			assert.Equal(t, query, me.String())
		})
	}
}

// A metric name may start with a number and contain "/" or "*", so the word
// after the aggregator and its colon is never split into arithmetic.
func Test_MetricQuery_NumericMetricName(t *testing.T) {
	cases := map[string]string{
		"sum: 2/path{*}":                  "sum:2/path{*}",
		"sum:2/path{*}":                   "sum:2/path{*}",
		"sum:2*3{*}":                      "sum:2*3{*}",
		"sum: 2/path{*} by {host}":        "sum:2/path{*} by {host}",
		"sum:2/path{*} + sum:1/other{*}":  "sum:2/path{*} + sum:1/other{*}",
		"fn(sum: 2/path{*})":              "fn(sum:2/path{*})",
		"fn(sum:m{*}, sum: 2/path{*})":    "fn(sum:m{*}, sum:2/path{*})",
		"sum:m{*} / sum: 2/path{*}":       "sum:m{*} / sum:2/path{*}",
		"avg(last_5m):sum: 2/path{*} > 1": "avg(last_5m):sum:2/path{*} > 1",
	}
	for query, want := range cases {
		t.Run(query, func(t *testing.T) {
			if strings.HasPrefix(query, "avg(") {
				mm, err := NewMetricMonitorParser().Parse(query)
				require.NoError(t, err)
				assert.Equal(t, want, mm.String())
				return
			}
			me, err := NewMetricExpressionParser().Parse(query)
			require.NoError(t, err)
			assert.Equal(t, want, me.String())
		})
	}
}

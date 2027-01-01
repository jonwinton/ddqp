package ddqp

import (
	"strings"
	"testing"

	"github.com/alecthomas/repr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_MetricQuery_IncompleteGrouping(t *testing.T) {
	p := NewMetricQueryParser()
	for _, query := range []string{"sum:m{*} by", "sum:m{*}{host}"} {
		_, err := p.Parse(query)
		require.Error(t, err, query)
	}
}

func Test_MetricQuery(t *testing.T) {
	parser := NewMetricQueryParser()

	tests := []struct {
		name     string
		query    string
		wantErr  bool
		printAST bool // For debugging, can opt in to print AST
	}{
		{
			name:     "simple query",
			query:    "moving_rollup(default_zero(sum:metric{key:value,!service:service,env:staging}.as_rate()), 60, 'avg')",
			wantErr:  false,
			printAST: false,
		},
		// Simple passing example. Guaranteed to have all parts of a query
		{
			name:     "simple query",
			query:    "sum:namespace.metric.name{foo:bar} by {foo}",
			wantErr:  false,
			printAST: false,
		},
		// Simple failing example. Guaranteed to fail because missing the aggregator
		{
			name:     "fail due to no aggregator",
			query:    "namespace.metric.name{foo:bar, baz:bang} by {foo,bar}",
			wantErr:  true,
			printAST: false,
		},
		{
			name:     "filter by asterisk",
			query:    "sum:namespace.metric.name{*} by {foo,bar}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "filer by partial asterisk",
			query:    "sum:namespace.metric.name{foo:bar-*} by {foo,bar}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test underscores in metric name",
			query:    "sum:namespace.metric_name{foo:bar} by {baz}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test hyphens in filters and groupings",
			query:    "sum:prometheus_metric_source{foo:bar-bar, baz:bang} by {fizz-buzz,bang}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test numbers in the metric name",
			query:    "sum:prometheus_metric_source_1{foo:bar-bar, baz:bang} by {fizz-buzz,bang}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test numbers in the filters and grouping",
			query:    "sum:prometheus_metric_source_1{foo:bar-bar-1, baz:bang_2} by {fizz-buzz3,bang}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test docs example query",
			query:    "avg:system.cpu.user{env:staging AND (availability-zone:us-east-1a OR availability-zone:us-east-1c)} by {availability-zone}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test less than condition in count",
			query:    "count(v: v<=1):metric.name{foo:bar}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test greater than condition in count",
			query:    "count(v: v>=1.53):metric.name{foo:bar}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test equal than condition in count",
			query:    "count(v: v>=100):metric.name{foo:bar}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "count condition without spaces",
			query:    "count(v:v<5):app.latency{*}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "count condition with spaces around the operator",
			query:    "count(v: v <= 5):app.latency{*}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "count condition with a negative threshold",
			query:    "count(v: v>-1.5):app.latency{*}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "tag key v with a value starting with v is not a count condition",
			query:    "sum:app.requests{v:v2}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "function with no args",
			query:    "sum:system.cpu.user{*}.as_rate()",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "function with identifier and number args",
			query:    "sum:system.cpu.user{*}.rollup(avg,60)",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "function with string arg",
			query:    "sum:system.cpu.user{*}.label(\"CPU User\")",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "function with boolean arg",
			query:    "sum:system.cpu.user{*}.fill(true)",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "chained functions mixed args",
			query:    "sum:system.cpu.user{*}.as_rate().rollup(avg,60).label(\"CPU User\").fill(true)",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "count with less than condition",
			query:    "count(v: v<10):metric.name{*}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "negated simple filter",
			query:    "sum:metric.name{!env:prod, region:us-east-1}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "regex filter with string",
			query:    "sum:metric.name{host:~\"web-.*\"}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "comparison filters with AND/OR",
			query:    "sum:metric.name{duration:>=100 AND duration:<=200 OR errors:>5}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "IN list filter",
			query:    "sum:metric.name{env IN (prod, staging)}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "NOT IN list filter",
			query:    "sum:metric.name{region NOT IN (us-east-1, us-west-2)}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "grouped filter with AND NOT and OR",
			query:    "sum:metric.name{(service:api AND NOT env:dev) OR region IN (us-east-1, us-west-2)}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "wildcard and slash in metric name with functions and grouping",
			query:    "sum:system.disk/*{*} by {host}.as_rate().rollup(avg,300)",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "query that starts with a metric name",
			query:    "metric{filter:value-*}.as_rate()",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "wildcard filter",
			query:    "sum:metric{key:*}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "filter starts with wildcard and ends with wildcard",
			query:    "avg:metric{key:*value-*}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "wildcard by",
			query:    "avg:metric{key:*value-*} by {*}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "wildcard by error",
			query:    "avg:metric{key:*value-*} by {*foo}",
			wantErr:  true,
			printAST: false,
		},
		{
			name:     "no filters",
			query:    "sum:requests.count",
			wantErr:  true,
			printAST: false,
		},
		{
			name:     "negated filter value starting with slash",
			query:    "sum:metric.name{!path:/health}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "filter value as template variable with accessor",
			query:    "sum:metric.name{env:$env.value}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "template variable, slash-prefixed negation, group-by, and as_count",
			query:    "sum:http_server_requests.count{service:some-service,env:$env.value,!path:/health} by {path}.as_count()",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "metric name starting with rem",
			query:    "sum:remote.cpu{host:web-1}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "filter key, value and grouping starting with rem",
			query:    "sum:app.requests{remote:true,method:removeitem} by {remote_host}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "negative argument after a closing paren and comma",
			query:    "clamp_min(sum:app.requests{*}.as_count(), -5)",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "tag value with a double colon",
			query:    "sum:app.requests{step:job::retry} by {step}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "tag value that is a url",
			query:    "sum:app.requests{url:https://example.com/a,env:prod}.as_count()",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "tag values with colons in lists and groups",
			query:    "sum:app.requests{queue IN (jobs:high, jobs:low::retry) AND region:(us:east OR us:west)}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "bare tag",
			query:    "sum:app.requests{c}",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "template variable as a bare tag",
			query:    "sum:app.requests{$env,result:success}.as_rate()",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "negated bare tag with other filters and grouping",
			query:    "sum:app.requests{env:prod, !c} by {host}.as_count()",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "function with keyword arguments",
			query:    "anomalies(avg:app.requests{*}, 'agile', 2, direction='both', alert_window='last_15m')",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "function with keyword arguments of several types",
			query:    "anomalies(avg:app.requests{env:prod} by {host}.as_count(), 'basic', 2, interval=60, count_default_zero=true, timezone='utc')",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "function with only keyword arguments after the body",
			query:    "forecast(avg:app.requests{*}, history='1w', model=default)",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "nested functions with keyword arguments",
			query:    "default_zero(anomalies(avg:app.requests{*}, 'basic', 2, direction='both'))",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "function name and tag value starting with rem",
			query:    "remainder(sum:app.requests{method:Remove-item}, 60)",
			wantErr:  false,
			printAST: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ast, err := parser.Parse(tt.query)
			if (err != nil) != tt.wantErr {
				require.NoError(t, err)
			}

			if tt.printAST {
				repr.Println(ast)
			}

			// Check to make sure we're able to restringify
			if !tt.wantErr {
				want := strings.ReplaceAll(tt.query, ", ", ",")
				got := strings.ReplaceAll(ast.String(), ", ", ",")
				assert.Equal(t, want, got)
			}
		})
	}
}

func Test_MetricQuery_KeywordArgs(t *testing.T) {
	parser := NewMetricQueryParser()

	ast, err := parser.Parse("anomalies(avg:app.requests{*}, 'agile', 2, direction='both', alert_window='last_15m')")
	require.NoError(t, err)
	require.NotNil(t, ast.AggregatorFuction)

	fn := ast.AggregatorFuction
	assert.Equal(t, "anomalies", fn.Name)
	require.Len(t, fn.Args, 2)
	assert.Equal(t, "'agile'", fn.Args[0].String())
	assert.Equal(t, "2", fn.Args[1].String())
	require.Len(t, fn.KwArgs, 2)
	assert.Equal(t, "direction", fn.KwArgs[0].Name)
	assert.Equal(t, "'both'", fn.KwArgs[0].Value.String())
	assert.Equal(t, "alert_window", fn.KwArgs[1].Name)
	assert.Equal(t, "'last_15m'", fn.KwArgs[1].Value.String())
}

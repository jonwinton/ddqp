package ddqp

import (
	"testing"

	"github.com/alecthomas/participle/v2"
	"github.com/alecthomas/repr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newMetricFilterParser() *participle.Parser[MetricFilter] {
	return participle.MustBuild[MetricFilter](
		participle.Lexer(lex),
		participle.Unquote("String"),
	)
}

func Test_MetricMonitorFilter(t *testing.T) {
	parser := newMetricFilterParser()

	tests := []struct {
		name      string
		query     string
		wantErr   bool
		wantQuery string
		printAST  bool // For debugging, can opt in to print AST
	}{
		{
			name:     "test asterisk only",
			query:    "*",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test int and string",
			query:    "code:2xx",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test one simple filter",
			query:    "foo:bar-bar",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test simple comma separated filter",
			query:    "a:b, c:d",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test simple AND separated filter",
			query:    "a:b AND c:d AND e:f",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test simple AND NOT separated filter",
			query:    "a:b AND c:d AND NOT e:f",
			wantErr:  false,
			printAST: true,
		},
		{
			name:      "test simple lowercase and not separated filter",
			query:     "a:b and c:d and not e:f",
			wantQuery: "a:b AND c:d AND NOT e:f",
			wantErr:   false,
			printAST:  true,
		},
		{
			name:     "test simple OR separated filter",
			query:    "a:b OR c:d OR e:f",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test simple OR NOT separated filter",
			query:    "a:b OR NOT c:d OR NOT e:f",
			wantErr:  false,
			printAST: false,
		},
		{
			name:      "test simple lowercase or not separated filter",
			query:     "a:b or c:d or not e:f",
			wantQuery: "a:b OR c:d OR NOT e:f",
			wantErr:   false,
			printAST:  true,
		},
		{
			name:     "test simple parens filter",
			query:    "c IN (d)",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test simple parens filter with comma separated values",
			query:    "a IN (b, c, d)",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test simple parens filter with OR separated values",
			query:    "e IN (f OR g OR h)",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test negative filter with !",
			query:    "!a:b",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test multiple negative filter with !",
			query:    "!a:b, !c:d",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test AND then parens",
			query:    "a:b AND (c:d OR e:f)",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test example from DataDog docs",
			query:    "env:shop.ist AND availability-zone IN (us-east-1a, us-east-1b, us-east4-b)",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test another example from DataDog docs",
			query:    "env:prod AND location NOT IN (atlanta, seattle, las-vegas)",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test complex nested logical operators",
			query:    "service:api AND ((env:prod AND region:us-east) OR (env:staging AND region:us-west))",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test filter with special characters",
			query:    "path:api_endpoint, method:GET",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test filter with numeric values",
			query:    "status:200, response_time:500",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test multiple IN operators combined",
			query:    "env IN (prod, staging) AND service IN (web, api, worker)",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test NOT operator with complex expression",
			query:    "env:prod AND NOT (region:us-east AND datacenter:primary)",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test wildcard in filter values",
			query:    "host:web-*, service:api-*-service",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test deeply nested expressions with mixed operators",
			query:    "(service:api AND (env:prod OR env:staging)) OR (service:web AND env:dev AND NOT region:eu-west)",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test numerical greater than comparison",
			query:    "response_time:>500",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test numerical less than comparison",
			query:    "error_rate:<0.01",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test numerical greater than or equal comparison",
			query:    "cpu:>=90",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test numerical less than or equal comparison",
			query:    "memory:<=75.5",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test numerical comparison with complex expression",
			query:    "response_time:>500 AND status:200",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test multiple numerical comparisons",
			query:    "cpu:>80 OR memory:>90",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test numerical comparison in nested expression",
			query:    "env:prod AND (response_time:<200 OR error_rate:<0.01)",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test greater than comparison",
			query:    "response_time:>500",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test less than comparison",
			query:    "error_rate:<0.01",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test greater than or equal comparison",
			query:    "cpu:>=90",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test less than or equal comparison",
			query:    "memory:<=75.5",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test numerical comparison in complex expressions",
			query:    "response_time:>500 AND status:200",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test multiple numerical comparisons",
			query:    "cpu:>80 OR memory:>90",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test numerical comparison in nested expression",
			query:    "env:prod AND (response_time:<200 OR error_rate:<0.01)",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test regex filter simple",
			query:    "service:simple-regex",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test regex filter with API version pattern",
			query:    "path:simple-pattern",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test regex filter with AND operator",
			query:    "service:api-.* AND env:prod",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test regex filter with OR operator",
			query:    "service:simple-regex OR env:simple-pattern",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test regex filter in nested expression",
			query:    "env:prod AND (service:api-.* OR host:web-.*)",
			wantErr:  false,
			printAST: false,
		},
		{
			name:      "test filter that starts with a not",
			query:     "not env:prod and (service:api-.* OR host:web-.*)",
			wantQuery: " NOT env:prod AND (service:api-.* OR host:web-.*)",
			wantErr:   false,
			printAST:  false,
		},
		{
			name:      "test the most negative filter",
			query:     "not env:prod and not (service:api-.* or not host:web-.*) and not service:simple-regex",
			wantQuery: " NOT env:prod AND NOT (service:api-.* OR NOT host:web-.*) AND NOT service:simple-regex",
			wantErr:   false,
			printAST:  false,
		},
		{
			name:     "test filter that starts with a not operator using !",
			query:    "!env:prod",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test filter value starting with slash",
			query:    "path:/health",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test filter value as template variable with accessor",
			query:    "env:$env.value",
			wantErr:  false,
			printAST: false,
		},
		{
			name:      "test negated slash-prefixed value combined with template variable",
			query:     "!path:/health AND env:$env.value",
			wantQuery: "!path:/health AND env:$env.value",
			wantErr:   false,
			printAST:  false,
		},
		{
			name:     "test tag value with a double colon",
			query:    "step:job::retry",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test tag value that is a url",
			query:    "url:https://example.com/a",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test tag value with several colons",
			query:    "a:b:c",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test tag value with a host and port",
			query:    "upstream:db.example.com:5432, env:prod",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test negated tag value with colons combined with another filter",
			query:    "!url:https://example.com/a AND env:prod",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test tag values with colons in an IN list",
			query:    "queue IN (jobs:high, jobs:low::retry)",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test tag values with colons in a NOT IN list",
			query:    "queue NOT IN (jobs:high, jobs:low::retry)",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test tag values with colons in an OR group",
			query:    "queue:(jobs:high OR jobs:low::retry)",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test tag value with a trailing colon",
			query:    "a:b::, c:d",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test tag value ending with a wildcard after a colon",
			query:    "stream:alpha:*, !stream:beta:*",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test tag value starting with a wildcard and containing colons",
			query:    "reason:*process::failed*, step:*::retry",
			wantErr:  false,
			printAST: false,
		},
		{
			name:      "test colon value followed by a lowercase operator",
			query:     "a:b: and c:d",
			wantQuery: "a:b: AND c:d",
			wantErr:   false,
			printAST:  false,
		},
		{
			name:     "test template variable as a bare tag",
			query:    "$env, a:b, !$region.value",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test bare tag",
			query:    "c",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test negated bare tag",
			query:    "!c",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test comma separated bare tags",
			query:    "c, !d, e",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test bare tags mixed with key value filters and AND OR",
			query:    "env:prod AND c AND (!d OR e:f)",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test bare tag followed by AND NOT",
			query:    "c AND NOT d:e",
			wantErr:  false,
			printAST: false,
		},
		{
			name:      "test lowercase bare tag operators",
			query:     "c and !d or e",
			wantQuery: "c AND !d OR e",
			wantErr:   false,
			printAST:  false,
		},
		{
			name:     "test bare tag next to an IN filter",
			query:    "c AND env IN (prod, staging) AND d",
			wantErr:  false,
			printAST: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ast, err := parser.ParseString("", tt.query)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)

			if tt.printAST {
				repr.Println(ast)
			}

			want := tt.query
			if tt.wantQuery != "" {
				want = tt.wantQuery
			}

			assert.Equal(t, want, ast.String())
		})
	}
}

func Test_MetricFilter_ColonInValue(t *testing.T) {
	parser := newMetricFilterParser()

	tests := []struct {
		name      string
		query     string
		wantKey   string
		wantValue string
	}{
		{"double colon", "step:job::retry", "step", "job::retry"},
		{"url", "url:https://example.com/a", "url", "https://example.com/a"},
		{"url with port", "url:https://example.com:8080/a", "url", "https://example.com:8080/a"},
		{"several colons", "a:b:c", "a", "b:c"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ast, err := parser.ParseString("", tt.query)
			require.NoError(t, err)
			require.Empty(t, ast.Parameters)
			require.NotNil(t, ast.Left.SimpleFilter)

			// The tag is split at its first colon; the value keeps the rest verbatim.
			assert.Equal(t, tt.wantKey, ast.Left.SimpleFilter.FilterKey)
			assert.True(t, ast.Left.SimpleFilter.FilterSeparator.Colon)
			require.NotNil(t, ast.Left.SimpleFilter.FilterValue.SimpleValue.Identifier)
			assert.Equal(t, tt.wantValue, *ast.Left.SimpleFilter.FilterValue.SimpleValue.Identifier)
		})
	}
}

func Test_MetricFilter_BareTag(t *testing.T) {
	parser := newMetricFilterParser()

	t.Run("bare tag", func(t *testing.T) {
		ast, err := parser.ParseString("", "c")
		require.NoError(t, err)
		require.NotNil(t, ast.Left.BareTag)
		assert.Nil(t, ast.Left.SimpleFilter)
		assert.Equal(t, "c", ast.Left.BareTag.Key)
		assert.False(t, ast.Left.BareTag.Negative)
	})

	t.Run("negated bare tag after a key value filter", func(t *testing.T) {
		ast, err := parser.ParseString("", "a:b, !c")
		require.NoError(t, err)
		require.NotNil(t, ast.Left.SimpleFilter)
		require.Len(t, ast.Parameters, 2)
		assert.NotNil(t, ast.Parameters[0].Separator)
		require.NotNil(t, ast.Parameters[1].BareTag)
		assert.Equal(t, "c", ast.Parameters[1].BareTag.Key)
		assert.True(t, ast.Parameters[1].BareTag.Negative)
	})

	t.Run("a tag followed by a value is not a bare tag", func(t *testing.T) {
		ast, err := parser.ParseString("", "c:d")
		require.NoError(t, err)
		assert.Nil(t, ast.Left.BareTag)
		assert.NotNil(t, ast.Left.SimpleFilter)
	})
}

// Words such as "or" that touch a colon belong to the value. The same words set
// apart by whitespace are operators.
func Test_MetricFilter_OperatorWordInValue(t *testing.T) {
	// parseFilter parses a filter inside braces, which is where attached
	// operator words are recognised.
	parseFilter := func(filter string) (*MetricFilter, error) {
		q, err := NewMetricQueryParser().Parse("sum:app.requests{" + filter + "}")
		if err != nil {
			return nil, err
		}
		return q.Query.Filters, nil
	}

	t.Run("attached operator words are part of the value", func(t *testing.T) {
		for _, word := range []string{"or", "and", "not", "in", "OR", "AND", "NOT", "IN"} {
			query := "state:prefix:" + word
			ast, err := parseFilter(query)
			require.NoError(t, err, query)
			require.Empty(t, ast.Parameters, query)
			require.NotNil(t, ast.Left.SimpleFilter, query)
			assert.Equal(t, "state", ast.Left.SimpleFilter.FilterKey)
			require.NotNil(t, ast.Left.SimpleFilter.FilterValue.SimpleValue.Identifier, query)
			assert.Equal(t, "prefix:"+word, *ast.Left.SimpleFilter.FilterValue.SimpleValue.Identifier)
			assert.Equal(t, query, ast.String())
		}
	})

	t.Run("an operator word right after the tag colon is the value", func(t *testing.T) {
		ast, err := parseFilter("state:or")
		require.NoError(t, err)
		require.NotNil(t, ast.Left.SimpleFilter)
		assert.Equal(t, "or", *ast.Left.SimpleFilter.FilterValue.SimpleValue.Identifier)
		assert.Equal(t, "state:or", ast.String())
	})

	t.Run("a leading colon is part of the value", func(t *testing.T) {
		ast, err := parseFilter("addr:::1")
		require.NoError(t, err)
		require.NotNil(t, ast.Left.SimpleFilter)
		assert.Equal(t, "addr", ast.Left.SimpleFilter.FilterKey)
		assert.Equal(t, "::1", *ast.Left.SimpleFilter.FilterValue.SimpleValue.Identifier)
		assert.Equal(t, "addr:::1", ast.String())
	})

	t.Run("an operator separated by whitespace is still an operator", func(t *testing.T) {
		ast, err := parseFilter("state:prefix: or kind:b")
		require.NoError(t, err)
		require.Len(t, ast.Parameters, 2)
		require.NotNil(t, ast.Parameters[0].Separator)
		assert.True(t, ast.Parameters[0].Separator.Or)
		assert.Equal(t, "prefix:", *ast.Left.SimpleFilter.FilterValue.SimpleValue.Identifier)
	})

	tests := []struct {
		name  string
		query string
		want  string
	}{
		{"before a real operator", "state:prefix:or AND kind:b", "state:prefix:or AND kind:b"},
		{"before a comma", "state:prefix:in, kind:b", "state:prefix:in, kind:b"},
		{"in a group", "(state:prefix:or OR kind:b)", "(state:prefix:or OR kind:b)"},
		{"in a list", "state IN (a:or, b:and, c)", "state IN (a:or, b:and, c)"},
		{"in a not in list", "state NOT IN (a:in, ::1)", "state NOT IN (a:in, ::1)"},
		{"after a wildcard", "state:*:or", "state:*:or"},
		{"leading colon in a list", "addr IN (::1, ::2)", "addr IN (::1, ::2)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ast, err := parseFilter(tt.query)
			require.NoError(t, err)
			assert.Equal(t, tt.want, ast.String())
		})
	}
}

// Neighbouring filters with no separator are printed apart so that the output
// parses back to the same filters.
func Test_MetricFilter_AdjacentFilters(t *testing.T) {
	parseFilter := func(filter string) (*MetricFilter, error) {
		q, err := NewMetricQueryParser().Parse("sum:app.requests{" + filter + "}")
		if err != nil {
			return nil, err
		}
		return q.Query.Filters, nil
	}

	tests := []struct {
		name  string
		query string
		want  string
	}{
		{"a value and a bare tag", "x:a b", "x:a b"},
		{"a value and a negated bare tag", "x:a !b", "x:a !b"},
		{"two key value filters", "x:a y:b", "x:a y:b"},
		{"before an operator", "a:b c AND d", "a:b c AND d"},
		{"in a group", "(x:a b)", "(x:a b)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ast, err := parseFilter(tt.query)
			require.NoError(t, err)
			assert.Equal(t, tt.want, ast.String())

			again, err := parseFilter(ast.String())
			require.NoError(t, err)
			assert.Equal(t, ast.String(), again.String())
		})
	}
}

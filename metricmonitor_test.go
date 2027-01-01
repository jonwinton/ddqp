package ddqp

import (
	"testing"

	"github.com/alecthomas/repr"
	"github.com/stretchr/testify/require"
)

func Test_MetricMonitor_ThresholdRoundTrip(t *testing.T) {
	p := NewMetricMonitorParser()
	const prefix = "avg(last_5m):avg:m{*} < "
	for input, want := range map[string]string{"-1": "-1", ".5": "0.5", "1000000": "1000000"} {
		m, err := p.Parse(prefix + input)
		require.NoError(t, err)
		require.Equal(t, prefix+want, m.String())
		again, err := p.Parse(m.String())
		require.NoError(t, err)
		require.Equal(t, m.Threshold, again.Threshold)
	}
}

func Test_MetricMonitor(t *testing.T) {
	parser := NewMetricMonitorParser()

	tests := []struct {
		name     string
		query    string
		wantErr  bool
		printAST bool // For debugging, can opt in to print AST
	}{
		{
			name:     "test simple monitor",
			query:    "avg(last_5m):max:system.disk.in_use{*} by {host} > 1",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test simple monitor with float",
			query:    "avg(last_5m):max:system.disk.in_use{*} by {host} > 1.2",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test evaluation double-digit evaluation window",
			query:    "avg(last_15m):max:system.disk.in_use{*} by {host} > 1.2",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test less than operator",
			query:    "min(last_10m):min:system.cpu.idle{env:production} by {host} < 10",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test greater than or equal operator",
			query:    "avg(last_30m):sum:errors.count{service:api} by {endpoint} > 500",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test less than or equal operator",
			query:    "max(last_1h):avg:system.memory.free{role:database} < 100",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test complex filter in monitor",
			query:    "avg(last_15m):max:network.tcp.retransmit{env:prod AND (region:us-east OR region:us-west)} > 50",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test complex grouping in monitor",
			query:    "min(last_5m):avg:system.load.1{env:production} by {host,availability-zone,cluster} > 4",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test numeric threshold with decimal places",
			query:    "avg(last_5m):sum:system.io.await{service:database} > 25.75",
			wantErr:  false,
			printAST: false,
		},
		{
			name:     "test metric name and tag value starting with rem",
			query:    "avg(last_5m):sum:remote.cpu{method:removeitem} by {host} > 1",
			wantErr:  false,
			printAST: false,
		},
		{
			name:  "test greater than or equal threshold",
			query: "avg(last_5m):sum:app.requests{*} >= 1",
		},
		{
			name:  "test less than or equal threshold",
			query: "avg(last_5m):sum:app.requests{*} by {host} <= 2.5",
		},
		{
			name:  "test equal threshold",
			query: "avg(last_5m):sum:app.requests{*} == 0",
		},
		{
			name:  "test not equal threshold",
			query: "avg(last_5m):sum:app.requests{*} != 0",
		},
		{
			name:  "test anomalies with a quoted positional argument (parser-only, abbreviated)",
			query: "avg(last_5m):anomalies(avg:app.requests{*}, 'basic', 2) > 1",
		},
		{
			name:  "test anomalies with quoted keyword arguments",
			query: "avg(last_1h):anomalies(avg:app.requests{*}, 'agile', 2, direction='both', interval=60, alert_window='last_15m', count_default_zero='true') >= 1",
		},
		{
			name:  "test double-quoted filter value",
			query: `avg(last_5m):sum:app.requests{path:"/a b"} > 1`,
		},
		{
			name:    "test invalid comparator",
			query:   "avg(last_5m):sum:app.requests{*} => 1",
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ast, err := parser.Parse(tt.query)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)

			if tt.printAST {
				repr.Println(ast)
			}

			// test re-stringification
			restring := ast.String()
			require.Equal(t, tt.query, restring)

			// the printed query must parse back to the same AST
			reparsed, err := parser.Parse(restring)
			require.NoError(t, err)
			require.Equal(t, ast, reparsed)
		})
	}
}

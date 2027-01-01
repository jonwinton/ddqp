package ddqp

import (
	"fmt"
	"strings"

	"github.com/alecthomas/participle/v2"
	"github.com/alecthomas/participle/v2/lexer"
)

type MetricMonitor struct {
	Pos lexer.Position

	Aggregation      string       `@Ident`
	EvaluationWindow string       `"(" @Ident ")" ":"`
	MetricQuery      *MetricQuery `@@`
	Comparator       string       `@( ">" "=" | ">" | "<" "=" | "<" | "=" "=" | "!" "=" )`
	Threshold        float64      `@(Ident | FilterIdent | Float)`
}

// String returns the string representation of the metric monitor.
func (mm *MetricMonitor) String() string {
	return fmt.Sprintf("%s(%s):%s %s %s", mm.Aggregation, mm.EvaluationWindow, mm.MetricQuery.String(), mm.Comparator, formatFloatNoExp(mm.Threshold))
}

// NewMetricMonitorParser returns a Parser which is capable of interpretting
// a metric query.
func NewMetricMonitorParser() *MetricMonitorParser {
	mmp := &MetricMonitorParser{
		parser: participle.MustBuild[MetricMonitor](
			participle.Lexer(lex),
		),
	}

	return mmp
}

// MetricMonitorParser is parser returned when calling NewMetricMonitorParser.
type MetricMonitorParser struct {
	parser *participle.Parser[MetricMonitor]
}

// Parse sanitizes the query string and returns the AST and any error.
func (mmp *MetricMonitorParser) Parse(query string) (*MetricMonitor, error) {
	// checked on the raw input: normalizing a line break would change the literal
	if err := refuseQuotedLineBreak(query); err != nil {
		return nil, err
	}
	// a line break separates tokens, as a space does
	sanitized := strings.ReplaceAll(query, "\n", " ")
	// return the raw parsed outpu
	return parseKeywordSafe(mmp.parser, sanitized)
}

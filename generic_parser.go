package ddqp

import "sync"

var (
	sharedMetricQueryParser      = sync.OnceValue(NewMetricQueryParser)
	sharedMetricExpressionParser = sync.OnceValue(NewMetricExpressionParser)
)

type GenericParser struct{}

func NewGenericParser() *GenericParser {
	return &GenericParser{}
}

type GenericQuery struct {
	MetricExpression *MetricExpression
	MetricQuery      *MetricQuery
}

// Parse sanitizes the query string and returns the AST and any error.
func (gp *GenericParser) Parse(query string) (*GenericQuery, error) {
	// Prefer MetricQuery parsing first because '*' '-' '/' are valid inside identifiers/filters
	if metricQuery, err := sharedMetricQueryParser().Parse(query); err == nil {
		return &GenericQuery{MetricQuery: metricQuery}, nil
	}

	// Fallback to MetricExpression
	metricExpression, err := sharedMetricExpressionParser().Parse(query)
	if err != nil {
		return nil, err
	}
	return &GenericQuery{MetricExpression: metricExpression}, nil
}

func (gq *GenericQuery) String() string {
	if gq.MetricExpression != nil {
		return gq.MetricExpression.String()
	} else if gq.MetricQuery != nil {
		return gq.MetricQuery.String()
	}
	return ""
}

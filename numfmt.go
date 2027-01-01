package ddqp

import "strconv"

// formatFloatNoExp renders a float without scientific notation and trims
// unnecessary trailing zeros and decimal point.
func formatFloatNoExp(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}

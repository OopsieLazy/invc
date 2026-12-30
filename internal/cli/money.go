package cli

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// parseCostCents parses a money amount like "12", "12.5", "$12.50" into integer
// minor units. Money is stored as integers end-to-end so report sums never drift
// through floating point.
func parseCostCents(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "$")
	s = strings.ReplaceAll(s, ",", "")
	if s == "" {
		return 0, errors.New("amount is required")
	}
	if strings.HasPrefix(s, "-") {
		return 0, errors.New("amount cannot be negative")
	}
	whole, frac, hasDot := strings.Cut(s, ".")
	if whole == "" {
		whole = "0"
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || w < 0 {
		return 0, fmt.Errorf("not a money amount: %q", raw)
	}
	if !hasDot {
		return w * 100, nil
	}
	if len(frac) == 0 {
		return w * 100, nil
	}
	if len(frac) > 2 {
		return 0, fmt.Errorf("at most two decimal places: %q", raw)
	}
	for len(frac) < 2 {
		frac += "0"
	}
	f, err := strconv.ParseInt(frac, 10, 64)
	if err != nil || f < 0 {
		return 0, fmt.Errorf("not a money amount: %q", raw)
	}
	return w*100 + f, nil
}

func formatCostCents(cents int64) string {
	if cents < 0 {
		cents = 0
	}
	return fmt.Sprintf("%d.%02d", cents/100, cents%100)
}

func formatMoneyAmount(cents int64) string {
	return "$" + formatCostCents(cents)
}

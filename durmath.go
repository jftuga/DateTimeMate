// durmath.go implements duration arithmetic: adding or subtracting two or
// more durations that may be expressed in different units. Results are signed
// (unless Absolute is set) and rendered either as a largest-to-smallest
// breakdown from years down to seconds (extended with sub-second units only
// when the result carries a sub-second remainder) or converted to
// caller-specified target units.

package DateTimeMate

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// ErrNegativeDuration is returned when any duration operand contains a
// negative amount; the sign of the operation is already carried by Add/Sub,
// so negative inputs are rejected.
var ErrNegativeDuration = errors.New("durmath does not accept negative durations; use -a/--add or -s/--sub to control the operation")

// DurMath adds or subtracts two durations, First and Second, which may be
// expressed in different units. Others holds any further operands: Add sums
// every operand, and Sub subtracts Second and each of Others from First.
// Target optionally converts the result to a specific group of units; when
// empty, the result is a full breakdown from years down to seconds. Brief
// renders compact output such as "2h15m". Decimals sets the number of decimal
// places on the smallest output unit.
// Absolute renders the result without a sign, e.g. -15 minutes becomes
// 15 minutes.
type DurMath struct {
	First    string
	Second   string
	Others   []string
	Target   string
	Brief    bool
	Decimals int
	Absolute bool
}

// OptionsDurMath is a functional option used to configure a DurMath.
type OptionsDurMath func(*DurMath)

// NewDurMath returns a DurMath configured with the given options.
func NewDurMath(options ...OptionsDurMath) *DurMath {
	dm := &DurMath{}
	for _, opt := range options {
		opt(dm)
	}
	return dm
}

// DurMathWithFirst sets the first duration operand.
func DurMathWithFirst(first string) OptionsDurMath {
	return func(dm *DurMath) {
		dm.First = first
	}
}

// DurMathWithSecond sets the second duration operand.
func DurMathWithSecond(second string) OptionsDurMath {
	return func(dm *DurMath) {
		dm.Second = second
	}
}

// DurMathWithOthers sets the operands that follow the first and second.
func DurMathWithOthers(others ...string) OptionsDurMath {
	return func(dm *DurMath) {
		dm.Others = others
	}
}

// DurMathWithTarget sets the target units for the result; an empty target
// selects the default full-breakdown output.
func DurMathWithTarget(target string) OptionsDurMath {
	return func(dm *DurMath) {
		dm.Target = target
	}
}

// DurMathWithBrief enables brief output, such as: 2h15m
func DurMathWithBrief(brief bool) OptionsDurMath {
	return func(dm *DurMath) {
		dm.Brief = brief
	}
}

// DurMathWithDecimals sets the number of decimal places used when formatting
// the last (smallest) output unit; 0 keeps the default integer truncation
func DurMathWithDecimals(decimals int) OptionsDurMath {
	return func(dm *DurMath) {
		dm.Decimals = decimals
	}
}

// DurMathWithAbsolute makes Add and Sub return an absolute (positive)
// duration; a negative result is rendered without the leading "-"
func DurMathWithAbsolute(absolute bool) OptionsDurMath {
	return func(dm *DurMath) {
		dm.Absolute = absolute
	}
}

// String returns a human-readable summary of the DurMath configuration.
func (dm *DurMath) String() string {
	others := ""
	if len(dm.Others) > 0 {
		others = fmt.Sprintf(" Others:%v", dm.Others)
	}
	return fmt.Sprintf("First:%v Second:%v%s Target:%v Brief:%v Decimals:%v Absolute:%v", dm.First, dm.Second, others, dm.Target, dm.Brief, dm.Decimals, dm.Absolute)
}

// Add returns the sum of all the durations.
func (dm *DurMath) Add() (string, error) {
	return dm.compute(false)
}

// Sub returns the signed difference of the durations, First minus Second
// minus each of Others; a negative result is rendered with a single leading
// "-" unless Absolute is set.
func (dm *DurMath) Sub() (string, error) {
	return dm.compute(true)
}

// default output unit breakdowns: years down to seconds, extended through
// nanoseconds only when the result has a non-zero sub-second remainder
var (
	durMathDefaultUnits = []string{"years", "weeks", "days", "hours", "minutes", "seconds"}
	durMathAllUnits     = []string{"years", "weeks", "days", "hours", "minutes", "seconds", "milliseconds", "microseconds", "nanoseconds"}
)

// checkNegativeDuration rejects an operand containing "-" with
// ErrNegativeDuration. A legal duration never contains "-" (units are letters,
// amounts are digits and dots), so a whole-string check also catches
// mid-string negative amounts such as "1 year -30 days" that the parse
// machinery would otherwise accept.
func checkNegativeDuration(source string) error {
	if strings.Contains(source, "-") {
		return ErrNegativeDuration
	}
	return nil
}

// operandName names the operand at a zero-based index for error messages
func operandName(index int) string {
	switch index {
	case 0:
		return "first duration"
	case 1:
		return "second duration"
	}
	return fmt.Sprintf("duration %d", index+1)
}

// total parses every operand into integer nanoseconds and returns their sum,
// or the first operand minus all the rest when subtract is set. Every operand
// is checked for a negative amount before any is parsed.
func (dm *DurMath) total(subtract bool) (int64, error) {
	operands := append([]string{dm.First, dm.Second}, dm.Others...)
	for i, operand := range operands {
		if err := checkNegativeDuration(operand); err != nil {
			if len(dm.Others) > 0 {
				return 0, fmt.Errorf("%s: %w", operandName(i), err)
			}
			return 0, err
		}
	}
	var total int64
	for i, operand := range operands {
		nanos, err := parseDurationNanos(operand)
		if err != nil {
			return 0, fmt.Errorf("%s: %w", operandName(i), err)
		}
		if subtract && i > 0 {
			nanos = -nanos
		}
		total, err = addInt64Checked(total, nanos)
		if err != nil {
			return 0, err
		}
	}
	return total, nil
}

// compute adds or subtracts the operands and formats the signed result; a
// negative result is rendered with a leading "-" unless Absolute is set
func (dm *DurMath) compute(subtract bool) (string, error) {
	if dm.Decimals < 0 || dm.Decimals > 9 {
		return "", fmt.Errorf("decimals must be between 0 and 9: %d", dm.Decimals)
	}
	result, err := dm.total(subtract)
	if err != nil {
		return "", err
	}
	if result == math.MinInt64 {
		// the one value whose negation overflows
		return "", errDurationRange
	}
	if dm.Absolute && result < 0 {
		result = -result
	}

	units := durMathDefaultUnits
	if dm.Target != "" {
		units, err = resolveTargetUnits(dm.Target)
		if err != nil {
			return "", err
		}
	} else if result%nanosPerSecond != 0 {
		// extend with sub-second units only when the result carries a
		// sub-second remainder
		units = durMathAllUnits
	}

	formatter := &Conv{Decimals: dm.Decimals}
	out := formatter.formatTarget(result, units)
	if dm.Brief {
		out = shrinkPeriod(out)
	}
	return strings.TrimSpace(out), nil
}

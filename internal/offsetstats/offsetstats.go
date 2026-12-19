// Package offsetstats computes summary statistics over sorted int64 offsets,
// such as nanoseconds since midnight or since the earliest of several
// instants. It knows nothing about parsing or formatting dates. Unroll turns
// offsets on a repeating cycle, such as a 24-hour clock, into one continuous
// range so that the same statistics apply to them.
package offsetstats

import (
	"math"
	"math/big"
)

// Summary holds the statistics of a list of offsets, in the offsets' unit.
// Mean and Median are rounded down when they fall between two units. StdDev
// is the sample standard deviation (dividing by n-1), and is zero for a
// single offset.
type Summary struct {
	Min    int64
	Max    int64
	Mean   int64
	Median int64
	StdDev float64
}

// Summarize computes the statistics of offsets, which must be non-empty,
// non-negative, and sorted in ascending order. Sums are kept in big.Int
// because both they and the squares can overflow int64.
func Summarize(offsets []int64) Summary {
	count := len(offsets)
	sum, sumSquares := new(big.Int), new(big.Int)
	value, square := new(big.Int), new(big.Int)
	for _, offset := range offsets {
		value.SetInt64(offset)
		sum.Add(sum, value)
		sumSquares.Add(sumSquares, square.Mul(value, value))
	}
	n := big.NewInt(int64(count))
	return Summary{
		Min:    offsets[0],
		Max:    offsets[count-1],
		Mean:   new(big.Int).Div(sum, n).Int64(),
		Median: median(offsets),
		StdDev: sampleStdDev(n, sum, sumSquares),
	}
}

// median returns the middle offset, or the midpoint of the middle two
func median(offsets []int64) int64 {
	middle := len(offsets) / 2
	if len(offsets)%2 == 1 {
		return offsets[middle]
	}
	low, high := offsets[middle-1], offsets[middle]
	return low + (high-low)/2
}

// sampleStdDev returns sqrt((n*sumSquares - sum*sum) / (n*(n-1))); the
// numerator and denominator are exact, so only the final steps round
func sampleStdDev(n, sum, sumSquares *big.Int) float64 {
	one := big.NewInt(1)
	if n.Cmp(one) <= 0 {
		return 0
	}
	numerator := new(big.Int).Mul(n, sumSquares)
	numerator.Sub(numerator, new(big.Int).Mul(sum, sum))
	denominator := new(big.Int).Sub(n, one)
	denominator.Mul(denominator, n)
	variance, _ := new(big.Float).Quo(new(big.Float).SetInt(numerator), new(big.Float).SetInt(denominator)).Float64()
	return math.Sqrt(variance)
}

// Unroll cuts a repeating cycle at the point that gives the offsets the
// smallest variance, and returns them as one ascending range. Offsets before
// the cut move forward by one period, so results can reach 2*period and must
// be wrapped with % period to become positions on the cycle again.
//
// offsets must be sorted, with every value from 0 up to but not including
// period. When several cuts tie, the one at the earliest offset wins. The
// input is not modified.
//
// For example, 00:10 and 23:50 on a 24-hour clock unroll to 23:50 and 24:10,
// whose mean is 24:00, or midnight.
func Unroll(offsets []int64, period int64) []int64 {
	cut := smallestVarianceCut(offsets, period)
	unrolled := make([]int64, 0, len(offsets))
	unrolled = append(unrolled, offsets[cut:]...)
	for _, offset := range offsets[:cut] {
		unrolled = append(unrolled, offset+period)
	}
	return unrolled
}

// smallestVarianceCut returns how many leading offsets must move forward by
// one period to minimize the variance.
//
// It compares n*sum(x*x) - sum(x)*sum(x), which orders lists of equal length
// exactly as their variances do. Moving one offset x forward by a period p
// changes that value by p * (n*(2x+p) - 2*sum - p), where sum is the total
// before the move, so every cut is checked in a single pass. The constant
// factor p does not affect the comparison and is left out.
func smallestVarianceCut(offsets []int64, period int64) int {
	n, p := big.NewInt(int64(len(offsets))), big.NewInt(period)
	sum := new(big.Int)
	value := new(big.Int)
	for _, offset := range offsets {
		sum.Add(sum, value.SetInt64(offset))
	}

	cut := 0
	current, smallest := new(big.Int), new(big.Int)
	change := new(big.Int)
	for i, offset := range offsets {
		change.SetInt64(2*offset + period)
		change.Mul(change, n)
		change.Sub(change, sum)
		change.Sub(change, sum)
		change.Sub(change, p)
		current.Add(current, change)
		sum.Add(sum, p)
		if current.Cmp(smallest) < 0 {
			smallest.Set(current)
			cut = i + 1
		}
	}
	return cut
}

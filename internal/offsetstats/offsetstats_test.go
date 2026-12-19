// offsetstats_test.go checks the summary statistics and the choice of where
// to cut a repeating cycle. Both are compared with slow, direct reference
// versions on random lists from a fixed seed, and with hand-worked cases for
// ties, single values, and sums that overflow int64.
package offsetstats

import (
	"math"
	"math/big"
	"math/rand"
	"slices"
	"testing"
)

const (
	second = int64(1_000_000_000)
	minute = 60 * second
	hour   = 60 * minute
	day    = 24 * hour
)

// spreadOf returns n*sum(x*x) - sum(x)*sum(x) computed directly
func spreadOf(offsets []int64) *big.Int {
	sum, squares := new(big.Int), new(big.Int)
	for _, offset := range offsets {
		value := big.NewInt(offset)
		sum.Add(sum, value)
		squares.Add(squares, new(big.Int).Mul(value, value))
	}
	squares.Mul(squares, big.NewInt(int64(len(offsets))))
	return squares.Sub(squares, sum.Mul(sum, sum))
}

// slowUnroll tries every cut from scratch
func slowUnroll(offsets []int64, period int64) []int64 {
	var best []int64
	for cut := range offsets {
		candidate := slices.Clone(offsets[cut:])
		for _, offset := range offsets[:cut] {
			candidate = append(candidate, offset+period)
		}
		if best == nil || spreadOf(candidate).Cmp(spreadOf(best)) < 0 {
			best = candidate
		}
	}
	return best
}

func TestUnrollMatchesSlowVersion(t *testing.T) {
	random := rand.New(rand.NewSource(1))
	// coarse steps produce duplicate values and tied cuts
	steps := []int64{6 * hour, hour, 15 * minute, second, 1}
	for i := 0; i < 20000; i++ {
		step := steps[i%len(steps)]
		offsets := make([]int64, 1+random.Intn(12))
		for j := range offsets {
			offsets[j] = random.Int63n(day/step) * step
		}
		slices.Sort(offsets)
		before := slices.Clone(offsets)
		got, want := Unroll(offsets, day), slowUnroll(offsets, day)
		if !slices.Equal(got, want) {
			t.Fatalf("Unroll(%v) = %v, want %v", offsets, got, want)
		}
		if !slices.Equal(offsets, before) {
			t.Fatalf("Unroll modified its input: %v became %v", before, offsets)
		}
	}
}

func TestUnroll(t *testing.T) {
	tests := []struct {
		name    string
		offsets []int64
		want    []int64
	}{
		{name: "single", offsets: []int64{5 * hour}, want: []int64{5 * hour}},
		{name: "across midnight", offsets: []int64{10 * minute, day - 10*minute}, want: []int64{day - 10*minute, day + 10*minute}},
		{name: "around noon", offsets: []int64{12*hour - minute, 12 * hour}, want: []int64{12*hour - minute, 12 * hour}},
		{name: "tie uses the earliest", offsets: []int64{0, 6 * hour, 12 * hour, 18 * hour}, want: []int64{0, 6 * hour, 12 * hour, 18 * hour}},
		{name: "identical", offsets: []int64{hour, hour, hour}, want: []int64{hour, hour, hour}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Unroll(tt.offsets, day); !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSummarize(t *testing.T) {
	const largest = math.MaxInt64
	tests := []struct {
		name    string
		offsets []int64
		want    Summary
	}{
		{name: "single", offsets: []int64{7}, want: Summary{Min: 7, Max: 7, Mean: 7, Median: 7}},
		{name: "two", offsets: []int64{1, 4}, want: Summary{Min: 1, Max: 4, Mean: 2, Median: 2, StdDev: math.Sqrt(4.5)}},
		{name: "odd count", offsets: []int64{1, 2, 9}, want: Summary{Min: 1, Max: 9, Mean: 4, Median: 2, StdDev: math.Sqrt(19)}},
		{name: "even count", offsets: []int64{2, 4, 4, 4, 5, 5, 7, 9}, want: Summary{Min: 2, Max: 9, Mean: 5, Median: 4, StdDev: math.Sqrt(32.0 / 7)}},
		{name: "identical", offsets: []int64{3, 3, 3}, want: Summary{Min: 3, Max: 3, Mean: 3, Median: 3}},
		{name: "sum overflows int64", offsets: []int64{0, largest, largest, largest}, want: Summary{Min: 0, Max: largest, Mean: 6917529027641081855, Median: largest, StdDev: float64(largest) / 2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Summarize(tt.offsets)
			if math.Abs(got.StdDev-tt.want.StdDev) > 1e-9*math.Max(1, tt.want.StdDev) {
				t.Errorf("StdDev = %v, want %v", got.StdDev, tt.want.StdDev)
			}
			got.StdDev, tt.want.StdDev = 0, 0
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

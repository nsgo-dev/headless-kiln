package loottable

import (
	"math"
	"slices"
)

// percentDigits is the most decimals of a percentage PercentWeights keeps, and percentScale is 100% in units of that last decimal.
const (
	percentDigits = 6
	percentScale  = 100_000_000
)

// PercentWeights converts target percentages that add up to 100 into integer weights in the same ratios. With d the fewest decimals, at most 6, that write every percentage exactly, each weight is its percentage times 10^d, so percentages of up to 6 decimals convert exactly; finer ones are rounded at 6 decimals by largest remainder, so the weights still add up to 100%. The weights are then divided by their greatest common divisor. ok is false when a percentage rounds to no weight at all.
func PercentWeights(ps []float64) (weights []float64, ok bool) {
	d := percentDigits
	for k := 0; k <= percentDigits; k++ {
		if exactAt(ps, math.Pow10(k)) {
			d = k
			break
		}
	}
	scale := math.Pow10(d)
	target := int64(math.Round(100 * scale))
	units := make([]int64, len(ps))
	frac := make([]float64, len(ps))
	var sum int64
	for i, p := range ps {
		x := p * scale
		units[i] = int64(math.Floor(x + noise(x)))
		frac[i] = x - float64(units[i])
		sum += units[i]
	}
	// Largest remainder: the units the floors lost go to the largest fractions, the earliest entry first on ties; units they gained come back from the smallest.
	order := make([]int, len(ps))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		switch {
		case frac[a] > frac[b]:
			return -1
		case frac[a] < frac[b]:
			return 1
		}
		return 0
	})
	for k := 0; sum < target && k < len(order)*2; k++ {
		units[order[k%len(order)]]++
		sum++
	}
	for k := len(order) - 1; sum > target && k >= 0; k-- {
		if i := order[k]; units[i] > 1 {
			units[i]--
			sum--
		}
	}
	var g int64
	for _, u := range units {
		if u <= 0 {
			return nil, false
		}
		g = gcd(g, u)
	}
	weights = make([]float64, len(units))
	for i, u := range units {
		weights[i] = float64(u / g)
	}
	return weights, true
}

// exactAt reports whether every percentage times scale is an integer, up to floating-point noise.
func exactAt(ps []float64, scale float64) bool {
	for _, p := range ps {
		x := p * scale
		if math.Abs(x-math.Round(x)) > noise(x) {
			return false
		}
	}
	return true
}

// noise is how far a scaled percentage x may sit from an integer and still count as one: far below the 0.1 a further decimal adds at the largest scale, 10^8, and far above float64's error there.
func noise(x float64) float64 { return 1e-10 * max(1, math.Abs(x)) }

func gcd(a, b int64) int64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

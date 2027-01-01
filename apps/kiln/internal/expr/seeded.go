package expr

import (
	"fmt"
	"hash/fnv"
	"math"
)

// SeededFuncs are the functions Seeded provides.
var SeededFuncs = []string{"rand", "randint", "jitter"}

// Seeded returns rand(lo, hi), a number in [lo, hi); randint(lo, hi), an integer in [lo, hi]; and jitter(x, amount), x moved by up to amount either way. Each value depends only on seed, key (where the expression is written) and how many of these calls the expression made before it, so editing other lines of a file never moves it. The arithmetic is integer hashing plus exactly rounded float operations, so a value is the same on every architecture.
func Seeded(seed int64, key string) Func {
	base := keyHash(key)
	calls := uint64(0)
	return func(name string, args []float64) (float64, bool, error) {
		switch name {
		case "rand", "randint", "jitter":
		default:
			return 0, false, nil
		}
		if len(args) != 2 {
			return 0, true, fmt.Errorf("function %s expects 2 argument(s), got %d", name, len(args))
		}
		u := unit(base, seed, calls)
		calls++
		a, b := args[0], args[1]
		switch name {
		case "rand":
			if b < a {
				return 0, true, fmt.Errorf("rand(%g, %g): hi is below lo", a, b)
			}
			return a + float64(u*(b-a)), true, nil
		case "randint":
			if a != math.Trunc(a) || b != math.Trunc(b) || b < a {
				return 0, true, fmt.Errorf("randint(%g, %g) needs integers lo <= hi", a, b)
			}
			return math.Min(b, a+math.Floor(float64(u*(b-a+1)))), true, nil
		default:
			if b < 0 {
				return 0, true, fmt.Errorf("jitter(%g, %g): amount is negative", a, b)
			}
			return a + float64(float64(2*u-1)*b), true, nil
		}
	}
}

// Unit is the nth number in [0, 1) that key draws with seed, the same on every machine.
func Unit(key string, seed int64, n uint64) float64 { return unit(keyHash(key), seed, n) }

func keyHash(key string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(key))
	return h.Sum64()
}

// unit maps (base, seed, call) to a number in [0, 1) through a SplitMix64 finaliser.
func unit(base uint64, seed int64, call uint64) float64 {
	x := base ^ uint64(seed)*0x9e3779b97f4a7c15 ^ (call+1)*0xd1b54a32d192ed03
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	return float64(x>>11) * 0x1p-53
}

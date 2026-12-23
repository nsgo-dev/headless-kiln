package gnstring

import (
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The nodes' data type setting, stored in custom1 as a socket type.
const dataInt = 6

// valueToString writes Value as text: a float with Decimals digits after the point, rounded to the nearest with ties to even, infinities as the largest finite float; an integer in Base 2 to 36, nothing for another base, its digits padded with zeros to Padding characters with the sign.
func valueToString(x *gn.Exec) error {
	if x.Prop("custom1") == dataInt {
		vs, err := x.Fields(gn.TInt, "Value", "Base", "Padding")
		if err != nil {
			return err
		}
		x.SetField("String", gn.Map("value to string", vs, gn.TString, func(c *gn.Call, i int) {
			c.Out(0).SetStr(i, intString(int64(c.Int(0, i)), int(c.Int(1, i)), int(c.Int(2, i))))
		}))
		return nil
	}
	v, err := x.Field("Value", gn.TFloat)
	if err != nil {
		return err
	}
	dec, err := x.Field("Decimals", gn.TInt)
	if err != nil {
		return err
	}
	x.SetField("String", gn.Map("value to string", []*gn.Field{v, dec}, gn.TString, func(c *gn.Call, i int) {
		c.Out(0).SetStr(i, fixed(c.Float(0, i), max(int(c.Int(1, i)), 0)))
	}))
	return nil
}

// finite is v with infinities clamped to the largest finite float, as Blender writes them.
func finite(v float32) float64 {
	switch {
	case math.IsInf(float64(v), 1):
		return math.MaxFloat32
	case math.IsInf(float64(v), -1):
		return -math.MaxFloat32
	}
	return float64(v)
}

// fixed is v with dec digits after the point.
func fixed(v float32, dec int) string {
	if v != v {
		return "nan"
	}
	return strconv.FormatFloat(finite(v), 'f', dec, 64)
}

// intString is v in base, its digits padded with zeros so the whole is pad characters long.
func intString(v int64, base, pad int) string {
	if base < 2 || base > 36 {
		return ""
	}
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	digits := strconv.FormatInt(v, base)
	if n := pad - len(sign) - len(digits); n > 0 {
		digits = strings.Repeat("0", n) + digits
	}
	return sign + digits
}

// stringToValue reads the number String starts with and how many characters it takes: a float in the general format, or an integer in Base 2 to 36, with no sign but a minus. A string that does not start with a number, or a number out of range, gives 0 and a length of 0.
func stringToValue(x *gn.Exec) error {
	s, err := x.Field("String", gn.TString)
	if err != nil {
		return err
	}
	if x.Prop("custom1") == dataInt {
		base, err := x.Field("Base", gn.TInt)
		if err != nil {
			return err
		}
		outs := gn.Function("string to value", []*gn.Field{s, base}, []gn.Type{gn.TInt, gn.TInt}, func(c *gn.Call, i int) {
			v, n := parseInt(c.Str(0, i), int(c.Int(1, i)))
			c.Out(0).SetInt(i, v)
			c.Out(1).SetInt(i, int32(n))
		})
		x.SetField("Value", outs[0])
		x.SetField("Length", outs[1])
		return nil
	}
	outs := gn.Function("string to value", []*gn.Field{s}, []gn.Type{gn.TFloat, gn.TInt}, func(c *gn.Call, i int) {
		v, n := parseFloat(c.Str(0, i))
		c.Out(0).SetFloat(i, v)
		c.Out(1).SetInt(i, int32(n))
	})
	x.SetField("Value", outs[0])
	x.SetField("Length", outs[1])
	return nil
}

// parseInt reads the integer s starts with in base: an optional minus and the base's digits, letters in either case.
func parseInt(s string, base int) (int32, int) {
	if base < 2 || base > 36 {
		return 0, 0
	}
	n := 0
	if strings.HasPrefix(s, "-") {
		n = 1
	}
	start := n
	for n < len(s) && digitValue(s[n]) < base {
		n++
	}
	if n == start {
		return 0, 0
	}
	v, err := strconv.ParseInt(s[:n], base, 32)
	if err != nil {
		return 0, 0
	}
	return int32(v), n
}

func digitValue(b byte) int {
	switch {
	case b >= '0' && b <= '9':
		return int(b - '0')
	case b >= 'a' && b <= 'z':
		return int(b-'a') + 10
	case b >= 'A' && b <= 'Z':
		return int(b-'A') + 10
	}
	return 99
}

// parseFloat reads the float s starts with: an optional minus, then digits with an optional point and an exponent, or inf, infinity or nan in any case, nan with an optional parenthesised tail.
func parseFloat(s string) (float32, int) {
	n := 0
	neg := strings.HasPrefix(s, "-")
	if neg {
		n = 1
	}
	rest := strings.ToLower(s[n:])
	switch {
	case strings.HasPrefix(rest, "infinity"):
		return signed(float32(math.Inf(1)), neg), n + 8
	case strings.HasPrefix(rest, "inf"):
		return signed(float32(math.Inf(1)), neg), n + 3
	case strings.HasPrefix(rest, "nan"):
		m := n + 3
		if m < len(s) && s[m] == '(' {
			k := m + 1
			for k < len(s) && (isAlnum(s[k]) || s[k] == '_') {
				k++
			}
			if k < len(s) && s[k] == ')' {
				m = k + 1
			}
		}
		return float32(math.NaN()), m
	}
	digits := func(k int) int {
		for k < len(s) && s[k] >= '0' && s[k] <= '9' {
			k++
		}
		return k
	}
	k := digits(n)
	whole := k > n
	frac := false
	if k < len(s) && s[k] == '.' {
		j := digits(k + 1)
		frac = j > k+1
		if whole || frac {
			k = j
		}
	}
	if !whole && !frac {
		return 0, 0
	}
	if k < len(s) && (s[k] == 'e' || s[k] == 'E') {
		j := k + 1
		if j < len(s) && (s[j] == '+' || s[j] == '-') {
			j++
		}
		if e := digits(j); e > j {
			k = e
		}
	}
	v, err := strconv.ParseFloat(s[:k], 32)
	if err != nil || v == 0 && strings.ContainsAny(mantissa(s[n:k]), "123456789") {
		return 0, 0
	}
	return float32(v), k
}

// mantissa is number s without its exponent.
func mantissa(s string) string {
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		return s[:i]
	}
	return s
}

func signed(v float32, neg bool) float32 {
	if neg {
		return -v
	}
	return v
}

func isAlnum(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// shortest is v in the fewest digits that read back as v: fixed while its exponent is from -4 to 6, with a point and a zero after it when it is whole and point is set, and in scientific notation, with a two-digit exponent at least, otherwise.
func shortest(v float32, point bool) string {
	if v != v {
		return "nan"
	}
	e := strconv.FormatFloat(finite(v), 'e', -1, 32)
	sign := ""
	if strings.HasPrefix(e, "-") {
		sign, e = "-", e[1:]
	}
	at := strings.IndexByte(e, 'e')
	digits := strings.Replace(e[:at], ".", "", 1)
	exp, _ := strconv.Atoi(e[at+1:])
	if exp < -4 || exp >= 7 {
		return sign + e
	}
	if exp < 0 {
		return sign + "0." + strings.Repeat("0", -exp-1) + digits
	}
	if len(digits) <= exp+1 {
		whole := sign + digits + strings.Repeat("0", exp+1-len(digits))
		if point {
			whole += ".0"
		}
		return whole
	}
	return sign + digits[:exp+1] + "." + digits[exp+1:]
}

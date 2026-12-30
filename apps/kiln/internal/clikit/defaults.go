package clikit

import (
	"flag"
	"io"
	"math"
	"reflect"
	"regexp"
	"strconv"
	"strings"
)

// statedDefault finds a default a flag's usage states: "default 12", "defaults to 12", "12 by default", "quadratic (default)" and the 16 of "default the params file's, else 16".
var statedDefault = regexp.MustCompile(`\b(?:defaults?(?: to)?|else) ([^\s;)]+)|([^\s(;,]+) (?:by default|\(default\))`)

// DefaultText returns the default of f that kiln help and the command reference print after its usage: "" when it is the zero value of f's type, which flag.PrintDefaults leaves out too, when the usage states it already, or when it only marks a flag that was not given, as -1 and 0x0 do, and the usage says what applies then.
func DefaultText(f *flag.Flag) string {
	if f.DefValue == zeroText(f) || usageStatesDefault(f.Usage, f.DefValue) {
		return ""
	}
	return f.DefValue
}

// zeroText returns how the zero value of f's type prints.
func zeroText(f *flag.Flag) string {
	t := reflect.TypeOf(f.Value)
	zero := reflect.Zero(t)
	if t.Kind() == reflect.Pointer {
		zero = reflect.New(t.Elem())
	}
	return zero.Interface().(flag.Value).String()
}

// usageStatesDefault reports whether usage already says that the default is def, or, for a def that marks a flag not given, what applies then.
func usageStatesDefault(usage, def string) bool {
	for _, m := range statedDefault.FindAllStringSubmatch(usage, -1) {
		if sameValue(strings.Trim(m[1]+m[2], `"',.`), def) {
			return true
		}
	}
	switch def {
	case "-1", "0x0", "0s":
		return strings.Contains(usage, "default") && !strings.Contains(usage, "-1") && !strings.Contains(usage, "< 0")
	}
	return false
}

// sameValue reports whether a and b are the same text or the same number, such as 12.0 and 12, or 16/9 and 1.7777777777777777.
func sameValue(a, b string) bool {
	if a == b {
		return true
	}
	x, okX := number(a)
	y, okY := number(b)
	return okX && okY && math.Abs(x-y) <= 1e-9*math.Max(math.Abs(x), math.Abs(y))
}

// number reads s as a number or a fraction of two.
func number(s string) (float64, bool) {
	over, under, fraction := strings.Cut(s, "/")
	x, err := strconv.ParseFloat(over, 64)
	if err != nil || !fraction {
		return x, err == nil
	}
	y, err := strconv.ParseFloat(under, 64)
	return x / y, err == nil && y != 0
}

// printFlags writes the flags of fs to w as flag.PrintDefaults does, each with its DefaultText.
func printFlags(w io.Writer, fs *flag.FlagSet) {
	shown := flag.NewFlagSet(fs.Name(), flag.ContinueOnError)
	shown.SetOutput(w)
	fs.VisitAll(func(f *flag.Flag) {
		shown.Var(f.Value, f.Name, f.Usage)
		def := f.DefValue
		if DefaultText(f) == "" {
			def = zeroText(f)
		}
		shown.Lookup(f.Name).DefValue = def
	})
	shown.PrintDefaults()
}

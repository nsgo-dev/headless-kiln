package clikit

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// wholeNumber returns err, the flag package's parse error, with the flag as it can be written when a flag that counts was given a fraction, such as -fps 1.5, after writing that to fs's output. Any other error it returns as it is.
func wholeNumber(fs *flag.FlagSet, err error) error {
	quoted, ok := strings.CutPrefix(err.Error(), "invalid value ")
	if !ok {
		return err
	}
	value, e := strconv.QuotedPrefix(quoted)
	f := fs.Lookup(flagNamed(err.Error()))
	if e != nil || f == nil {
		return err
	}
	if value, e = strconv.Unquote(value); e != nil {
		return err
	}
	n, e := strconv.ParseFloat(value, 64)
	get, ok := f.Value.(flag.Getter)
	if e != nil || !ok || math.Abs(n) > 1e9 {
		return err
	}
	if _, ok := get.Get().(int); !ok {
		return err
	}
	n = math.Round(n)
	if n == 0 {
		n = 1
	}
	hint := fmt.Sprintf("it takes a whole number: -%s %g", f.Name, n)
	fmt.Fprintln(fs.Output(), hint)
	return fmt.Errorf("%w; %s", err, hint)
}

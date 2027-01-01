package clikit

import (
	"flag"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// wholeNumber returns err, the flag package's parse error, with the flag as it can be written when a flag that counts was given a fraction, such as -frames 1.5, after writing that to fs's output. Any other error it returns as it is.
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

// wholeRate returns args with a fraction given for -fps rounded to the nearest whole rate, which it writes to fs's output, when fs's -fps counts whole frames a second: a clip sampled at 8 frames a second instead of 7.5 keeps its length and its speed, and 29.97 is 30.
func wholeRate(fs *flag.FlagSet, args []string) []string {
	f := fs.Lookup("fps")
	if f == nil {
		return args
	}
	if get, ok := f.Value.(flag.Getter); !ok {
		return args
	} else if _, ok := get.Get().(int); !ok {
		return args
	}
	args = slices.Clone(args)
	for i, arg := range args {
		if arg == "--" {
			break
		}
		name, value, joined := strings.Cut(arg, "=")
		if name != "-fps" && name != "--fps" {
			continue
		}
		at := i
		if !joined {
			if at++; at == len(args) {
				break
			}
			value = args[at]
		}
		n, err := strconv.ParseFloat(value, 64)
		if _, e := strconv.ParseInt(value, 0, strconv.IntSize); e == nil || err != nil || !(n > 0 && n < 1e6) {
			continue
		}
		n = max(1, math.Round(n))
		fmt.Fprintf(fs.Output(), "-fps %s is taken as %g: frames a second are counted whole here\n", value, n)
		args[at] = strconv.Itoa(int(n))
		if joined {
			args[at] = name + "=" + args[at]
		}
	}
	return args
}

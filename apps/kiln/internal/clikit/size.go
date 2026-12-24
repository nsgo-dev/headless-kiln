package clikit

import (
	"flag"
	"fmt"
	"strconv"
	"strings"
)

// SizeFlag is a texture generator's -size N|WxH, the shorthand for the -width and -height it also takes.
type SizeFlag struct {
	fs       *flag.FlagSet
	w, h     *int
	min, max int
	raw      string
}

// AddSizeFlag defines -size N|WxH on fs for the -width and -height flags held in w and h, each side within min..max pixels (no upper bound when max is 0). Call Apply before reading w and h.
func AddSizeFlag(fs *flag.FlagSet, w, h *int, min, max int) *SizeFlag {
	s := &SizeFlag{fs: fs, w: w, h: h, min: min, max: max}
	usage := fmt.Sprintf("output size `N|WxH` in pixels, each side %d..%d, instead of -width and -height", min, max)
	if max == 0 {
		usage = fmt.Sprintf("output size `N|WxH` in pixels, each side at least %d, instead of -width and -height", min)
	}
	fs.StringVar(&s.raw, "size", "", usage)
	return s
}

// Apply writes -size, when given, into -width and -height. Giving -size together with -width or -height is a usage error, as is a side out of range.
func (s *SizeFlag) Apply() error {
	set := map[string]bool{}
	s.fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if !set["size"] {
		return nil
	}
	if set["width"] || set["height"] {
		return Usagef("-size sets both sides; give -size or -width and -height, not both")
	}
	w, h, err := ParseSize(s.raw)
	if err != nil {
		return Usagef("-size: %v", err)
	}
	for _, v := range []int{w, h} {
		if v < s.min || (s.max > 0 && v > s.max) {
			if s.max > 0 {
				return Usagef("-size sides must be between %d and %d, got %s", s.min, s.max, s.raw)
			}
			return Usagef("-size sides must be at least %d, got %s", s.min, s.raw)
		}
	}
	*s.w, *s.h = w, h
	return nil
}

// ParseSize reads N, for an N by N image, or WxH, in whole pixels.
func ParseSize(raw string) (w, h int, err error) {
	ws, hs, ok := strings.Cut(strings.ToLower(strings.TrimSpace(raw)), "x")
	if !ok {
		hs = ws
	}
	w, errW := strconv.Atoi(strings.TrimSpace(ws))
	h, errH := strconv.Atoi(strings.TrimSpace(hs))
	if errW != nil || errH != nil {
		return 0, 0, fmt.Errorf("want N or WxH with whole numbers, such as 512 or 1024x512, got %q", raw)
	}
	return w, h, nil
}

// Size is the -size N|WxH of a texture generator that has no -width and -height: W and H are its output's sides in pixels. A square-only Size, for a generator whose output must be N by N, rejects unequal sides with an error saying so.
type Size struct {
	W, H     int
	min, max int
	square   bool
}

// SizeVar defines -size N|WxH on fs, def by def pixels unless given, each side within min..max once Check runs.
func SizeVar(fs *flag.FlagSet, def, min, max int) *Size {
	s := &Size{W: def, H: def, min: min, max: max}
	fs.Var(s, "size", fmt.Sprintf("output size `N|WxH` in pixels, each side %d..%d", min, max))
	return s
}

// SquareSizeVar defines -size N on fs for a generator whose output must be square: WxH is accepted only when W equals H, and unequal sides fail with "square only".
func SquareSizeVar(fs *flag.FlagSet, def, min, max int) *Size {
	s := &Size{W: def, H: def, min: min, max: max, square: true}
	fs.Var(s, "size", fmt.Sprintf("output size `N` in pixels (%d..%d); square only", min, max))
	return s
}

// String is N for a square size and WxH otherwise.
func (s *Size) String() string {
	if s == nil {
		return ""
	}
	if s.W == s.H {
		return strconv.Itoa(s.W)
	}
	return fmt.Sprintf("%dx%d", s.W, s.H)
}

// Set reads N or WxH.
func (s *Size) Set(raw string) error {
	w, h, err := ParseSize(raw)
	if err != nil {
		return err
	}
	if s.square && w != h {
		return fmt.Errorf("square only: this generator draws an N by N image, so give -size N, got %s", raw)
	}
	s.W, s.H = w, h
	return nil
}

// Check returns a usage error when a side is outside min..max.
func (s *Size) Check() error {
	if s.W < s.min || s.W > s.max || s.H < s.min || s.H > s.max {
		return Usagef("-size must be between %d and %d, got %s", s.min, s.max, s)
	}
	return nil
}

// Range is the smallest and largest side Check accepts.
func (s *Size) Range() (min, max int) { return s.min, s.max }

// Square reports whether the size is square only.
func (s *Size) Square() bool { return s.square }

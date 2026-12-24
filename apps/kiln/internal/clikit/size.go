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

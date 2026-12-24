package clikit

import (
	"errors"
	"flag"
	"io"
	"strings"
	"testing"
)

// TestSizeFlag holds -size N|WxH to the -width and -height it stands for: N sets both sides, WxH each, an absent -size leaves them alone, and -size with -width or -height, a malformed size or a side out of range is a usage error.
func TestSizeFlag(t *testing.T) {
	for _, tc := range []struct {
		args       []string
		w, h       int
		wantErrSub string
	}{
		{args: nil, w: 256, h: 128},
		{args: []string{"-width", "100"}, w: 100, h: 128},
		{args: []string{"-size", "64"}, w: 64, h: 64},
		{args: []string{"-size", "96X48"}, w: 96, h: 48},
		{args: []string{"-size", "64", "-width", "32"}, wantErrSub: "not both"},
		{args: []string{"-height", "32", "-size", "64"}, wantErrSub: "not both"},
		{args: []string{"-size", "big"}, wantErrSub: "want N or WxH"},
		{args: []string{"-size", "64x"}, wantErrSub: "want N or WxH"},
		{args: []string{"-size", "8x64"}, wantErrSub: "between 16 and 1024"},
		{args: []string{"-size", "2048"}, wantErrSub: "between 16 and 1024"},
	} {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		w, h := 256, 128
		fs.IntVar(&w, "width", w, "")
		fs.IntVar(&h, "height", h, "")
		size := AddSizeFlag(fs, &w, &h, 16, 1024)
		if err := fs.Parse(tc.args); err != nil {
			t.Fatalf("%v: parse: %v", tc.args, err)
		}
		err := size.Apply()
		if tc.wantErrSub != "" {
			var ue *UsageError
			if !errors.As(err, &ue) || !strings.Contains(err.Error(), tc.wantErrSub) {
				t.Errorf("%v: err %v, want a usage error containing %q", tc.args, err, tc.wantErrSub)
			}
			continue
		}
		if err != nil || w != tc.w || h != tc.h {
			t.Errorf("%v: got %dx%d, %v; want %dx%d", tc.args, w, h, err, tc.w, tc.h)
		}
	}
}

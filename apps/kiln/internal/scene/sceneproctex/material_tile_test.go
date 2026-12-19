package sceneproctex

import (
	"testing"
)

func TestParseTextureSize(t *testing.T) {
	for _, tc := range []struct {
		in   string
		w, h int
		ok   bool
	}{
		{"512", 512, 512, true},
		{"4096", 4096, 4096, true},
		{"2048x512", 2048, 512, true},
		{" 64X4096 ", 64, 4096, true},
		{"8192", 0, 0, false},
		{"32", 0, 0, false},
		{"100x64", 0, 0, false},
		{"64x", 0, 0, false},
		{"big", 0, 0, false},
	} {
		w, h, err := ParseTextureSize(tc.in)
		if (err == nil) != tc.ok || w != tc.w || h != tc.h {
			t.Errorf("ParseTextureSize(%q) = %d, %d, %v", tc.in, w, h, err)
		}
	}
}

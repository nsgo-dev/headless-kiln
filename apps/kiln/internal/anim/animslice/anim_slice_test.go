package animslice

import (
	"testing"
)

func TestAnimSliceParseSplitErrors(t *testing.T) {
	bad := []string{
		"",
		"idle",
		":0-1",
		"idle:1-1",
		"idle:2-1",
		"idle:-1-2",
		"idle:a-b",
		"idle:0-1,",
	}
	for _, s := range bad {
		if _, err := ParseAnimSplitSpecs(s); err == nil {
			t.Errorf("ParseAnimSplitSpecs(%q) succeeded, expected error", s)
		}
	}
}

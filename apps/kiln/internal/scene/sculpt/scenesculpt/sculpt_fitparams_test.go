package scenesculpt

import (
	"testing"
)

func TestFormatSculptNumber(t *testing.T) {
	for v, want := range map[float64]string{0: "0", 0.1: "0.1", -0.0625: "-0.0625", 1e-4: "0.0001", 12: "12", 1234.5678: "1234.5678"} {
		if got := FormatSculptNumber(v); got != want {
			t.Errorf("FormatSculptNumber(%v) = %q, want %q", v, got, want)
		}
	}
}

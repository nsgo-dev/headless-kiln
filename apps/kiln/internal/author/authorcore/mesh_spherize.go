package authorcore

import (
	"fmt"
	"strings"
)

// ParseMeshSpherizeAxis validates and normalizes a single cylinder axis name.
func ParseMeshSpherizeAxis(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "x":
		return "x", nil
	case "y":
		return "y", nil
	case "z":
		return "z", nil
	default:
		return "", fmt.Errorf("meshspherize: axis %q must be x, y or z", s)
	}
}

func MsphCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

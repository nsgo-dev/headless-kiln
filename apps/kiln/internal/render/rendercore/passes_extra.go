package rendercore

import (
	"fmt"
)

// Mist pass falloff modes accepted by -mist-falloff.
const (
	MistFalloffQuadratic = "quadratic"
	MistFalloffLinear    = "linear"
)

// ValidateMistFalloff returns an error if falloff is not empty, "quadratic", or "linear".
func ValidateMistFalloff(falloff string) error {
	switch falloff {
	case "", MistFalloffQuadratic, MistFalloffLinear:
		return nil
	default:
		return fmt.Errorf("mist-falloff must be quadratic or linear, got %q", falloff)
	}
}

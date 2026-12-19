package kiln

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"

// Formats returns the canonical names of the authoring formats described by
// Spec and Schema: Kiln's own formats first, then NSGo Game's.
func Formats() []string {
	return authoruv.Formats()
}

// Spec returns the compact language reference `kiln spec <format>` prints.
// When format is empty, Spec returns the one-line-per-format index printed by
// `kiln spec`.
func Spec(format string) (string, error) {
	return authoruv.Spec(format)
}

// Specs returns a map from every format name in Formats() to its language
// reference, using the exact same generator as `kiln spec`.
func Specs() (map[string]string, error) {
	return authoruv.Specs()
}

// Schema returns the indented JSON Schema document `kiln schema <format>`
// writes. When format is empty, Schema returns the scene schema ("scene").
func Schema(format string) ([]byte, error) {
	return authoruv.Schema(format)
}

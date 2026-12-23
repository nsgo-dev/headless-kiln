package blendgeo

import "testing"

// TestStringNodes holds the string nodes, on strings that vary per point and constant ones, to Blender by the hash and length of each string they make.
func TestStringNodes(t *testing.T) { checkFixture(t, "strings/string_b52", nil) }

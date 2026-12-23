package blendgeo

import "testing"

// TestSimulationNodes holds simulation zones, stepped and read from bakes packed in the .blend and on disk, and Bake nodes to Blender's frame 24.
func TestSimulationNodes(t *testing.T) {
	checkFixture(t, "sim/sim_b52", func(string, string) float64 { return 1e-4 })
}

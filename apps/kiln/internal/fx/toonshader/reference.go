package toonshader

// RampU is the ramp coordinate every generated shader reads toon_ramp.png at for an unclamped N·L, as their ramp_u functions compute it: NSGo Game's toon shading remaps N·L so the first band edge falls at threshold and the last at 1 before banding it, and the pack's ramp changes band at U = k/bands, the edges NSGo Game's banding (render3d.ToonQuantizeBand) steps at.
func RampU(ndl float64, bands int, threshold float64) float64 {
	n := float64(max(bands, 2))
	return min(max(1/n+(ndl-threshold)*((n-1)/n)/max(1-threshold, 0.001), 0), 1)
}

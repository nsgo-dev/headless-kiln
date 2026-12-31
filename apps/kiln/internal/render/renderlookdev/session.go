// Package render turns a built scene into pixels on the NSGo software GPU, or on request on NSGo's headless hardware renderer: one Session per scene renders frames one after another on one device, with MSAA, integer supersampling and a guard against frames where nothing was drawn.
package renderlookdev

import (
	"time"
)

// Stats describes one rendered frame.
type Stats struct {
	// GPUReadbacks and GPULightSamples count path query batches and individual light samples evaluated by hardware.
	GPUReadbacks    int
	GPULightSamples uint64
	// SamplesTraced counts primary samples across adaptive passes.
	SamplesTraced uint64
	// SPP is how many samples a path-traced pixel got at most.
	SPP int
	// Width and Height are the output size; SS and MSAA are the supersampling factor and multisample count it was rendered with; FXAA reports whether the FXAA pass ran.
	Width, Height, SS, MSAA int
	FXAA                    bool
	FogShadowSamples        int
	// TotalItems, VisibleItems and CulledItems count draw items before and after culling.
	TotalItems, VisibleItems, CulledItems int
	// DrawCalls is the number of draw calls of the main pass plan.
	DrawCalls int
	// Triangles is the number of triangles submitted by the visible items and particles.
	Triangles uint64
	// Particles counts the live 3D particles drawn, and Emitters the particles3d emitters that could have drawn them: the scene's and those of Options.Particles3D.
	Particles, Emitters int
	// Elapsed is the wall time of the frame, from prepare to the downsampled image.
	Elapsed time.Duration
	// Device and Backend are the session's DeviceInfo.Device and DeviceInfo.Backend.
	Device, Backend string
	// TexelDensity is populated when Shading == ShadingTexelDensity.
	TexelDensity *TexelDensityStats
	// Overdraw is populated when Shading == ShadingOverdraw.
	Overdraw *OverdrawStats
}

package renderlookdev

import (
	"errors"
	"fmt"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// DefaultDenoiseMinAlbedo is the per-channel lower clamp applied to surface albedo when demodulating path-traced radiance into irradiance before filtering.
const DefaultDenoiseMinAlbedo float32 = 0.05

// DenoiseFilter names the filter a denoiser runs over path-traced radiance.
type DenoiseFilter string

const (
	// DenoiseFilterNetwork is the trained network of package denoisenet, which reads guides the path tracer records rather than the G-buffers of the other filters, so FilterRadiance does not run it. It is the default.
	DenoiseFilterNetwork DenoiseFilter = "network"
	// DenoiseFilterRegression is the collaborative first-order regression of RegressionFilterRadiance, guided by the À-Trous result.
	DenoiseFilterRegression DenoiseFilter = "regression"
	// DenoiseFilterATrous is the 5-level À-Trous edge-stopping wavelet filter of AtrousFilterRadiance alone.
	DenoiseFilterATrous DenoiseFilter = "atrous"
)

// DenoiseFilters lists the accepted filter names, the default first.
var DenoiseFilters = []DenoiseFilter{DenoiseFilterNetwork, DenoiseFilterRegression, DenoiseFilterATrous}

// ParseDenoiseFilter returns the filter named s, the default for an empty s.
func ParseDenoiseFilter(s string) (DenoiseFilter, error) {
	if s == "" {
		return DenoiseFilterNetwork, nil
	}
	for _, f := range DenoiseFilters {
		if string(f) == s {
			return f, nil
		}
	}
	return "", fmt.Errorf("denoise-filter must be %s, %s or %s, got %q", DenoiseFilterNetwork, DenoiseFilterRegression, DenoiseFilterATrous, s)
}

// DenoiseOptions configures the deterministic G-buffer guided denoiser.
type DenoiseOptions struct {
	// Filter selects the filter; empty means DenoiseFilterRegression.
	Filter DenoiseFilter
	// AlbedoDemodulation enables Cycles/OIDN-style albedo demodulation: divide shaded radiance by clamped surface albedo, filter pure irradiance, then multiply back by crisp albedo so fine texture detail survives low-SPP denoising.
	AlbedoDemodulation bool
	// MinAlbedo clamps the demodulation divisor per channel (defaults to DefaultDenoiseMinAlbedo when <= 0).
	MinAlbedo float32
	// GPU runs the filter on the hardware GPU; nil runs it on the CPU, deterministically.
	GPU *DenoiseGPU
}

// FilterRadiance runs filter over linear radiance src guided by the world-position, world-normal and object-ID G-buffers. It may overwrite src.
func FilterRadiance(filter DenoiseFilter, b *scenemodel.Built, src, posBuf, normBuf []math3d.Vec3, objBuf []uint32, w, h int) []math3d.Vec3 {
	if filter == DenoiseFilterATrous {
		return AtrousFilterRadiance(b, src, posBuf, normBuf, objBuf, w, h)
	}
	return RegressionFilterRadiance(b, src, posBuf, normBuf, objBuf, w, h)
}

// FilterRadianceOn runs FilterRadiance on g, or on the CPU, which never fails, when g is nil or the image is over g's limits (ErrDenoiseGPULimit).
func FilterRadianceOn(g *DenoiseGPU, filter DenoiseFilter, b *scenemodel.Built, src, posBuf, normBuf []math3d.Vec3, objBuf []uint32, w, h int) ([]math3d.Vec3, error) {
	if g != nil {
		out, err := g.Filter(filter, b, src, posBuf, normBuf, objBuf, w, h)
		if !errors.Is(err, ErrDenoiseGPULimit) {
			return out, err
		}
	}
	return FilterRadiance(filter, b, src, posBuf, normBuf, objBuf, w, h), nil
}

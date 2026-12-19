package renderlookdev

// DefaultDenoiseMinAlbedo is the per-channel lower clamp applied to surface albedo when demodulating path-traced radiance into irradiance before À-Trous filtering.
const DefaultDenoiseMinAlbedo float32 = 0.05

// DenoiseOptions configures the deterministic 5-level À-Trous edge-stopping wavelet denoiser.
type DenoiseOptions struct {
	// AlbedoDemodulation enables Cycles/OIDN-style albedo demodulation: divide shaded radiance by clamped surface albedo, filter pure irradiance, then multiply back by crisp albedo so fine texture detail survives low-SPP denoising.
	AlbedoDemodulation bool
	// MinAlbedo clamps the demodulation divisor per channel (defaults to DefaultDenoiseMinAlbedo when <= 0).
	MinAlbedo float32
}

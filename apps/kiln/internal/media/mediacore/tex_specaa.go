package mediacore

// Specular anti-aliasing bakes the normal detail a mip level averages away into its roughness, so a shiny normal-mapped surface keeps the blurrier highlight its bumps would give at a distance instead of shimmering between sharp ones.
//
// Variance comes from Toksvig's observation that the average of unit normals over a texel's footprint shortens as they spread: for the footprint average n̄ of mip 0's normals, σ² = (1 − |n̄|) / |n̄| (M. Toksvig, "Mipmapping Normal Maps", Journal of Graphics Tools 10(3), 2005). Unreal's composite texture (CompositeTextureMode, TextureCompressorModule.cpp) estimates its variance the same way.
//
// The variance is added in the GGX α² domain, α'² = min(1, α² + k·σ²) with α = roughness² (glTF's perceptual roughness) and k = 2·strength, as Kaplanyan, Hill, Patney and Lefohn derive for filtering a normal distribution into a GGX lobe, whose slope-space variance is α²/2 ("Filtering Distributions of Normals for Shading Antialiasing", HPG 2016); Filament's specular anti-aliasing (normalFiltering in its shading code) adds 2·variance to α² the same way, from screen-space normal derivatives instead of a texture.
//
// This combination is chosen over Toksvig's original Blinn-Phong exponent scaling, which does not map onto GGX, and over LEAN mapping, which needs second-moment textures no engine samples; it needs nothing at runtime but the adjusted roughness mips. Godot's importer (Image::generate_mipmap_roughness) estimates variance with a von Mises-Fisher fit instead and caps the increase; Toksvig's estimate is close to it for small spreads and is the one with a closed form the tests can check.

// SpecularAAOptions configures ApplySpecularAA.
type SpecularAAOptions struct {
	// Channel is the roughness channel of the mips: 0 red, 1 green (glTF metallic-roughness and ORM maps), 2 blue, 3 alpha.
	Channel int
	// Smoothness says the channel holds smoothness, 1 − roughness, as Unity's mask maps do.
	Smoothness bool
	// Strength scales the variance added to α²; 1 is the Kaplanyan-Hill weight.
	Strength float64
	// NormalScale multiplies the normal map's X and Y before normalising, as glTF's normalTexture.scale does when shading; 0 is 1.
	NormalScale float64
	// Wrap wraps footprints that cross a border, for tiling textures.
	Wrap bool
}

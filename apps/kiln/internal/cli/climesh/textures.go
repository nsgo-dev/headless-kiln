package climesh

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
)

// textureFlags are the -max-texture, -pow2, -texture-format, -jpeg-quality, -ktx2-mips and -specular-aa flags kiln mesh, kiln export and kiln glbopt share to shrink the images a .glb embeds.
type TextureFlags struct {
	maxSize int
	pow2    bool
	format  string
	quality int
	mips    bool
	specAA  bool
}

// textureReport is the JSON record of what the texture flags did to a .glb.
type TextureReport struct {
	Changed []scenecore2.TextureChange `json:"changed,omitempty"`
	Kept    []scenecore2.TextureSkip   `json:"kept,omitempty"`
	// SpecularAA lists each material with a metallic-roughness or normal texture under -specular-aa, with the reason when its roughness mips were not raised.
	SpecularAA []scenecore2.SpecularAAMaterial `json:"specularAA,omitempty"`
}

func (t *TextureFlags) Define(fs *flag.FlagSet) {
	fs.IntVar(&t.maxSize, "max-texture", 0, "downscale every texture the .glb embeds so its longer side is at most `pixels` (1-16384), renormalising normal maps (0 keeps sizes)")
	fs.BoolVar(&t.pow2, "pow2", false, "round each side of every texture the .glb embeds, after -max-texture, down to a power of two")
	fs.StringVar(&t.format, "texture-format", scenecore2.TextureFormatKeep, "`format` of the .glb's textures: keep; png; jpeg, which re-encodes opaque colour, metallic-roughness, occlusion and emissive maps at -jpeg-quality and keeps normal maps and images with alpha PNG; auto, which writes opaque base colour and emissive maps as JPEG and every other map as PNG; or ktx2, which writes every PNG and JPEG map as Basis Universal UASTC behind a required KHR_texture_basisu, sRGB for base colour and emissive and linear for data maps, each side rounded to a multiple of 4 (UASTC is the only codec: NSGo Game's encoder cannot write ETC1S, and the extension allows no BC, ETC2 or ASTC)")
	fs.IntVar(&t.quality, "jpeg-quality", 90, "`quality` (1-100) of the textures written as JPEG")
	fs.BoolVar(&t.mips, "ktx2-mips", true, "with -texture-format ktx2, write a full mip chain into each image")
	fs.BoolVar(&t.specAA, "specular-aa", false, "with -texture-format ktx2, raise the roughness of each metallic-roughness image's mips by the variance of its material's normal map (Toksvig), so shiny normal-mapped surfaces stop shimmering at a distance; materials whose two textures use different UVs or share an image with other uses are reported and left alone")
}

// options validates the flags for an output of format and returns what they ask for.
func (t *TextureFlags) Options(format string) (scenecore4.TextureCompactOptions, error) {
	f := strings.ToLower(strings.TrimSpace(t.format))
	switch f {
	case scenecore2.TextureFormatKeep, scenecore2.TextureFormatPNG, scenecore2.TextureFormatJPEG, scenecore2.TextureFormatAuto, scenecore2.TextureFormatKTX2:
	case "jpg":
		f = scenecore2.TextureFormatJPEG
	default:
		return scenecore4.TextureCompactOptions{}, clicore.Usagef("-texture-format must be keep, png, jpeg, auto or ktx2, got %q", t.format)
	}
	if t.maxSize < 0 || t.maxSize > 16384 {
		return scenecore4.TextureCompactOptions{}, clicore.Usagef("-max-texture must be between 1 and 16384 pixels, or 0 to keep sizes, got %d", t.maxSize)
	}
	if t.quality < 1 || t.quality > 100 {
		return scenecore4.TextureCompactOptions{}, clicore.Usagef("-jpeg-quality must be between 1 and 100, got %d", t.quality)
	}
	opts := scenecore4.TextureCompactOptions{MaxSize: t.maxSize, PowerOfTwo: t.pow2, Format: f, JPEGQuality: t.quality, KTX2Mipmaps: t.mips, SpecularAA: t.specAA}
	if t.specAA && (f != scenecore2.TextureFormatKTX2 || !t.mips) {
		return scenecore4.TextureCompactOptions{}, clicore.Usagef("-specular-aa needs -texture-format ktx2 with -ktx2-mips, since it rewrites the mip levels")
	}
	if opts.Active() && format != "glb" {
		return scenecore4.TextureCompactOptions{}, clicore.Usagef("-max-texture, -pow2 and -texture-format need a .glb output, which embeds its textures")
	}
	return opts, nil
}

// apply rewrites the textures of glb as opts asks, recording what changed in *rep.
func ApplyTextureOptions(glb []byte, opts scenecore4.TextureCompactOptions, rep **TextureReport) ([]byte, error) {
	if !opts.Active() {
		return glb, nil
	}
	out, changed, kept, specAA, err := scenecore7.CompactGLBTextures(glb, opts)
	if err != nil {
		return nil, err
	}
	*rep = &TextureReport{Changed: changed, Kept: kept, SpecularAA: specAA}
	return out, nil
}

// summary prints one line about the textures for the text output.
func (r *TextureReport) Summary(w io.Writer) {
	if r == nil {
		return
	}
	before, after := 0, 0
	for _, c := range r.Changed {
		before += c.BytesBefore
		after += c.BytesAfter
	}
	fmt.Fprintf(w, "textures: %d rewritten (%d -> %d bytes), %d kept\n", len(r.Changed), before, after, len(r.Kept))
	for _, m := range r.SpecularAA {
		name := fmt.Sprintf("material %d", m.Material)
		if m.Name != "" {
			name += " (" + m.Name + ")"
		}
		if m.Reason == "" {
			fmt.Fprintf(w, "specular AA: %s: roughness image %d raised from normal image %d\n", name, m.Roughness, m.Normal)
		} else {
			fmt.Fprintf(w, "specular AA: %s skipped: %s\n", name, m.Reason)
		}
	}
}

package cli

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// textureFlags are the -max-texture, -texture-format and -ktx2-mips flags kiln mesh, kiln export and kiln glbopt share to shrink the images a .glb embeds.
type textureFlags struct {
	maxSize int
	format  string
	mips    bool
}

// textureReport is the JSON record of what the texture flags did to a .glb.
type textureReport struct {
	Changed []scene.TextureChange `json:"changed,omitempty"`
	Kept    []scene.TextureSkip   `json:"kept,omitempty"`
}

func (t *textureFlags) define(fs *flag.FlagSet) {
	fs.IntVar(&t.maxSize, "max-texture", 0, "downscale every texture the .glb embeds so its longer side is at most `pixels` (16-16384), renormalising normal maps (0 keeps sizes)")
	fs.StringVar(&t.format, "texture-format", scene.TextureFormatKeep, "`format` of the .glb's textures: keep; png; jpeg, which re-encodes opaque colour, metallic-roughness, occlusion and emissive maps at quality 90 and keeps normal maps and images with alpha PNG; or ktx2, which writes every PNG and JPEG map as Basis Universal UASTC behind a required KHR_texture_basisu, sRGB for base colour and emissive and linear for data maps, each side rounded to a multiple of 4 (UASTC is the only codec: NSGo Game's encoder cannot write ETC1S, and the extension allows no BC, ETC2 or ASTC)")
	fs.BoolVar(&t.mips, "ktx2-mips", true, "with -texture-format ktx2, write a full mip chain into each image")
}

// options validates the flags for an output of format and returns what they ask for.
func (t *textureFlags) options(format string) (scene.TextureCompactOptions, error) {
	f := strings.ToLower(strings.TrimSpace(t.format))
	switch f {
	case scene.TextureFormatKeep, scene.TextureFormatPNG, scene.TextureFormatJPEG, scene.TextureFormatKTX2:
	case "jpg":
		f = scene.TextureFormatJPEG
	default:
		return scene.TextureCompactOptions{}, usagef("-texture-format must be keep, png, jpeg or ktx2, got %q", t.format)
	}
	if t.maxSize != 0 && (t.maxSize < 16 || t.maxSize > 16384) {
		return scene.TextureCompactOptions{}, usagef("-max-texture must be between 16 and 16384 pixels, got %d", t.maxSize)
	}
	opts := scene.TextureCompactOptions{MaxSize: t.maxSize, Format: f, KTX2Mipmaps: t.mips}
	if opts.Active() && format != "glb" {
		return scene.TextureCompactOptions{}, usagef("-max-texture and -texture-format need a .glb output, which embeds its textures")
	}
	return opts, nil
}

// apply rewrites the textures of glb as opts asks, recording what changed in *rep.
func applyTextureOptions(glb []byte, opts scene.TextureCompactOptions, rep **textureReport) ([]byte, error) {
	if !opts.Active() {
		return glb, nil
	}
	out, changed, kept, err := scene.CompactGLBTextures(glb, opts)
	if err != nil {
		return nil, err
	}
	*rep = &textureReport{Changed: changed, Kept: kept}
	return out, nil
}

// summary prints one line about the textures for the text output.
func (r *textureReport) summary(w io.Writer) {
	if r == nil {
		return
	}
	before, after := 0, 0
	for _, c := range r.Changed {
		before += c.BytesBefore
		after += c.BytesAfter
	}
	fmt.Fprintf(w, "textures: %d rewritten (%d -> %d bytes), %d kept\n", len(r.Changed), before, after, len(r.Kept))
}

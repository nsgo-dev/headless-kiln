package animimpostor

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/impostorshader"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

// ShaderDir and MaterialFile name the directory of the runtime shaders and the NSGo Game material file Write gives the scene, relative to its directory.
const (
	ShaderDir    = "shaders"
	MaterialFile = "impostor.material.yaml"
)

// ShaderParams returns the constants r's runtime shaders embed: its views, cell framing, atlas packing and clips, with the bounds sphere relative to the card's pivot, clipping alpha below alphaCutoff and, for yaw views, blending the two nearest when blend is set.
func (r *Result) ShaderParams(alphaCutoff float64, blend bool) impostorshader.AnimParams {
	m := r.Meta
	p := impostorshader.AnimParams{
		Params: impostorshader.Params{
			Center:      [3]float64{m.Bounds.Center[0] - m.Pivot.World[0], m.Bounds.Center[1] - m.Pivot.World[1], m.Bounds.Center[2] - m.Pivot.World[2]},
			Radius:      m.Bounds.Radius,
			DepthNear:   -m.Bounds.Radius,
			DepthFar:    m.Bounds.Radius,
			HasNormal:   len(r.Normal) > 0,
			HasDepth:    len(r.Depth) > 0,
			AlphaCutoff: alphaCutoff,
		},
		Layout:      m.Layout,
		Elevation:   m.Elevation,
		BlendViews:  blend,
		CellSize:    [2]float64{m.Cell.WorldWidth, m.Cell.WorldHeight},
		CellPivot:   m.Cell.Pivot,
		CellPixels:  [2]int{m.Cell.Width, m.Cell.Height},
		AtlasPixels: [2]int{m.Atlas.Width, m.Atlas.Height},
		ViewCols:    m.Atlas.ViewCols,
		ViewRows:    m.Atlas.ViewRows,
		BlockCols:   m.Atlas.BlockCols,
		BlockRows:   m.Atlas.BlockRows,
		Pages:       m.Atlas.Pages,
	}
	if p.HasNormal {
		p.NormalSpace = mediatexdelight.ImpostorNormalSpaceTangent
	}
	if m.Layout == LayoutYaw {
		p.Views = len(m.Views)
	} else {
		p.Grid, p.Hemi = m.Grid, m.Layout == LayoutHemi
	}
	for _, c := range m.Clips {
		p.Clips = append(p.Clips, impostorshader.AnimClip{FirstFrame: c.FirstFrame, Frames: c.Frames, FPS: c.FPS, Loop: c.Loop})
	}
	return p
}

// materialYAML returns the NSGo Game material file drawing the card with the WGSL shader at shader, its params at their defaults and the atlas pages named in m.Atlas as its textures.
func materialYAML(m *Metadata, shader string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "type: material\nversion: 1\nname: Animated impostor\nshader: %s\ndoubleSided: true\nfilter: linear\nrepeat: false\nparams:\n  float:\n", filepath.ToSlash(shader))
	fmt.Fprintf(&b, "    %s: 0\n    %s: 1\n    %s: 0\n    %s: 0\n  texture:\n", impostorshader.ParamClip, impostorshader.ParamSpeed, impostorshader.ParamTime, impostorshader.ParamTimeOffset)
	textures := map[string]string{}
	for kind, pages := range map[string][]string{"albedo": m.Atlas.Albedo, "normal": m.Atlas.Normal, "depth": m.Atlas.Depth} {
		for p, name := range pages {
			textures[impostorshader.AnimWGSLTexture(kind, p)] = name
		}
	}
	// Material files list params in sorted key order.
	for _, k := range slices.Sorted(maps.Keys(textures)) {
		fmt.Fprintf(&b, "    %s: %s\n", k, textures[k])
	}
	return b.String()
}

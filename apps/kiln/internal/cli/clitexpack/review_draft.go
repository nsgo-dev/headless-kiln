package clitexpack

import (
	"math"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/review"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// sculptFlags are the flags of kiln sculpt that kiln review builds a sculpt with: its maps are this many texels wide, or as it picks for 0, and baked on device. An empty one is the CPU, which gives the same bytes on every machine, and for a draft, which is only looked at, the GPU where there is one.
func sculptFlags(maps int, device string, draft bool) []string {
	var flags []string
	if maps > 0 {
		flags = append(flags, "-color-texture", strconv.Itoa(maps), "-normal-map", strconv.Itoa(maps))
	}
	if draft {
		flags = append(flags, "-draft")
	}
	if draft && device == "" {
		device = rendercore.DeviceAuto
	}
	if device != "" {
		flags = append(flags, "-device", device)
	}
	return flags
}

// draftUnsaid are the findings of kiln check about a mesh itself, which a draft leaves to the full build: its own mesh is not handed in.
var draftUnsaid = []string{diag.CodeAssetTopology, diag.CodeAssetNotWatertight}

// blurred reports whether a close-up of a place among spots, tile pixels wide, would stretch a texel of the maps of the draft b over more than draftBlur pixels. The other spots show a part of the model that the draft sized its maps for.
func blurred(b *scenemodel.Built, spots []review.Spot, tile int) bool {
	type patch struct{ area, texels float64 }
	near := make([]patch, len(spots))
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil {
			continue
		}
		world := d.Node.WorldMatrix()
		for i := range d.Parts {
			p := &d.Parts[i]
			tex := p.Material.BaseColorTexture
			if tex == nil || tex.Image == nil || len(p.Mesh.UVs) < len(p.Mesh.Positions) {
				continue
			}
			size := tex.Image.Bounds().Size()
			if size.X != draftMaps {
				continue
			}
			for t := 0; t+2 < len(p.Mesh.Indices); t += 3 {
				var at [3]math3d.Vec3
				var uv [3]math3d.Vec2
				for k := range 3 {
					v := p.Mesh.Indices[t+k]
					at[k], uv[k] = world.TransformPoint(p.Mesh.Positions[v]), p.Mesh.UVs[v]
				}
				mid := at[0].Add(at[1]).Add(at[2]).Scale(1. / 3)
				reach := max(at[0].Sub(mid).Len(), at[1].Sub(mid).Len(), at[2].Sub(mid).Len())
				for s := range spots {
					if spots[s].Place == 0 || mid.Sub(spots[s].At).Len() > spots[s].Radius+reach {
						continue
					}
					near[s].area += float64(at[1].Sub(at[0]).Cross(at[2].Sub(at[0])).Len()) / 2
					near[s].texels += math.Abs(float64((uv[1].X-uv[0].X)*(uv[2].Y-uv[0].Y)-(uv[2].X-uv[0].X)*(uv[1].Y-uv[0].Y))) / 2 * float64(size.X*size.Y)
				}
			}
		}
	}
	for s, n := range near {
		if n.area > 0 && float64(tile)/float64(2*spots[s].Radius) > draftBlur*math.Sqrt(n.texels/n.area) {
			return true
		}
	}
	return false
}

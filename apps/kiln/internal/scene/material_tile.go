package scene

import (
	"context"
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// DefaultTileSize is the metres one repeat of a tileable material covers across its width on a model when nothing sets it.
const DefaultTileSize = 1.0

// TileRepeat returns the metres one repeat of a width x height texture covers along U and V when tileSize metres span its width, so texels stay square on a non-square texture.
func TileRepeat(tileSize float64, width, height int) [2]float64 {
	return [2]float64{tileSize, tileSize * float64(height) / float64(width)}
}

// TileProjectUV box-projects every triangle of m, positioned by world, onto the axis plane its face normal leans toward most, in repeats of tile metres along U and V. Each face reads unmirrored from outside with the image's top toward +Y on walls and toward -Z on floors and ceilings, so one texture runs on at one scale across every part it is projected onto. The UVs are per corner, for applyUnwrappedUV to split vertices where faces turn to another plane.
func TileProjectUV(m render3d.Mesh, world math3d.Mat4, tile [2]float64) lightbake.UnwrapResult {
	indexed := len(m.Indices) >= 3
	tris := len(m.Positions) / 3
	if indexed {
		tris = len(m.Indices) / 3
	}
	uv := make([]math3d.Vec2, tris*3)
	var p [3]math3d.Vec3
	for t := range tris {
		for k := range 3 {
			i := t*3 + k
			if indexed {
				i = int(m.Indices[i])
			}
			p[k] = math3d.Vec3{}
			if i < len(m.Positions) {
				p[k] = world.TransformPoint(m.Positions[i])
			}
		}
		n := p[1].Sub(p[0]).Cross(p[2].Sub(p[0]))
		ax, ay, az := math.Abs(float64(n.X)), math.Abs(float64(n.Y)), math.Abs(float64(n.Z))
		for k, q := range p {
			x, y, z := float64(q.X), float64(q.Y), float64(q.Z)
			var u, v float64
			switch {
			case ax >= ay && ax >= az:
				u, v = -z*sign(float64(n.X)), -y
			case ay >= az:
				u, v = x, z*sign(float64(n.Y))
			default:
				u, v = x*sign(float64(n.Z)), -y
			}
			uv[t*3+k] = math3d.Vec2{X: float32(u / tile[0]), Y: float32(v / tile[1])}
		}
	}
	return lightbake.UnwrapResult{UV2: uv, PerCorner: true}
}

func sign(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

// ApplyTiledProcTex puts res on every part of b. With tileSize > 0 every part gets world-scale box-projected UVs (TileProjectUV) at tileSize metres per repeat across the texture's width, replacing any UVs it had, and repeating samplers. With 0 the texture stretches once over the part's UVs, unwrapped into charts packed for an atlas of atlasSize texels (res's width when 0) on parts without them, and samples repeat only when repeat is set.
func ApplyTiledProcTex(ctx context.Context, b *scenemodel.Built, res *ProcTexResult, name string, tileSize float64, atlasSize int, repeat bool) error {
	switch {
	case tileSize > 0:
		if _, err := ApplyMeshModifiersCtx(ctx, b, MeshProcessOptions{UnwrapUV: true, UVTile: TileRepeat(tileSize, res.Width, res.Height)}); err != nil {
			return err
		}
		repeat = true
	case builtNeedsUVs(b):
		if atlasSize == 0 {
			atlasSize = res.Width
		}
		if _, err := ApplyMeshModifiersCtx(ctx, b, MeshProcessOptions{UnwrapUV: true, UnwrapAtlasSize: atlasSize, UnwrapAtlasMax: max(atlasSize, 2048)}); err != nil {
			return err
		}
	}
	return ApplyProcTexToBuilt(b, res, name, repeat)
}

// builtNeedsUVs reports whether any part of b with vertices lacks one UV per vertex.
func builtNeedsUVs(b *scenemodel.Built) bool {
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			if len(m.Positions) > 0 && len(m.UVs) != len(m.Positions) {
				return true
			}
		}
	}
	return false
}

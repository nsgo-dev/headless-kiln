package scene

import (
	"context"
	"fmt"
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
	pr, _ := boxProject(m, world)
	uv := make([]math3d.Vec2, len(pr))
	for i, q := range pr {
		uv[i] = math3d.Vec2{X: float32(q[0] / tile[0]), Y: float32(q[1] / tile[1])}
	}
	return lightbake.UnwrapResult{UV2: uv, PerCorner: true}
}

// TrimBand is one strip of a trim sheet as faces map onto it: V0 to V1 is its band in texture coordinates, and Aspect the sheet's width over the strip's height in texels.
type TrimBand struct {
	V0, V1, Aspect float64
}

// TrimProjectUV box-projects m's triangles as TileProjectUV does and maps each axis plane's faces onto band: their V extent spans the band once, and U repeats the strip at its own aspect, so a 10 cm skirting board and a 1 m beam both show the whole strip across their height without stretching it.
func TrimProjectUV(m render3d.Mesh, world math3d.Mat4, band TrimBand) lightbake.UnwrapResult {
	pr, plane := boxProject(m, world)
	var lo, hi [6]float64
	for i := range lo {
		lo[i], hi[i] = math.Inf(1), math.Inf(-1)
	}
	for i, q := range pr {
		pl := plane[i/3]
		lo[pl], hi[pl] = min(lo[pl], q[1]), max(hi[pl], q[1])
	}
	uv := make([]math3d.Vec2, len(pr))
	for i, q := range pr {
		pl := plane[i/3]
		e := hi[pl] - lo[pl]
		if e <= 1e-9 {
			uv[i] = math3d.Vec2{X: float32(q[0]), Y: float32((band.V0 + band.V1) / 2)}
			continue
		}
		uv[i] = math3d.Vec2{X: float32(q[0] / (e * band.Aspect)), Y: float32(band.V0 + (q[1]-lo[pl])/e*(band.V1-band.V0))}
	}
	return lightbake.UnwrapResult{UV2: uv, PerCorner: true}
}

// boxProject returns each triangle corner of m, positioned by world, projected in metres onto the axis plane its triangle faces most (see TileProjectUV), and each triangle's plane: 0 and 1 for +X and -X, 2 and 3 for Y, 4 and 5 for Z.
func boxProject(m render3d.Mesh, world math3d.Mat4) ([][2]float64, []int) {
	indexed := len(m.Indices) >= 3
	tris := len(m.Positions) / 3
	if indexed {
		tris = len(m.Indices) / 3
	}
	uv := make([][2]float64, tris*3)
	plane := make([]int, tris)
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
		var axis int
		var s float64
		switch {
		case ax >= ay && ax >= az:
			axis, s = 0, sign(float64(n.X))
		case ay >= az:
			axis, s = 1, sign(float64(n.Y))
		default:
			axis, s = 2, sign(float64(n.Z))
		}
		plane[t] = 2 * axis
		if s < 0 {
			plane[t]++
		}
		for k, q := range p {
			x, y, z := float64(q.X), float64(q.Y), float64(q.Z)
			switch axis {
			case 0:
				uv[t*3+k] = [2]float64{-z * s, -y}
			case 1:
				uv[t*3+k] = [2]float64{x, z * s}
			default:
				uv[t*3+k] = [2]float64{x * s, -y}
			}
		}
	}
	return uv, plane
}

func sign(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

// TileOptions sets how ApplyTiledProcTex lays a texture onto a model.
type TileOptions struct {
	// TileSize is the metres one repeat covers across the texture's width; 0 stretches one repeat over the UVs.
	TileSize float64
	// Strip names the trim sheet strip every part maps onto (TrimProjectUV) instead of tiling the whole texture.
	Strip string
	// AtlasSize is the texels the charts of a part without UVs are packed for at TileSize 0 (the texture's width when 0).
	AtlasSize int
	// Repeat makes the samplers repeat at TileSize 0; projected UVs always repeat.
	Repeat bool
}

// ApplyTiledProcTex puts res on every part of b. With a TileSize every part gets world-scale box-projected UVs (TileProjectUV) at that many metres per repeat across the texture's width, replacing any UVs it had, and repeating samplers; with a Strip, UVs that map every face onto the strip (TrimProjectUV). With neither the texture stretches once over the part's UVs, unwrapped into charts packed for an atlas of AtlasSize texels on parts without them.
func ApplyTiledProcTex(ctx context.Context, b *scenemodel.Built, res *ProcTexResult, name string, o TileOptions) error {
	tileSize, atlasSize, repeat := o.TileSize, o.AtlasSize, o.Repeat
	switch {
	case o.Strip != "":
		s, ok := res.Strip(o.Strip)
		if !ok {
			return fmt.Errorf("%s has no strip %q", res.Name, o.Strip)
		}
		// Half a texel in from each edge, so filtering stays inside the strip.
		inset := 0.5 / float64(res.Height)
		band := TrimBand{V0: s.V0 + inset, V1: s.V1 - inset, Aspect: float64(res.Width) / float64(s.Height)}
		if _, err := ApplyMeshModifiersCtx(ctx, b, MeshProcessOptions{UnwrapUV: true, UVTrim: &band}); err != nil {
			return err
		}
		repeat = true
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

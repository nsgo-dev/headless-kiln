package sceneassembly

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/garment"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// meshPiece is a piece cut from the model's own clothing to be drawn with the outfit: its triangles at rest in world space, each corner its own vertex with the weights it had.
type MeshPiece struct {
	Name    string       `json:"-" yaml:"-" xml:"-"`
	Pos     [][3]float64 `json:"-" yaml:"-" xml:"-"`
	Nrm     [][3]float64 `json:"-" yaml:"-" xml:"-"`
	Uv      [][2]float32
	Joints  [][4]uint16 `json:"-" yaml:"-" xml:"-"`
	Weights []math3d.Vec4
	Mat     garment.Material
}

// subdivide adds triangle ti, corners t of part p, to the piece split sp.sub times along each edge: positions, normals and weights blended across it, the UV of each new corner from sp.uvAt.
func (piece *MeshPiece) Subdivide(mp MvPart, p *scenemodel.Part, wm math3d.Mat4, t [3]int, ti int, sp ClothSplit) {
	n := sp.Sub
	type corner struct {
		pos, nrm [3]float64
		w        map[uint16]float64
	}
	var cs [3]corner
	for j, v := range t {
		cs[j].pos = mp.World[v]
		if v < len(p.Mesh.Normals) {
			if q, ok := scenecore3.NormalToWorld(wm, p.Mesh.Normals[v]); ok {
				cs[j].nrm = [3]float64{float64(q.X), float64(q.Y), float64(q.Z)}
			}
		}
		cs[j].w = map[uint16]float64{}
		if p.Skin != nil && v < len(p.Skin.Joints) {
			ws := p.Skin.Weights[v]
			for k, x := range [4]float32{ws.X, ws.Y, ws.Z, ws.W} {
				if x > 0 {
					cs[j].w[p.Skin.Joints[v][k]] += float64(x)
				}
			}
		}
	}
	at := func(i, j int) {
		b := [3]float64{float64(n-i-j) / float64(n), float64(i) / float64(n), float64(j) / float64(n)}
		var pos, nrm [3]float64
		w := map[uint16]float64{}
		for k := range 3 {
			pos = scenecore1.Add3(pos, scenesculpt.Scale3(cs[k].pos, b[k]))
			nrm = scenecore1.Add3(nrm, scenesculpt.Scale3(cs[k].nrm, b[k]))
			for jt, x := range cs[k].w {
				w[jt] += x * b[k]
			}
		}
		if l := scenecore4.Vec3Len(nrm); l > 0 {
			nrm = scenesculpt.Scale3(nrm, 1/l)
		}
		piece.Pos = append(piece.Pos, pos)
		piece.Nrm = append(piece.Nrm, nrm)
		piece.Uv = append(piece.Uv, sp.UvAt(ti, pos))
		if len(w) == 0 {
			piece.Joints = append(piece.Joints, [4]uint16{})
			piece.Weights = append(piece.Weights, math3d.Vec4{X: 1})
			return
		}
		js, ws := Top4Joints(w)
		piece.Joints = append(piece.Joints, js)
		piece.Weights = append(piece.Weights, ws)
	}
	for i := 0; i < n; i++ {
		for j := 0; i+j < n; j++ {
			at(i, j)
			at(i+1, j)
			at(i, j+1)
			if i+j+1 < n {
				at(i+1, j)
				at(i+1, j+1)
				at(i, j+1)
			}
		}
	}
}

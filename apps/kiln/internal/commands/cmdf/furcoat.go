package cmdf

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/furcoat"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// furCoatOptions are kiln fur's flags for -format glb, a coat on the model itself.
type furCoatOptions struct {
	furcoat.Options
	// materials, bones and bare are name patterns, and lengthMap the -length-map.
	materials, bones, bare []string
	lengthMap              string
	root, tip              *[3]float64
}

// FurCoat is one coat kiln fur grew: the mesh it joined, as one more primitive, and what it is made of.
type FurCoat struct {
	Node string `json:"node"`
	// Length is the longest the fur is asked to be, in metres.
	Length float64 `json:"length"`
	furcoat.Stats
}

// furCoats grows a coat on every mesh of src that takes fur and writes the model, its rig, shapes and clips with it, into a .glb.
func furCoats(src *furSource, o furCoatOptions, doc *FurResult) ([]byte, error) {
	b := src.sc.Built
	if o.Length == 0 {
		o.Length = furcoat.AutoLength(b)
	}
	type mesh struct {
		d      *scenemodel.Drawable
		shares [][]float64
		area   float64
	}
	var meshes []mesh
	total := 0.0
	boned := false
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) || (src.object != "" && d.Object != src.object) {
			continue
		}
		m := mesh{d: d, shares: make([][]float64, len(d.Parts))}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if furcoat.Shells(p) > 0 {
				return nil, clikit.Usagef("%s already wears a coat of fur; start from the model without it", src.in)
			}
			shares, err := o.shares(d, pi)
			if err != nil {
				return nil, err
			}
			name := p.SourceMaterialName()
			if name == "" {
				name = d.Node.Name
			}
			list := &doc.Bare
			if shares != nil {
				list, boned = &doc.Furry, true
			}
			if !slices.Contains(*list, name) {
				*list = append(*list, name)
			}
			m.shares[pi] = shares
			if shares != nil {
				m.area += partArea(p)
			}
		}
		if m.area > 0 {
			meshes, total = append(meshes, m), total+m.area
		}
	}
	if len(meshes) == 0 {
		switch {
		case len(o.bones) > 0 && !boned:
			return nil, clikit.Usagef("-bone %s moves no vertex of a furry part; kiln inspect lists the joints", strings.Join(o.bones, ","))
		case len(o.materials) > 0:
			return nil, clikit.Usagef("-material %s names none of the model's materials: %s", strings.Join(o.materials, ","), strings.Join(doc.Bare, ", "))
		}
		return nil, clikit.Usagef("every material looks bare (%s); name the furry ones with -material", strings.Join(doc.Bare, ", "))
	}
	budget := o.Triangles
	if budget == 0 {
		budget = furcoat.DefaultTriangles
	}
	for i, m := range meshes {
		oi := o.Options
		oi.Triangles = max(int(float64(budget)*m.area/total), 1)
		oi.Seed += int64(i)
		cover := func(pi, v int) furcoat.Cover {
			if m.shares[pi] == nil {
				return furcoat.Cover{}
			}
			return furcoat.Cover{Share: m.shares[pi][v], Root: o.root, Tip: o.tip}
		}
		st, err := furcoat.Grow(b, m.d, cover, oi)
		if errors.Is(err, furcoat.ErrBare) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("fur: %w", err)
		}
		doc.Coats = append(doc.Coats, FurCoat{Node: m.d.Node.Name, Length: oi.Length, Stats: st})
		doc.Shells = max(doc.Shells, st.Shells)
		doc.Triangles, doc.Vertices, doc.SourceTriangles, doc.Area = doc.Triangles+st.Triangles, doc.Vertices+st.Vertices, doc.SourceTriangles+st.SourceTriangles, doc.Area+st.Area
	}
	if len(doc.Coats) == 0 {
		return nil, fmt.Errorf("fur: %s: %w", src.in, furcoat.ErrBare)
	}
	glb, _, err := sceneexportglb.ExportGLB(b, scenefbx.ModelAnimations(b))
	if err != nil {
		return nil, fmt.Errorf("fur: export %s: %w", src.in, err)
	}
	return glb, nil
}

// shares is how long the fur of each vertex of part pi of d is, as a share of the length, or nil for a part without fur.
func (o *furCoatOptions) shares(d *scenemodel.Drawable, pi int) ([]float64, error) {
	p := &d.Parts[pi]
	name := p.SourceMaterialName()
	if name == "" {
		name = d.Node.Name
	}
	switch {
	case furcoat.Named(o.bare, name):
		return nil, nil
	case len(o.materials) > 0:
		if !furcoat.Named(o.materials, name) {
			return nil, nil
		}
	case furcoat.BareName(name) || furcoat.BareName(d.Node.Name) || furcoat.BareLook(&p.Material):
		return nil, nil
	}
	out := make([]float64, len(p.Mesh.Positions))
	for v := range out {
		out[v] = 1
	}
	if len(o.bones) > 0 {
		if d.Skin == nil || p.Skin == nil {
			return nil, nil
		}
		furry := make([]bool, len(d.Skin.Joints))
		for j, n := range d.Skin.Joints {
			furry[j] = n != nil && furcoat.Named(o.bones, n.Name)
		}
		moved := false
		for v := range out {
			w := p.Skin.Weights[v]
			sum := 0.0
			for k, x := range [4]float32{w.X, w.Y, w.Z, w.W} {
				if j := int(p.Skin.Joints[v][k]); j < len(furry) && furry[j] {
					sum += float64(x)
				}
			}
			out[v] = sum
			moved = moved || sum > 0
		}
		if !moved {
			return nil, nil
		}
	}
	if o.lengthMap != "" {
		var uvs [][2]float64
		if len(p.Mesh.UVs) == len(out) {
			for _, uv := range p.Mesh.UVs {
				uvs = append(uvs, [2]float64{float64(uv.X), float64(uv.Y)})
			}
		}
		var colors [][4]float64
		for _, vc := range [][]math3d.Vec4{p.VertexColors, p.Mesh.LinearColors} {
			if len(vc) == len(out) && colors == nil {
				for _, c := range vc {
					colors = append(colors, [4]float64{float64(c.X), float64(c.Y), float64(c.Z), float64(c.W)})
				}
			}
		}
		mask, err := furMask("length-map", o.lengthMap, uvs, colors)
		if err != nil {
			return nil, err
		}
		for v := range out {
			out[v] *= mask[v]
		}
	}
	return out, nil
}

// partArea is the area of p in its own space, by which meshes share the triangles of the fur.
func partArea(p *scenemodel.Part) float64 {
	sum := 0.0
	idx := p.Mesh.Indices
	for t := 0; t+2 < len(idx); t += 3 {
		a := p.Mesh.Positions[idx[t]]
		sum += float64(p.Mesh.Positions[idx[t+1]].Sub(a).Cross(p.Mesh.Positions[idx[t+2]].Sub(a)).Len()) / 2
	}
	return max(sum, math.SmallestNonzeroFloat64)
}

// names splits a comma-separated list of names.
func names(s string) []string {
	var out []string
	for _, n := range strings.Split(s, ",") {
		if n = strings.TrimSpace(n); n != "" {
			out = append(out, n)
		}
	}
	return out
}

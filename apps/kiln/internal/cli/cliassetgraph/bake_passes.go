package cliassetgraph

import (
	"bytes"
	"fmt"
	"image/png"
	"path"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// bakePassDoc is one file of a light pass: the same texels as the lightmap atlas it belongs to.
type bakePassDoc struct {
	Pass  string `json:"pass"`
	Atlas string `json:"atlas"`
	File  string `json:"file"`
}

// parseBakePasses reads the -passes list.
func parseBakePasses(spec string) (glossy, transmission bool, err error) {
	for _, name := range strings.Split(spec, ",") {
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "":
		case "glossy":
			glossy = true
		case "transmission":
			transmission = true
		default:
			return false, false, fmt.Errorf("unknown pass %q (valid: glossy, transmission)", strings.TrimSpace(name))
		}
	}
	return glossy, transmission, nil
}

// bakeLightPasses bakes the passes opts asks for onto the atlases of res, lit and laid out as its lightmaps are, and adds their images to its files.
func bakeLightPasses(doc *sceneformat.SceneDoc, assets scenemodel.ModelResolver, res *lightbake.BakeResult, opts sceneassembly.BakePassOptions) ([]bakePassDoc, []diag.Diagnostic, error) {
	built, err := scenemodel.Build(doc, scene3d.NewNode(""), assets)
	if err != nil {
		return nil, nil, fmt.Errorf("build scene: %w", err)
	}
	static := map[string]bool{}
	for li := range doc.Layers {
		l := &doc.Layers[li]
		if l.Visible != nil && !*l.Visible {
			continue
		}
		sceneformat.WalkObjects(l.Objects, func(o, _ *sceneformat.ObjectDoc) bool {
			if o.Lightmap != nil && o.Lightmap.Static {
				static[o.ID] = true
			}
			return true
		})
	}
	type partKey struct {
		object string
		part   int
	}
	placed := map[partKey]*render3d.LightmapObjectDoc{}
	for i := range res.Sidecar.Objects {
		o := &res.Sidecar.Objects[i]
		placed[partKey{o.Object, o.Part}] = o
	}

	// scene is the geometry that lights the lightmaps, and lows the same surfaces on each atlas.
	scene := &scenemodel.Built{Lights: built.Lights, Environment: built.Environment, Layers: built.Layers}
	lows := map[string][]*scenemodel.Drawable{}
	count := map[string]int{}
	for _, d := range built.Drawables {
		if d == nil || d.Node == nil || !d.Node.EffectiveVisible() || !d.Node.EffectiveEnabled() || d.LODLevel() > 0 || !static[d.Object] {
			continue
		}
		own := *d
		own.Parts = nil
		tint, tinted := d.ObjectColor()
		onAtlas := map[string]*scenemodel.Drawable{}
		for pi := range d.Parts {
			n := count[d.Object]
			count[d.Object]++
			if d.Instances != nil {
				continue
			}
			p := d.Parts[pi]
			p.Lightmap = nil
			if tinted {
				c := &p.Material.BaseColor
				c.X, c.Y, c.Z = c.X*tint.X, c.Y*tint.Y, c.Z*tint.Z
			}
			own.Parts = append(own.Parts, p)
			o := placed[partKey{d.Object, n}]
			if o == nil {
				continue
			}
			mesh, err := onLightmap(&p.Mesh, o, res.Files)
			if err != nil {
				return nil, nil, fmt.Errorf("object %q part %d: %w", d.Object, n, err)
			}
			low := onAtlas[o.Atlas]
			if low == nil {
				low = &scenemodel.Drawable{Node: d.Node, Object: d.Object}
				onAtlas[o.Atlas] = low
				lows[o.Atlas] = append(lows[o.Atlas], low)
			}
			low.Parts = append(low.Parts, scenemodel.Part{Mesh: mesh})
		}
		if len(own.Parts) > 0 {
			scene.Drawables = append(scene.Drawables, &own)
		}
	}

	var docs []bakePassDoc
	var diags []diag.Diagnostic
	for i := range res.Sidecar.Atlases {
		at := &res.Sidecar.Atlases[i]
		if len(lows[at.ID]) == 0 {
			continue
		}
		opts.Size = at.Width
		passes, _, ds, err := sceneassembly.BakePasses(scene, &scenemodel.Built{Drawables: lows[at.ID]}, opts)
		if err != nil {
			return nil, nil, err
		}
		if diags == nil {
			diags = ds
		}
		ext := path.Ext(at.Path)
		for _, p := range passes {
			data, err := encodeLightPass(p.Texels, at)
			if err != nil {
				return nil, nil, fmt.Errorf("encode the %s pass: %w", p.Name, err)
			}
			file := strings.TrimSuffix(at.Path, ext) + "_" + p.Name + ext
			res.Files[file] = data
			docs = append(docs, bakePassDoc{Pass: p.Name, Atlas: at.ID, File: file})
		}
	}
	return docs, diags, nil
}

// onLightmap returns m with the texture coordinates of its place o on a lightmap atlas, whose generated coordinates are among files.
func onLightmap(m *render3d.Mesh, o *render3d.LightmapObjectDoc, files map[string][]byte) (render3d.Mesh, error) {
	out := render3d.Mesh{Positions: m.Positions, Normals: m.Normals, Indices: m.Indices}
	uvs := m.UV2s
	if o.UV2.Source == render3d.LightmapUV2Bin {
		var err error
		if uvs, err = render3d.DecodeUV2Buffer(files[o.UV2.Buffer], o.UV2.ByteOffset, o.UV2.VertexCount); err != nil {
			return out, err
		}
	}
	if o.UV2.PerCorner && len(m.Indices) > 0 {
		out.Indices = nil
		out.Positions = make([]math3d.Vec3, len(m.Indices))
		for i, v := range m.Indices {
			out.Positions[i] = m.Positions[v]
		}
		if len(m.Normals) == len(m.Positions) {
			out.Normals = make([]math3d.Vec3, len(m.Indices))
			for i, v := range m.Indices {
				out.Normals[i] = m.Normals[v]
			}
		}
	}
	if len(uvs) != len(out.Positions) {
		return out, fmt.Errorf("%d lightmap coordinates for %d vertices", len(uvs), len(out.Positions))
	}
	out.UVs = make([]math3d.Vec2, len(uvs))
	for i, uv := range uvs {
		out.UVs[i] = math3d.Vec2{X: uv.X*o.Scale[0] + o.Offset[0], Y: uv.Y*o.Scale[1] + o.Offset[1]}
	}
	return out, nil
}

// encodeLightPass writes texels in the encoding of atlas at.
func encodeLightPass(texels []math3d.Vec3, at *render3d.LightmapAtlasDoc) ([]byte, error) {
	var buf bytes.Buffer
	if at.Encoding == string(lightbake.AtlasHDR) {
		img, err := render3d.NewHDRImage(at.Width, at.Height)
		if err != nil {
			return nil, err
		}
		for i, c := range texels {
			img.RGB[i] = [3]float32{c.X, c.Y, c.Z}
		}
		err = render3d.EncodeHDR(&buf, img)
		return buf.Bytes(), err
	}
	img, err := render3d.EncodeRGBMImage(texels, at.Width, at.Height, at.RGBMMaxRange)
	if err != nil {
		return nil, err
	}
	err = png.Encode(&buf, img)
	return buf.Bytes(), err
}

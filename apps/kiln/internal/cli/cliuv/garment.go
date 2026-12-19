package cliuv

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/sewing"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// GarmentCommand sews a *.pattern.yaml's panels round a skinned body and drapes them on it.
var GarmentCommand = &cliassemble2.Command{
	Name:    "garment",
	Args:    "<file.pattern.yaml>",
	Summary: "Sew a garment from a *.pattern.yaml's 2D panels round a skinned body, drape it with position-based dynamics, and write it skinned to the body's skeleton with the pattern as its UVs",
	Define:  defineGarment,
}

// GarmentResult is kiln garment's -json document.
type GarmentResult struct {
	clicore.JSONResult
	Pattern string `json:"pattern"`
	Body    string `json:"body"`
	File    string `json:"file,omitempty"`
	Bytes   int    `json:"bytes,omitempty"`
	Merged  bool   `json:"merged"`
	sewing.Report
	Skin *scenelod.SkinWeightReport `json:"skin,omitempty"`
}

func defineGarment(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		bodyPath, out string
		merge, asJSON bool
		o             sewing.Options
	)
	fs.StringVar(&bodyPath, "body", "", "skinned body `file` (.glb, .gltf or *.scene.yaml) to sew round, facing +Z, Y up; its skeleton's humanoid joint names place the panels (required)")
	fs.StringVar(&out, "o", "", "output `.glb` (default out/<pattern>.glb)")
	fs.BoolVar(&merge, "merge", false, "write the body into the output with the garment")
	fs.Float64Var(&o.EdgeLength, "edge", sewing.DefaultEdgeLength, "target triangle edge `length` in centimetres")
	fs.Float64Var(&o.Thickness, "thickness", sewing.DefaultThickness, "clearance in `metres` the cloth keeps from the body")
	fs.IntVar(&o.SewSteps, "sew-steps", sewing.DefaultSewSteps, "simulation `steps` (60 a second) the seams take to close before they weld")
	fs.IntVar(&o.MaxSteps, "max-steps", sewing.DefaultMaxSteps, "at most this many simulation `steps` in all; the drape stops sooner once the cloth is still")
	fs.Float64Var(&o.TexelDensity, "texel-density", sewing.DefaultTexelDensity, "texture `pixels` per centimetre of cloth, which scales the pattern into UVs")
	fs.IntVar(&o.TextureSize, "texture-size", sewing.DefaultTextureSize, "width in `pixels` of the square texture -texel-density is measured on")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 1 || !strings.HasSuffix(args[0], ".pattern.yaml") {
			return clicore.Usagef("garment takes one *.pattern.yaml file")
		}
		if bodyPath == "" {
			return clicore.Usagef("garment needs -body <body.glb>")
		}
		if out == "" {
			out = filepath.Join("out", strings.TrimSuffix(filepath.Base(args[0]), ".pattern.yaml")+".glb")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}
		for _, v := range []float64{o.EdgeLength, o.Thickness, o.TexelDensity} {
			if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
				return clicore.Usagef("-edge, -thickness and -texel-density must be positive")
			}
		}
		if o.EdgeLength < 0.5 || o.EdgeLength > 50 || o.Thickness > 0.1 || o.SewSteps < 1 || o.MaxSteps < 1 || o.MaxSteps > 100000 || o.TextureSize < 1 {
			return clicore.Usagef("-edge must be in [0.5, 50], -thickness at most 0.1, -sew-steps and -texture-size positive, -max-steps in [1, 100000]")
		}
		doc := &GarmentResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "garment"}, Pattern: args[0], Body: bodyPath, Merged: merge}
		data, err := os.ReadFile(args[0])
		if err != nil {
			return err
		}
		pat, err := sewing.Parse(data)
		if err != nil {
			doc.Diagnostics = []diag.Diagnostic{{Severity: diag.Error, File: args[0], Message: err.Error()}}
			return a.Finish(asJSON, doc, &doc.JSONResult)
		}
		sc, ds, err := climesh.LoadMeshInput(bodyPath)
		if err != nil && sc == nil {
			return fmt.Errorf("-body %s: %w", bodyPath, err)
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, doc, &doc.JSONResult)
		}
		bodyBuilt := sc.Built
		if !scenelod.HasSkin(bodyBuilt) {
			return clicore.Usagef("-body %s has no skin to sew round", bodyPath)
		}
		body := GarmentBody(bodyBuilt)
		res, err := sewing.Build(pat, body, o)
		if err != nil {
			return err
		}
		garment := GarmentBuilt(pat, res, bodyBuilt)
		skinned, wrep, err := sceneface.TransferSkinWeights(bodyBuilt, garment, scenelod.TransferWeightsOptions{Mapping: scenelod.SkinMapNearestFace})
		if err != nil {
			return err
		}
		wrep.MaxDistance = clispatial.Sig6(wrep.MaxDistance)
		doc.Skin = &wrep
		outBuilt := skinned
		if merge {
			outBuilt = &scenemodel.Built{
				Nodes3D:   bodyBuilt.Nodes3D,
				Drawables: append(append([]*scenemodel.Drawable{}, bodyBuilt.Drawables...), skinned.Drawables...),
				Models:    bodyBuilt.Models,
				Skins:     skinned.Skins,
				Meshes:    bodyBuilt.Meshes + garment.Meshes,
				Materials: bodyBuilt.Materials + garment.Materials,
			}
		}
		var anims []scenemodel.GLBAnimation
		clips, _ := scenefbx.ModelClips(outBuilt, 30)
		for _, mc := range clips {
			anims = append(anims, mc.Animation)
		}
		outBytes, _, err := sceneexportglb.ExportGLB(outBuilt, anims)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, outBytes); err != nil {
			return err
		}
		doc.File, doc.Bytes = out, len(outBytes)
		doc.Report = res.Report
		r := &doc.Report
		r.SewGap, r.MaxSeamGap, r.MaxPenetration = clispatial.Sig6(r.SewGap), clispatial.Sig6(r.MaxSeamGap), clispatial.Sig6(r.MaxPenetration)
		r.MaxStretch, r.Mass, r.UVSize = clispatial.Sig6(r.MaxStretch), clispatial.Sig6(r.Mass), [2]float64{clispatial.Sig6(r.UVSize[0]), clispatial.Sig6(r.UVSize[1])}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d panels, %d seams, %d vertices, %d steps, max stretch %.3f, %d bytes)\n", out, r.Panels, r.Seams, r.Vertices, r.Steps, r.MaxStretch, doc.Bytes)
		}
		return a.Finish(asJSON, doc, &doc.JSONResult)
	}
}

// GarmentBody is what package sewing drapes on from a skinned model: every visible triangle at rest in world space, each in the region of its first vertex's strongest joint, and the skin's joints at rest.
func GarmentBody(b *scenemodel.Built) *sewing.Body {
	body := &sewing.Body{}
	seen := map[*scenemodel.Skin]bool{}
	var skins []*scenemodel.Skin
	for _, d := range b.Drawables {
		if d != nil && d.Skin != nil && !seen[d.Skin] {
			seen[d.Skin] = true
			skins = append(skins, d.Skin)
		}
	}
	center := 0.0
	for _, sk := range skins {
		for _, j := range sk.Joints {
			if j == nil {
				continue
			}
			p := j.WorldMatrix().TransformPoint(math3d.Vec3{})
			body.Joints = append(body.Joints, sewing.Joint{Name: j.Name, Pos: [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}})
		}
	}
	for _, j := range body.Joints {
		if sewing.JointRegion(j.Name, j.Pos, 0) == sewing.RegionTorso {
			center = j.Pos[0]
			break
		}
	}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			at := scenecore5.RestVertexMatrices(d, p, jms)
			skinned := scenecore2.PartSkinned(d, p) && scenecore2.SkinLengthsMatch(p)
			pos := make([][3]float64, len(p.Mesh.Positions))
			for v, lp := range p.Mesh.Positions {
				w := at(v).TransformPoint(lp)
				pos[v] = [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
			}
			region := func(v int) sewing.Region {
				if !skinned {
					return sewing.RegionOther
				}
				ws := render3d.NormalizeSkinWeights(p.Skin.Weights[v])
				w4 := [4]float32{ws.X, ws.Y, ws.Z, ws.W}
				best := 0
				for k := range 4 {
					if w4[k] > w4[best] {
						best = k
					}
				}
				ji := int(p.Skin.Joints[v][best])
				if ji >= len(d.Skin.Joints) || d.Skin.Joints[ji] == nil {
					return sewing.RegionOther
				}
				j := d.Skin.Joints[ji]
				jp := j.WorldMatrix().TransformPoint(math3d.Vec3{})
				return sewing.JointRegion(j.Name, [3]float64{float64(jp.X), float64(jp.Y), float64(jp.Z)}, center)
			}
			scenecore2.ForEachTriangle(p.Mesh, func(i0, i1, i2 int) {
				body.Tris = append(body.Tris, [3][3]float64{pos[i0], pos[i1], pos[i2]})
				body.Regions = append(body.Regions, region(i0))
			})
		}
	}
	return body
}

// GarmentBuilt is the draped garment as a model: one drawable with a part per panel, its material the panel's fabric, double-sided, with mesh and material IDs past the body's.
func GarmentBuilt(p *sewing.Pattern, r *sewing.Result, body *scenemodel.Built) *scenemodel.Built {
	var meshID, matID uint32
	for _, d := range body.Drawables {
		for _, pt := range d.Parts {
			meshID, matID = max(meshID, pt.MeshID), max(matID, pt.MaterialID)
		}
	}
	name := p.Name
	if name == "" {
		name = "garment"
	}
	layer := scene3d.NewNode("main")
	node := scene3d.NewNode(name)
	_ = layer.AddChild(node)
	d := &scenemodel.Drawable{Object: name, Node: node}
	mats := map[string]uint32{}
	for _, pr := range r.Panels {
		var m render3d.Mesh
		for v, q := range pr.Positions {
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(q[0]), Y: float32(q[1]), Z: float32(q[2])})
			n := pr.Normals[v]
			m.Normals = append(m.Normals, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
			uv := pr.UVs[v]
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(uv[0]), Y: float32(uv[1])})
		}
		for _, t := range pr.Tris {
			m.Indices = append(m.Indices, uint32(t[0]), uint32(t[1]), uint32(t[2]))
		}
		key := fmt.Sprintf("%s %.4f %.4f %.4f", pr.Fabric.Name, pr.Color[0], pr.Color[1], pr.Color[2])
		id, ok := mats[key]
		if !ok {
			matID++
			id = matID
			mats[key] = id
		}
		meshID++
		lin := func(c float64) float32 {
			if c <= 0.04045 {
				return float32(c / 12.92)
			}
			return float32(math.Pow((c+0.055)/1.055, 2.4))
		}
		d.Parts = append(d.Parts, scenemodel.Part{
			Mesh: m, MeshID: meshID, MaterialID: id,
			Material: scenemodel.Material{
				Name:        name + "-" + pr.Fabric.Name,
				BaseColor:   math3d.Vec4{X: lin(pr.Color[0]), Y: lin(pr.Color[1]), Z: lin(pr.Color[2]), W: 1},
				Roughness:   float32(pr.Fabric.Roughness),
				DoubleSided: true,
			},
		})
	}
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": layer},
		Objects:   map[string]*scene3d.Node{name: node},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    len(d.Parts),
		Materials: len(mats),
	}
}

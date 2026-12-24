package sceneplanetgen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// object is one named mesh and material of a GLB.
type object struct {
	name string
	mesh render3d.Mesh
	mat  scenemodel.Material
}

func terrainMaterial() scenemodel.Material {
	return scenemodel.Material{Name: "planet_terrain", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.92}
}

func oceanMaterial() scenemodel.Material {
	return scenemodel.Material{Name: "planet_ocean", BaseColor: linearColor(oceanColor), Roughness: 0.15}
}

// glb encodes objs as one binary glTF.
func glb(objs ...object) ([]byte, error) {
	root := scene3d.NewNode("main")
	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{},
		Meshes:    len(objs),
		Materials: len(objs),
	}
	for i, o := range objs {
		mesh := o.mesh
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, fmt.Errorf("planet: tangents for %s: %w", o.name, err)
		}
		box := math3d.AABBEmpty()
		for _, p := range mesh.Positions {
			box = box.ExpandPoint(p)
		}
		node := scene3d.NewNode(o.name)
		node.SetLocalBounds(box)
		if err := root.AddChild(node); err != nil {
			return nil, err
		}
		built.Objects[o.name] = node
		built.Drawables = append(built.Drawables, &scenemodel.Drawable{
			Node:   node,
			Object: o.name,
			Parts: []scenemodel.Part{{
				Mesh:         mesh,
				MeshID:       uint32(i + 1),
				MaterialID:   uint32(i + 1),
				Material:     o.mat,
				VertexColors: mesh.LinearColors,
			}},
		})
	}
	data, _, err := sceneexportglb.ExportGLB(built, nil)
	return data, err
}

// Write writes the planet into dir: tiles/<id>_LOD<n>.glb and tiles/<id>_splat<n>.png for every tile, ocean.glb, preview.glb, preview.png, planet.json and planet.scene.yaml. It fills in each LOD's byte size in res.Manifest.
func Write(dir string, res *Result) error {
	if err := os.MkdirAll(filepath.Join(dir, "tiles"), 0o755); err != nil {
		return err
	}
	m := &res.Manifest
	for ti := range res.Tiles {
		t := &res.Tiles[ti]
		for l, mesh := range t.LODs {
			data, err := glb(object{name: strings.TrimSuffix(filepath.Base(t.Info.LODs[l].File), ".glb"), mesh: mesh, mat: terrainMaterial()})
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(filepath.Join(dir, t.Info.LODs[l].File), data); err != nil {
				return err
			}
			t.Info.LODs[l].Bytes = len(data)
			m.Tiles[ti].LODs[l].Bytes = len(data)
		}
		for i, img := range t.Splatmaps {
			if err := writePNG(filepath.Join(dir, t.Info.Splatmaps[i]), img); err != nil {
				return err
			}
		}
	}
	preview := []object{{name: "planet", mesh: res.Preview, mat: terrainMaterial()}}
	if res.Ocean != nil {
		data, err := glb(object{name: "ocean", mesh: *res.Ocean, mat: oceanMaterial()})
		if err != nil {
			return err
		}
		if err := mediaexr.WriteFile(filepath.Join(dir, m.Ocean), data); err != nil {
			return err
		}
		preview = append(preview, object{name: "ocean", mesh: *res.Ocean, mat: oceanMaterial()})
	}
	data, err := glb(preview...)
	if err != nil {
		return err
	}
	if err := mediaexr.WriteFile(filepath.Join(dir, m.Preview), data); err != nil {
		return err
	}
	if err := writePNG(filepath.Join(dir, m.PreviewMap), res.PreviewMap); err != nil {
		return err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(m); err != nil {
		return err
	}
	if err := mediaexr.WriteFile(filepath.Join(dir, "planet.json"), buf.Bytes()); err != nil {
		return err
	}
	return mediaexr.WriteFile(filepath.Join(dir, m.Scene), []byte(SceneYAML(*m)))
}

func writePNG(path string, img image.Image) error {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	return mediaexr.WriteFile(path, buf.Bytes())
}

// SceneYAML is an NSGo Game version 4 scene of the planet seen from space: every tile's LOD0 and the ocean shell in place around the origin, a sun, a camera framing the whole planet, and, with an atmosphere, an atmosphere object whose properties carry the Nishita sky parameters. NSGo Game's physical sky is a background seen from one altitude, which cannot wrap the planet's own geometry, so they ride along as properties for surface views (kiln render -sky nishita) and engines.
func SceneYAML(m Manifest) string {
	var b strings.Builder
	top := m.Radius + m.MaxElevation
	dist := 3.2 * top
	pitch := 0.3
	b.WriteString("version: 4\n")
	b.WriteString("name: planet\n")
	b.WriteString("environment:\n")
	b.WriteString("  sky:\n")
	b.WriteString("    kind: color\n")
	b.WriteString("    color: '#03050a'\n")
	b.WriteString("  ambientIntensity: 0.12\n")
	b.WriteString("  tonemapping: aces\n")
	b.WriteString("  exposure: 1.0\n")
	b.WriteString("layers:\n")
	b.WriteString("  - name: main\n")
	b.WriteString("    objects:\n")
	b.WriteString("      - id: cam\n")
	fmt.Fprintf(&b, "        \"y\": %.4f\n", dist*math.Sin(pitch))
	fmt.Fprintf(&b, "        posZ: %.4f\n", dist*math.Cos(pitch))
	fmt.Fprintf(&b, "        rotX: %.4f\n", -pitch)
	b.WriteString("        camera:\n")
	b.WriteString("          fov: 40\n")
	fmt.Fprintf(&b, "          near: %.4f\n", 0.01*m.Radius)
	fmt.Fprintf(&b, "          far: %.4f\n", dist+2*top)
	b.WriteString("          current: true\n")
	b.WriteString("      - id: sun\n")
	b.WriteString("        rotX: -0.45\n")
	b.WriteString("        rotY: 0.85\n")
	b.WriteString("        light:\n")
	b.WriteString("          kind: directional\n")
	b.WriteString("          color: '#fff4e0'\n")
	b.WriteString("          intensity: 2.6\n")
	if a := m.Atmosphere; a != nil {
		b.WriteString("      - id: atmosphere\n")
		b.WriteString("        properties:\n")
		b.WriteString("          sky: nishita\n")
		fmt.Fprintf(&b, "          preset: %s\n", a.Preset)
		fmt.Fprintf(&b, "          sunElevation: %.4f\n", a.SunElevation)
		fmt.Fprintf(&b, "          sunAzimuth: %.4f\n", a.SunAzimuth)
		fmt.Fprintf(&b, "          sunIntensity: %.4f\n", a.SunIntensity)
		fmt.Fprintf(&b, "          sunDisc: %t\n", a.SunDisc)
		fmt.Fprintf(&b, "          airDensity: %.4f\n", a.AirDensity)
		fmt.Fprintf(&b, "          dustDensity: %.4f\n", a.DustDensity)
		fmt.Fprintf(&b, "          ozoneDensity: %.4f\n", a.OzoneDensity)
		fmt.Fprintf(&b, "          radius: %.4f\n", a.Radius)
		fmt.Fprintf(&b, "          height: %.4f\n", a.Height)
	}
	if m.Ocean != "" {
		b.WriteString("      - id: ocean\n")
		fmt.Fprintf(&b, "        model: %q\n", m.Ocean)
	}
	for _, t := range m.Tiles {
		fmt.Fprintf(&b, "      - id: %s\n", t.ID)
		fmt.Fprintf(&b, "        model: %q\n", t.LODs[0].File)
	}
	return b.String()
}

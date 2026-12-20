package interact

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// Engines lists the engines Write writes sidecars for, in order.
var Engines = []string{"unity", "unreal", "godot", "nsgo"}

// SidecarVersion is the schema version of the anchor sidecars.
const SidecarVersion = 1

// Options configures Write.
type Options struct {
	// Height is the character height in metres; zero takes DefaultHeight.
	Height float64
	// Engines are the engines, among Engines, to write sidecars for.
	Engines []string
	// OutDir is where engine sidecars go; empty puts them beside the output model.
	OutDir string
}

// Report is what Write found and wrote.
type Report struct {
	Input   string         `json:"input"`
	Output  string         `json:"output"`
	Sidecar string         `json:"sidecar"`
	Height  float64        `json:"height"`
	Counts  map[string]int `json:"counts"`
	Anchors []Anchor       `json:"anchors"`
	// Replaced are anchor nodes of an earlier run removed from the input before the new ones went in.
	Replaced []string `json:"replaced,omitempty"`
	Written  []string `json:"written"`
}

// Sidecar is the anchor table an engine or game reads beside the model, in its axes and units.
type Sidecar struct {
	Version int      `json:"version"`
	Model   string   `json:"model"`
	Engine  string   `json:"engine,omitempty"`
	Axes    string   `json:"axes"`
	Height  float64  `json:"height"`
	Anchors []Anchor `json:"anchors"`
}

// anchorNode matches the socket names Find gives, so a rerun replaces its own anchors and leaves every other socket alone.
var anchorNode = regexp.MustCompile(`^socket_(sit|lean|grab|ladder_bottom|ladder_top)_[0-9]+$`)

// engineAxes maps glTF's right-handed Y-up metres into an engine's frame as its glTF importer does: mirror is the axis change, its own inverse, det its determinant and scale the units per metre.
type engineAxes struct {
	axes   string
	mirror func(vec) vec
	det    float64
	scale  float64
}

var engineFrames = map[string]engineAxes{
	// glTFast and UnityGLTF mirror X into Unity's left-handed space.
	"unity": {axes: "Unity, left-handed Y up, metres: glTF X mirrored (glTFast, UnityGLTF)", mirror: func(v vec) vec { return vec{-v[0], v[1], v[2]} }, det: -1, scale: 1},
	// Unreal's glTF importer swaps Y and Z into its left-handed Z-up space and imports metres as centimetres.
	"unreal": {axes: "Unreal, left-handed Z up, centimetres: glTF Y and Z swapped (Unreal's glTF importer)", mirror: func(v vec) vec { return vec{v[0], v[2], v[1]} }, det: -1, scale: 100},
	"godot":  {axes: "Godot, right-handed Y up, metres, as glTF", mirror: func(v vec) vec { return v }, det: 1, scale: 1},
}

func (e engineAxes) anchor(a Anchor) Anchor {
	a.Position = round4v(scale(e.mirror(a.Position), e.scale))
	a.Contact = round4v(scale(e.mirror(a.Contact), e.scale))
	a.Forward = round4v(e.mirror(a.Forward))
	v := scale(e.mirror(vec{a.Rotation[0], a.Rotation[1], a.Rotation[2]}), e.det)
	a.Rotation = [4]float64{round4(v[0]), round4(v[1]), round4(v[2]), a.Rotation[3]}
	a.Height = round4(a.Height * e.scale)
	return a
}

// Write finds the anchors of the .glb at in and writes the model with one empty node per anchor to out, the glTF-axes sidecar <out stem>.interact.json beside it and, for each of opts.Engines, <stem>.interact.<engine>.json in the engine's axes and units, with an editor script for Unreal, whose static mesh import drops empty nodes; for nsgo it writes the NSGo Game prefab scene <stem>.interact.scene.yaml, the model with a smart_object slot per anchor.
func Write(in, out string, opts Options) (Report, error) {
	if opts.Height == 0 {
		opts.Height = DefaultHeight
	}
	for _, e := range opts.Engines {
		if !slices.Contains(Engines, e) {
			return Report{}, fmt.Errorf("interact: unknown engine %q (want %s)", e, strings.Join(Engines, ", "))
		}
	}
	glb, err := os.ReadFile(in)
	if err != nil {
		return Report{}, err
	}
	verts, tris, err := sceneclothedit3.LoadMeshTriangles(in)
	if err != nil {
		return Report{}, err
	}
	rep := Report{Input: in, Output: out, Height: opts.Height, Counts: map[string]int{}, Written: []string{}}
	rep.Anchors = Find(verts, tris, opts.Height)
	if rep.Anchors == nil {
		rep.Anchors = []Anchor{}
	}
	for _, a := range rep.Anchors {
		rep.Counts[a.Kind]++
	}

	sockets, err := authorcrowd.ListSockets(glb)
	if err != nil {
		return rep, err
	}
	for _, s := range sockets {
		if anchorNode.MatchString(s.Name) {
			rep.Replaced = append(rep.Replaced, s.Name)
		}
	}
	if len(rep.Replaced) > 0 {
		if glb, _, err = authorcrowd.RemoveSockets(glb, rep.Replaced); err != nil {
			return rep, err
		}
	}
	if len(rep.Anchors) > 0 {
		specs := make([]authormeshislands.SocketSpec, len(rep.Anchors))
		for i, a := range rep.Anchors {
			specs[i] = authormeshislands.SocketSpec{Name: a.Name, LocalPosition: a.Position, LocalRotation: a.Rotation, HasQuat: true}
		}
		if glb, _, err = authorcrowd.UpsertSockets(glb, specs); err != nil {
			return rep, err
		}
	}
	write := func(p string, data []byte) error {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(p, data); err != nil {
			return err
		}
		rep.Written = append(rep.Written, p)
		return nil
	}
	if err := write(out, glb); err != nil {
		return rep, err
	}

	model := filepath.Base(out)
	stem := strings.TrimSuffix(model, filepath.Ext(model))
	sidecar := func(engine string) ([]byte, error) {
		sc := Sidecar{Version: SidecarVersion, Model: model, Engine: engine, Axes: "glTF, right-handed Y up, metres", Height: opts.Height, Anchors: rep.Anchors}
		if e, ok := engineFrames[engine]; ok {
			sc.Axes, sc.Height, sc.Anchors = e.axes, round4(opts.Height*e.scale), make([]Anchor, len(rep.Anchors))
			for i, a := range rep.Anchors {
				sc.Anchors[i] = e.anchor(a)
			}
		}
		data, err := json.MarshalIndent(sc, "", "  ")
		return append(data, '\n'), err
	}
	data, err := sidecar("")
	if err != nil {
		return rep, err
	}
	rep.Sidecar = filepath.Join(filepath.Dir(out), stem+".interact.json")
	if err := write(rep.Sidecar, data); err != nil {
		return rep, err
	}
	dir := opts.OutDir
	if dir == "" {
		dir = filepath.Dir(out)
	}
	for _, engine := range Engines {
		if !slices.Contains(opts.Engines, engine) {
			continue
		}
		if engine == "nsgo" {
			data, err := encodeSmartObjectScene(SmartObjectScene(stem, nsgoModelPath(dir, out), rep.Anchors))
			if err != nil {
				return rep, err
			}
			if err := write(filepath.Join(dir, stem+".interact.scene.yaml"), data); err != nil {
				return rep, err
			}
			continue
		}
		data, err := sidecar(engine)
		if err != nil {
			return rep, err
		}
		name := stem + ".interact." + engine + ".json"
		if err := write(filepath.Join(dir, name), data); err != nil {
			return rep, err
		}
		if engine == "unreal" {
			script := strings.ReplaceAll(unrealScript, "__SIDECAR__", name)
			if err := write(filepath.Join(dir, stem+"_interact_unreal.py"), []byte(script)); err != nil {
				return rep, err
			}
		}
	}
	return rep, nil
}

// nsgoModelPath is the model at out as the scene in dir names it: the slash-separated path from dir when out lies inside it, else its file name, for the project to place beside the scene.
func nsgoModelPath(dir, out string) string {
	rel, err := filepath.Rel(dir, out)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.Base(out)
	}
	return filepath.ToSlash(rel)
}

// unrealScript adds the anchors to the imported static mesh as sockets, which Unreal's glTF import does not make from empty nodes; Unity and Godot import the empties themselves.
const unrealScript = `"""Add Kiln interaction anchors to an Unreal Engine 5 static mesh as sockets.

Select the Static Mesh imported from the Kiln model in the Content Browser and run with Tools > Execute Python Script, with this file beside __SIDECAR__.
Each anchor becomes a socket of its name tagged with its kind, its X axis the way the character faces; sockets of the same names are replaced.
"""
import json
import os

import unreal

HERE = os.path.dirname(os.path.abspath(__file__))
SIDECAR = os.path.join(HERE, "__SIDECAR__")


def selected_mesh():
    for asset in unreal.EditorUtilityLibrary.get_selected_assets():
        if isinstance(asset, unreal.StaticMesh):
            return asset
    raise RuntimeError("select the Static Mesh imported from the Kiln model")


def main():
    with open(SIDECAR, encoding="utf-8") as f:
        data = json.load(f)
    mesh = selected_mesh()
    for anchor in data["anchors"]:
        old = mesh.find_socket(anchor["name"])
        if old:
            mesh.remove_socket(old)
        socket = unreal.StaticMeshSocket(mesh)
        socket.set_editor_property("socket_name", anchor["name"])
        socket.set_editor_property("tag", anchor["kind"])
        socket.set_editor_property("relative_location", unreal.Vector(*anchor["position"]))
        socket.set_editor_property("relative_rotation", unreal.MathLibrary.make_rot_from_x(unreal.Vector(*anchor["forward"])))
        mesh.add_socket(socket)
    unreal.EditorAssetLibrary.save_loaded_asset(mesh)
    unreal.log("Kiln: added %d interaction sockets to %s" % (len(data["anchors"]), mesh.get_name()))


main()
`

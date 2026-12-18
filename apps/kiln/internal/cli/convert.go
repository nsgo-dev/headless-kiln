package cli

import (
	"flag"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

var convertCommand = &command{
	name:    "convert",
	args:    "<model.fbx|.gltf|.obj|.stl|.glb>",
	summary: "Convert a model to one .glb with its textures embedded: a binary .fbx (Mixamo, asset-store and DCC exports) with its hierarchy, materials, skins, blend shapes and animation stacks turned Y-up in metres, reporting what it leaves out, or any other model kiln import reads",
	define:  defineConvert,
}

type convertResult struct {
	result
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	Bytes  int    `json:"bytes,omitempty"`
	// FBX is what the conversion of an .fbx read and left out.
	FBX *scene.FBXReport `json:"fbx,omitempty"`
}

func defineConvert(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out    string
		asJSON bool
	)
	fs.StringVar(&out, "o", "", "output .glb `file` (default <input dir>/<input stem>.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 1 {
			return usagef("convert takes one model file, got %d arguments", len(args))
		}
		in := args[0]
		if !isMeshModel(in) {
			return usagef("convert reads a .fbx, .gltf, .obj, .stl or .glb model, got %q", in)
		}
		if out == "" {
			out = filepath.Join(filepath.Dir(in), strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))+".glb")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o %q must end with .glb", out)
		}
		absIn, err := filepath.Abs(in)
		if err != nil {
			return err
		}
		if absOut, err := filepath.Abs(out); err != nil || absOut == absIn {
			return usagef("-o %q would overwrite the input; name another file", out)
		}
		doc := convertResult{result: result{Version: jsonVersion, Command: "convert"}, Input: in}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}
		var glb []byte
		if isFBX(in) {
			data, rep, err := convertFBXFile(in)
			doc.FBX = &rep
			if err != nil {
				return fail(err)
			}
			glb = data
		} else {
			sc, ds, err := loadAssetScene(in)
			doc.Diagnostics = ds
			if err != nil {
				return fail(err)
			}
			var anims []scenemodel.GLBAnimation
			clips, _ := scene.ModelClips(sc.Built, 30)
			for _, mc := range clips {
				anims = append(anims, mc.Animation)
			}
			if glb, _, err = scene.ExportGLB(sc.Built, anims); err != nil {
				return fail(err)
			}
		}
		if err := media.WriteFile(out, glb); err != nil {
			return fail(err)
		}
		doc.Output, doc.Bytes = out, len(glb)
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%d bytes)\n", out, len(glb))
			if r := doc.FBX; r != nil {
				fmt.Fprintf(a.stdout, "  FBX %d, %s up, %g m per unit: %d meshes, %d triangles, %d materials, %d skins, %d morph targets, clips %s\n", r.Version, r.Up, r.UnitScale, r.Meshes, r.Triangles, r.Materials, r.Skins, r.MorphTargets, strings.Join(r.Clips, ", "))
				for _, d := range r.Dropped {
					fmt.Fprintf(a.stdout, "  left out %s on %s: %s\n", d.Kind, d.Target, d.Detail)
				}
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

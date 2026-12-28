package meshdi

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var MeshdirtskirtCommand = &clikit.Command{
	Name:    "meshdirtskirt",
	Args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	Summary: "Blend a placed object into the ground with a terrain-hugging dirt skirt that fades out from where they meet",
	Define:  mdirtDefine,
}

type mdirtResult struct {
	clikit.Result
	Sidecars []string `json:"sidecars,omitempty"`
	authorcore.DirtSkirtReport
}

func mdirtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := authorcore.DefaultDirtSkirtOptions()
	var (
		outPath  string
		ground   string
		groundY  float64
		width    float64
		segments int
		contact  float64
		lift     float64
		uv       string
		color    string
		only     bool
		asJSON   bool
	)
	fs.StringVar(&outPath, "o", "", "output mesh `file` ending in "+clikit.MeshFormatExts+" (required)")
	fs.StringVar(&ground, "ground", "", "ground model `file`, or for a scene the id of its ground object (a mesh or heightmap terrain); a flat plane at -y when empty")
	fs.Float64Var(&groundY, "y", defaults.GroundY, "flat ground `height` in metres when there is no -ground")
	fs.Float64Var(&width, "width", defaults.Width, "how far the skirt reaches out from the contact line, in `metres`")
	fs.IntVar(&segments, "segments", defaults.Segments, "`rows` across the skirt; columns along it are -width/-segments apart")
	fs.Float64Var(&contact, "contact", defaults.Contact, "`height` above the ground the object is cut at to find where it meets it")
	fs.Float64Var(&lift, "lift", defaults.Lift, "`metres` the skirt floats above the ground to avoid z-fighting")
	fs.StringVar(&uv, "uv", defaults.UV, "UV `mapping`: strip (u along the contact line, v across, in metres) or world (world X and Z in metres)")
	fs.StringVar(&color, "color", defaults.Color, "skirt material base `color` as sRGB #RRGGBB")
	fs.BoolVar(&only, "only", false, "write the skirt alone instead of the model with the skirt added (always so for a scene)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("meshdirtskirt takes one model or scene file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("meshdirtskirt needs -o <output.glb>")
		}
		for _, f := range []struct {
			name string
			v    float64
		}{{"-y", groundY}, {"-width", width}, {"-contact", contact}, {"-lift", lift}} {
			if math.IsNaN(f.v) || math.IsInf(f.v, 0) {
				return clikit.Usagef("%s must be finite, got %v", f.name, f.v)
			}
		}
		if width <= 0 {
			return clikit.Usagef("-width must be > 0, got %v", width)
		}
		if segments < 1 || segments > 64 {
			return clikit.Usagef("-segments must be in [1, 64], got %d", segments)
		}
		if contact <= 0 {
			return clikit.Usagef("-contact must be > 0, got %v", contact)
		}
		if lift < 0 {
			return clikit.Usagef("-lift must be >= 0, got %v", lift)
		}
		if uv != "strip" && uv != "world" {
			return clikit.Usagef("-uv must be strip or world, got %q", uv)
		}
		if _, err := authorcore.ParseDirtSkirtColor(color); err != nil {
			return clikit.Usagef("-color must be #RRGGBB, got %q", color)
		}

		model, err := a.ModelOut(outPath)
		if err != nil {
			return err
		}
		defer model.Close()
		rep, ds, err := authorcore.DirtSkirtFile(args[0], model.GLB, authorcore.DirtSkirtOptions{
			Width:    width,
			Segments: segments,
			Contact:  contact,
			Lift:     lift,
			GroundY:  groundY,
			Ground:   strings.TrimSpace(ground),
			UV:       uv,
			Color:    color,
			Only:     only,
		})
		if err != nil {
			return err
		}
		doc := mdirtResult{
			Result:          clikit.Result{Version: clikit.JSONVersion, Command: "meshdirtskirt", Diagnostics: ds},
			DirtSkirtReport: rep,
		}
		if rep.Output == "" {
			return a.Finish(asJSON, &doc, &doc.Result)
		}
		doc.Output = model.Path
		if err := model.Save(&doc.Result); err != nil {
			return err
		}
		doc.Sidecars = model.Sidecars
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (contours=%d, strips=%d, contact=%.3gm, verts=%d, tris=%d)\n",
				doc.Output, rep.Contours, rep.Strips, rep.ContactLength, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

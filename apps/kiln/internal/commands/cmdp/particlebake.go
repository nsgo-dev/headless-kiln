package cmdp

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/pointcache"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
)

// ParticlebakeCommand bakes a kiln emitter definition over time with collisions.
var ParticlebakeCommand = &clikit.Command{
	Name:    "particlebake",
	Args:    "<emitter.json>",
	Summary: "Bake a kiln emitter definition over time, colliding with a ground plane, spheres and a static GLB, into a points cache sequence, a particle VAT and an animated instanced GLB",
	Define:  particlebakeDefine,
}

// Files particlebake writes in -out-dir.
const (
	particlebakePointsFile = "points.json"
	particlebakeVATFile    = "vat.json"
	particlebakeGLBFile    = "particles.glb"
)

var particlebakeOutputs = []string{"points", "vat", "glb"}

// ParticlebakeResult is kiln particlebake's -json document.
type ParticlebakeResult struct {
	clikit.Result
	Input      string                        `json:"input"`
	OutDir     string                        `json:"outDir"`
	Name       string                        `json:"name"`
	Seed       int64                         `json:"seed"`
	Stats      scenevfx.ParticleBakeStats    `json:"stats"`
	PointsFile string                        `json:"pointsFile,omitempty"`
	VAT        *scenevfx.ParticleVATMetadata `json:"vat,omitempty"`
	VATFile    string                        `json:"vatFile,omitempty"`
	GLB        *scenevfx.ParticleGLBStats    `json:"glb,omitempty"`
	GLBFile    string                        `json:"glbFile,omitempty"`
	Trails     string                        `json:"trails,omitempty"`
}

// particlebakeSpheres collects repeated -sphere x,y,z,r flags.
type particlebakeSpheres []scenevfx.ParticleBakeSphere

func (s *particlebakeSpheres) String() string { return "" }

func (s *particlebakeSpheres) Set(v string) error {
	parts := strings.Split(v, ",")
	if len(parts) != 4 {
		return fmt.Errorf("want x,y,z,radius, got %q", v)
	}
	var f [4]float64
	for i, p := range parts {
		x, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil {
			return fmt.Errorf("want x,y,z,radius, got %q", v)
		}
		f[i] = x
	}
	*s = append(*s, scenevfx.ParticleBakeSphere{Center: [3]float64{f[0], f[1], f[2]}, Radius: f[3]})
	return nil
}

func particlebakeDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		outDir   string
		duration float64
		fps      int
		substeps int
		seed     int64
		ground   float64
		spheres  particlebakeSpheres
		collider string
		bounce   float64
		friction float64
		kill     bool
		outputs  string
		vatWidth int
		trails   string
		asJSON   bool
	)
	fs.StringVar(&outDir, "out-dir", "", "output `directory` for points.json, the VAT (vat.json, vat_pos.png, vat_color.png, vat_mesh.glb) and particles.glb (required)")
	fs.Float64Var(&duration, "duration", 0, "baked `seconds` (default the emitter's duration, plus its longest lifetime when it does not loop)")
	fs.IntVar(&fps, "fps", scenevfx.DefaultParticleBakeFPS, "recorded `frames` a second, 1..240")
	fs.IntVar(&substeps, "substeps", scenevfx.DefaultParticleBakeSubsteps, fmt.Sprintf("integration `steps` between recorded frames, 1..%d", scenevfx.MaxParticleBakeSubsteps))
	fs.Int64Var(&seed, "seed", 0, "integer `seed` replacing the emitter's own (default the emitter's)")
	fs.Float64Var(&ground, "ground", 0, "collide with a ground plane facing +Y at this `height` in metres (default no ground)")
	fs.Var(&spheres, "sphere", "collide with a static sphere at `x,y,z,radius` in metres; repeat for more")
	fs.StringVar(&collider, "collider", "", "collide with the triangles of a static `model` (.glb, .gltf, .obj, .stl, .fbx) or scene (.scene.yaml) in world space")
	fs.Float64Var(&bounce, "bounce", 0.3, "`share` of the speed into a collider a particle keeps off it, in [0, 1]")
	fs.Float64Var(&friction, "friction", 0.2, "Coulomb friction `coefficient`: a contact slows a particle along a collider by at most this times the change in its speed into it, in [0, 1]")
	fs.BoolVar(&kill, "kill-on-hit", false, "remove a particle the moment it touches any collider")
	fs.StringVar(&outputs, "outputs", strings.Join(particlebakeOutputs, ","), "comma-separated `outputs`: points (points.json cache sequence), vat (particle VAT bundle) and glb (animated instanced particles.glb)")
	fs.IntVar(&vatWidth, "vat-width", scenevfx.DefaultParticleVATWidth, "VAT texture `width` a frame's slots wrap at, 1..16384")
	fs.StringVar(&trails, "trails", "", "also write a motion trail contact sheet `.png` of evenly spaced frames")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if len(args) != 1 {
			return clikit.Usagef("particlebake takes one kiln emitter .json, as kiln emitter -o writes")
		}
		in := args[0]
		if strings.TrimSpace(outDir) == "" {
			return clikit.Usagef("particlebake needs -out-dir <directory>")
		}
		if trails != "" && !strings.EqualFold(filepath.Ext(trails), ".png") {
			return clikit.Usagef("-trails must end in .png, got %q", trails)
		}
		want := map[string]bool{}
		for _, o := range strings.Split(outputs, ",") {
			o = strings.ToLower(strings.TrimSpace(o))
			if o == "" {
				continue
			}
			if !slices.Contains(particlebakeOutputs, o) {
				return clikit.Usagef("-outputs %q: want %s", o, strings.Join(particlebakeOutputs, ", "))
			}
			want[o] = true
		}
		if len(want) == 0 && trails == "" {
			return clikit.Usagef("-outputs is empty and there is no -trails, so there is nothing to write")
		}

		data, err := os.ReadFile(in)
		if err != nil {
			return err
		}
		var def scenevfx.EmitterDefinition
		if err := json.Unmarshal(data, &def); err != nil {
			return fmt.Errorf("%s is not a kiln emitter definition: %w", in, err)
		}
		if def.Version != scenevfx.EmitterSpecVersion {
			return fmt.Errorf("%s is emitter version %d, want %d as kiln emitter writes", in, def.Version, scenevfx.EmitterSpecVersion)
		}
		if set["seed"] {
			def.Seed = seed
		}

		doc := ParticlebakeResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "particlebake", Diagnostics: []diag.Diagnostic{}}, Input: in, OutDir: outDir, Name: def.Name, Seed: def.Seed}
		opts := scenevfx.ParticleBakeOptions{Duration: duration, FPS: fps, Substeps: substeps, Spheres: spheres, Bounce: bounce, Friction: friction, KillOnHit: kill}
		if set["ground"] {
			g := ground
			opts.Ground = &g
		}
		if collider != "" {
			tris, err := loadParticlebakeCollider(collider, &doc)
			if err != nil {
				return err
			}
			opts.Triangles = tris
		}
		bake, err := scenevfx.BakeEmitter(def, opts)
		if err != nil {
			return err
		}
		doc.Stats = bake.Stats

		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		if want["points"] {
			body, err := json.MarshalIndent(bake.PointsCache(), "", " ")
			if err != nil {
				return err
			}
			doc.PointsFile = filepath.Join(outDir, particlebakePointsFile)
			if err := mediaexr.WriteFile(doc.PointsFile, append(body, '\n')); err != nil {
				return err
			}
		}
		if want["vat"] {
			vat, err := bake.VAT(vatWidth)
			if err != nil {
				return err
			}
			meta, err := json.MarshalIndent(vat.Metadata, "", "  ")
			if err != nil {
				return err
			}
			doc.VATFile = filepath.Join(outDir, particlebakeVATFile)
			if err := mediaexr.WritePNG(filepath.Join(outDir, scenevfx.ParticleVATPosFile), vat.Position); err != nil {
				return err
			}
			if err := mediaexr.WritePNG(filepath.Join(outDir, scenevfx.ParticleVATColorFile), vat.Color); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(filepath.Join(outDir, scenevfx.ParticleVATMeshFile), vat.MeshGLB); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(doc.VATFile, append(meta, '\n')); err != nil {
				return err
			}
			doc.VAT = &vat.Metadata
		}
		if want["glb"] {
			glb, st, err := bake.AnimatedGLB()
			if err != nil {
				return err
			}
			doc.GLBFile = filepath.Join(outDir, particlebakeGLBFile)
			if err := mediaexr.WriteFile(doc.GLBFile, glb); err != nil {
				return err
			}
			doc.GLB = &st
		}
		if trails != "" {
			if err := os.MkdirAll(filepath.Dir(trails), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WritePNG(trails, bake.TrailSheet()); err != nil {
				return err
			}
			doc.Trails = trails
		}

		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			s := doc.Stats
			fmt.Fprintf(w, "%s: %d frames at %d fps over %gs, %d spawned (%d dropped), %d died of age, %d killed on hit, %d alive at the end, %d contacts -> %s\n", def.Name, s.Frames, s.FPS, s.Duration, s.Spawned, s.Dropped, s.DiedOfAge, s.KilledOnHit, s.AliveAtEnd, s.Contacts, outDir)
			if doc.VAT != nil {
				fmt.Fprintf(w, "vat: %d slots, %dx%d\n", doc.VAT.Slots, doc.VAT.TexWidth, doc.VAT.TexHeight)
			}
			if doc.GLB != nil {
				fmt.Fprintf(w, "glb: %d instanced particles, clip %q\n", doc.GLB.Slots, doc.GLB.Clip)
			}
			if doc.Trails != "" {
				fmt.Fprintf(w, "trails: %s\n", doc.Trails)
			}
		})
	}
}

// loadParticlebakeCollider loads the model or scene at in and returns its visible triangles in world space.
func loadParticlebakeCollider(in string, doc *ParticlebakeResult) ([][3][3]float64, error) {
	var (
		sc  *sceneclothedit1.Scene
		ds  []diag.Diagnostic
		err error
	)
	if ext := strings.ToLower(filepath.Ext(in)); ext == ".yaml" || ext == ".yml" {
		sc, ds, err = sceneclothedit1.Load(in, scenecore2.LoadOptions{})
	} else {
		abs, aerr := filepath.Abs(in)
		if aerr != nil {
			return nil, aerr
		}
		sc, ds, err = sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(abs)), filepath.Base(abs), scenecore2.ImportOptions{})
	}
	doc.Diagnostics = append(doc.Diagnostics, ds...)
	if err != nil {
		return nil, fmt.Errorf("load collider %s: %w", in, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return nil, fmt.Errorf("load collider %s: it has errors", in)
	}
	m, err := pointcache.FromBuilt(sc.Built)
	if err != nil {
		return nil, fmt.Errorf("collider %s: %w", in, err)
	}
	if len(m.Tris) == 0 {
		return nil, fmt.Errorf("collider %s has no visible triangles", in)
	}
	tris := make([][3][3]float64, len(m.Tris))
	for i, t := range m.Tris {
		tris[i] = [3][3]float64{m.Positions[t[0]], m.Positions[t[1]], m.Positions[t[2]]}
	}
	return tris, nil
}

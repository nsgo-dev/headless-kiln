package clipose

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var MeshcacheCommand = &cliassemble2.Command{
	Name:    "meshcache",
	Args:    "apply|export <model.glb|.gltf|.obj|.stl|scene.yaml>",
	Summary: "Apply a PC2 or MDD vertex cache to a model as Blender's Mesh Cache modifier does, as morph targets and a weights clip or one evaluated frame, or export a model's animation to PC2, MDD or an Alembic geometry cache",
	Define:  defineMeshCache,
}

// meshcacheFlags lists the flags each meshcache operation accepts besides -json.
var meshcacheFlags = map[string][]string{
	"apply":  {"cache", "frame-start", "frame-scale", "play-mode", "eval-frame", "interpolation", "forward-axis", "up-axis", "flip-axis", "deform-mode", "factor", "space", "fps", "clip", "o"},
	"export": {"clip", "fps", "space", "forward-axis", "up-axis", "flip-axis", "o"},
}

type MeshcacheResult struct {
	clicore.JSONResult
	Op     string                             `json:"op"`
	Input  string                             `json:"input"`
	Cache  string                             `json:"cache,omitempty"`
	File   string                             `json:"file,omitempty"`
	Bytes  int                                `json:"bytes,omitempty"`
	Apply  *authorbuild.MeshCacheApplyReport  `json:"apply,omitempty"`
	Export *authorbuild.MeshCacheExportReport `json:"export,omitempty"`
	// Alembic is what an export to .abc wrote.
	Alembic *authorbuild.AlembicExportReport `json:"alembic,omitempty"`
}

func defineMeshCache(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	o := authorbuild.DefaultMeshCacheApplyOptions()
	var (
		cache  string
		clip   string
		out    string
		asJSON bool
	)
	fs.StringVar(&cache, "cache", "", "apply: the `.pc2|.mdd` cache file to read")
	fs.Float64Var(&o.FrameStart, "frame-start", 0, "apply: scene `frame` the cache's frame 0 plays at (scene play mode)")
	fs.Float64Var(&o.FrameScale, "frame-scale", o.FrameScale, "apply: cache frames per scene frame, the `scale` scene frame f reads cache frame scale*f - frame-start at")
	fs.StringVar(&o.PlayMode, "play-mode", o.PlayMode, "apply: `mode` scene keys a clip over the cache, custom bakes the frame -eval-frame into the mesh")
	fs.Float64Var(&o.EvalFrame, "eval-frame", 0, "apply: cache `frame` custom play mode evaluates, fractional between frames")
	fs.StringVar(&o.Interpolation, "interpolation", o.Interpolation, "apply: `mode` none reads the nearest cache frame, linear blends the two around it")
	fs.StringVar(&o.ForwardAxis, "forward-axis", o.ForwardAxis, "the cache's forward `axis` (x, y, z, -x, -y, -z), which maps to Kiln's -z; y with -up-axis z reads Blender object space; an .abc keeps Kiln's axes")
	fs.StringVar(&o.UpAxis, "up-axis", o.UpAxis, "the cache's up `axis`, which maps to Kiln's y")
	fs.StringVar(&o.FlipAxis, "flip-axis", "", "Kiln `axes` (any of x, y, z) negated after the axis conversion")
	fs.StringVar(&o.DeformMode, "deform-mode", o.DeformMode, "apply: `mode` overwrite moves vertices to the cache, integrate adds the cache's offset from its frame 0 to the mesh")
	fs.Float64Var(&o.Factor, "factor", o.Factor, "apply: blend `factor` from the mesh (0) to the cached result (1)")
	fs.StringVar(&o.Space, "space", o.Space, "`space` of the cache positions: object (each mesh's node space) or world (against the rest-pose transforms)")
	fs.IntVar(&o.FPS, "fps", o.FPS, "frames per second `N` of the applied clip or the exported samples (1-240)")
	fs.StringVar(&clip, "clip", "", "apply: name of the baked clip (default meshcache); export: embedded clip `name` to sample (default the first)")
	fs.StringVar(&out, "o", "", "apply: output `file` .glb (default out/<name>-meshcache.glb); export: the .pc2, .mdd or .abc file to write (required); an .abc holds an Xform and a PolyMesh with normals and texture coordinates for each mesh part, Y up in metres")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 2 {
			return clicore.Usagef("meshcache takes an operation (apply or export) and a model file, got %d arguments", len(args))
		}
		op := strings.ToLower(strings.TrimSpace(args[0]))
		allowed, ok := meshcacheFlags[op]
		if !ok {
			return clicore.Usagef("unknown meshcache operation %q (want apply or export)", args[0])
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		for name := range set {
			if name != "json" && !slices.Contains(allowed, name) {
				return clicore.Usagef("-%s is not used with meshcache %s", name, op)
			}
		}
		inPath := args[1]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}

		var cacheFormat string
		if op == "apply" {
			if cache == "" {
				return clicore.Usagef("meshcache apply needs -cache <file.pc2|file.mdd>")
			}
			var err error
			if cacheFormat, err = authorbuild.MeshCacheFormatFromPath(cache); err != nil {
				return clicore.Usagef("-cache: %v", err)
			}
			if set["eval-frame"] && !strings.EqualFold(strings.TrimSpace(o.PlayMode), "custom") {
				return clicore.Usagef("-eval-frame needs -play-mode custom")
			}
			if strings.EqualFold(strings.TrimSpace(o.PlayMode), "custom") {
				for _, name := range []string{"frame-start", "frame-scale", "clip"} {
					if set[name] {
						return clicore.Usagef("-%s is used with -play-mode scene, not custom", name)
					}
				}
			}
			o.Clip = clip
			if err := authorbuild.NormalizeMeshCacheApplyOptions(&o); err != nil {
				return clicore.Usagef("%v", err)
			}
			if out == "" {
				out = filepath.Join("out", stem+"-meshcache.glb")
			}
			if !strings.EqualFold(filepath.Ext(out), ".glb") {
				return clicore.Usagef("-o %q must end with .glb", out)
			}
		} else {
			if out == "" {
				return clicore.Usagef("meshcache export needs -o <out.pc2|out.mdd|out.abc>")
			}
			if strings.EqualFold(filepath.Ext(out), ".abc") {
				cacheFormat = "abc"
				for _, name := range []string{"forward-axis", "up-axis", "flip-axis"} {
					if set[name] {
						return clicore.Usagef("-%s does not apply to an .abc, which keeps Kiln's axes, Y up", name)
					}
				}
			} else if f, err := authorbuild.MeshCacheFormatFromPath(out); err != nil {
				return clicore.Usagef("-o: %v (or .abc)", err)
			} else {
				cacheFormat = f
			}
			if o.FPS < 1 || o.FPS > 240 {
				return clicore.Usagef("-fps must be between 1 and 240, got %d", o.FPS)
			}
			if o.Space != "object" && o.Space != "world" {
				return clicore.Usagef("-space must be object or world, got %q", o.Space)
			}
			if err := authorbuild.CheckMeshCacheAxes(o.ForwardAxis, o.UpAxis, o.FlipAxis); err != nil {
				return clicore.Usagef("%v", err)
			}
		}

		doc := MeshcacheResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "meshcache"}, Op: op, Input: inPath}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		sc, ds, err := climesh.LoadMeshInput(inPath)
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if err != nil && sc == nil {
			return fail(err)
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		if op == "export" && cacheFormat == "abc" {
			data, rep, err := authorbuild.ExportAlembic(sc.Built, authorbuild.AlembicExportOptions{Clip: clip, FPS: o.FPS, Space: o.Space})
			if err != nil {
				return fail(err)
			}
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return fail(err)
			}
			if err := mediaexr.WriteFile(out, data); err != nil {
				return fail(err)
			}
			doc.File, doc.Bytes, doc.Alembic = out, len(data), &rep
			if !asJSON {
				fmt.Fprintf(a.Stdout, "meshcache: wrote %s (%d bytes, abc, %d meshes, %d vertices x %d frames @ %d fps, %s space", out, len(data), rep.Meshes, rep.Vertices, rep.Frames, rep.FPS, rep.Space)
				if rep.Clip != "" {
					fmt.Fprintf(a.Stdout, ", clip %q", rep.Clip)
				}
				fmt.Fprintln(a.Stdout, ")")
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		if op == "export" {
			c, rep, err := authorbuild.ExportMeshCache(sc.Built, authorbuild.MeshCacheExportOptions{
				Format: cacheFormat, Clip: clip, FPS: o.FPS, Space: o.Space,
				ForwardAxis: o.ForwardAxis, UpAxis: o.UpAxis, FlipAxis: o.FlipAxis,
			})
			if err != nil {
				return fail(err)
			}
			data, err := authorbuild.EncodeMeshCache(c)
			if err != nil {
				return fail(err)
			}
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return fail(err)
			}
			if err := mediaexr.WriteFile(out, data); err != nil {
				return fail(err)
			}
			doc.File, doc.Bytes, doc.Export = out, len(data), &rep
			if !asJSON {
				fmt.Fprintf(a.Stdout, "meshcache: wrote %s (%d bytes, %s, %d points x %d frames @ %d fps, %s space", out, len(data), rep.Format, rep.Points, rep.Frames, rep.FPS, rep.Space)
				if rep.Clip != "" {
					fmt.Fprintf(a.Stdout, ", clip %q", rep.Clip)
				}
				fmt.Fprintln(a.Stdout, ")")
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		doc.Cache = cache
		data, err := os.ReadFile(cache)
		if err != nil {
			return fail(err)
		}
		c, err := authorbuild.ParseMeshCache(data, cacheFormat)
		if err != nil {
			return fail(err)
		}
		glb, rep, err := authorbuild.ApplyMeshCacheGLB(sc.Built, c, o)
		if errors.Is(err, authorbuild.ErrMeshCacheVertexCount) {
			return clicore.Usagef("%v", err)
		}
		if err != nil {
			return fail(err)
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return fail(err)
		}
		if err := mediaexr.WriteFile(out, glb); err != nil {
			return fail(err)
		}
		doc.File, doc.Bytes, doc.Apply = out, len(glb), &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "meshcache: wrote %s (%d bytes, %s cache of %d frames on %d vertices, %s, %s", out, len(glb), rep.Format, rep.CacheFrames, rep.Vertices, rep.DeformMode, rep.Interpolation)
			if rep.EvalFrame != nil {
				fmt.Fprintf(a.Stdout, ", frame %g baked", *rep.EvalFrame)
			} else {
				fmt.Fprintf(a.Stdout, ", clip %q with %d morph targets over %d frames @ %d fps", rep.Clip, rep.MorphTargets, rep.Keys, rep.FPS)
			}
			if len(rep.Unskinned) > 0 {
				fmt.Fprintf(a.Stdout, ", unskinned %s", strings.Join(rep.Unskinned, ", "))
			}
			fmt.Fprintln(a.Stdout, ")")
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

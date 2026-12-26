package clirestored

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

var HookCommand = &cliassemble2.Command{
	Name:    "hook",
	Args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	Summary: "Blender-style Hook modifier: vertices of a group, or within a radius, follow a controller node or joint from its rest transform with falloff, as a deformed mesh or per-frame morph targets for a clip",
	Define:  defineHook,
}

type HookResult struct {
	clicore.JSONResult
	Input string `json:"input"`
	Clip  string `json:"clip,omitempty"`
	File  string `json:"file,omitempty"`
	Bytes int    `json:"bytes,omitempty"`
	sceneclothproxy.HookReport
}

func defineHook(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		hooks      clispatial.ConstraintRuleFlags
		hooksPath  string
		falloff    string
		radius     float64
		strength   float64
		center     string
		uniform    bool
		move       string
		rotate     string
		scale      string
		groupsPath string
		object     string
		clip       string
		fps        int
		out        string
		asJSON     bool
	)
	fs.Var(&hooks, "hook", "hook `node[:group]` (repeatable): a controller node or joint, and the vertex group it moves, joint:<name>, color:r|g|b|a or group:<name> (default every vertex)")
	fs.StringVar(&hooksPath, "hooks", "", "YAML or JSON `file` listing hooks, applied before -hook: [{node, group, falloff, radius, strength, center, uniform, move, rotate, scale}]; unset keys take the flags")
	fs.StringVar(&falloff, "falloff", string(sceneclothproxy.HookFalloffNone), "falloff `shape` from the center to -radius: none, linear, smooth, sphere, root, inverse-square, sharp or constant")
	fs.Float64Var(&radius, "radius", 0, "falloff `distance` beyond which vertices stay put, in the mesh's own units (world metres with -uniform)")
	fs.Float64Var(&strength, "strength", 1, "hook `factor` in [0, 1]")
	fs.StringVar(&center, "center", "", "falloff center `x,y,z` in world metres (default the controller's rest origin)")
	fs.BoolVar(&uniform, "uniform", false, "measure falloff in world space, unaffected by the mesh's own scale")
	fs.StringVar(&move, "move", "", "without -clip: move the controller by `x,y,z` world metres from its rest")
	fs.StringVar(&rotate, "rotate", "", "without -clip: turn the controller by `x,y,z` XYZ Euler degrees about its origin")
	fs.StringVar(&scale, "scale", "", "without -clip: scale the controller by `x,y,z` about its origin")
	fs.StringVar(&groupsPath, "groups", "", "modifier stack `file` (*.modifiers.yaml) whose vertexGroups group:<name> reads")
	fs.StringVar(&object, "object", "", "deform only the meshes under this `node`")
	fs.StringVar(&clip, "clip", "", "embedded glTF `clip`, a name or 0-based index, moving the controllers: bake one morph target per frame into it")
	fs.IntVar(&fps, "fps", 30, "-clip sampling `rate` in frames per second, added to the clip's key times")
	fs.StringVar(&out, "o", "", "output `.glb` file (default out/<name>-hook.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("hook takes one model or scene file, got %d arguments", len(args))
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		def := sceneclothproxy.HookSpec{Falloff: sceneclothproxy.HookFalloff(falloff), Radius: &radius, Strength: &strength, Uniform: &uniform}
		for _, v := range []struct {
			name, raw string
			dst       **[3]float64
		}{{"center", center, &def.Center}, {"move", move, &def.Move}, {"rotate", rotate, &def.Rotate}, {"scale", scale, &def.Scale}} {
			if v.raw == "" {
				continue
			}
			p, err := clispatial.ParseVec3CSV(v.raw)
			if err != nil {
				return clicore.Usagef("-%s: %v", v.name, err)
			}
			*v.dst = &p
		}
		var specs []sceneclothproxy.HookSpec
		if hooksPath != "" {
			data, err := os.ReadFile(hooksPath)
			if err != nil {
				return clicore.Usagef("-hooks: %v", err)
			}
			fromFile, err := sceneclothproxy.ParseHooksYAML(data)
			if err != nil {
				return clicore.Usagef("%s: %v", hooksPath, err)
			}
			specs = append(specs, fromFile...)
		}
		for _, raw := range hooks {
			node, group, _ := strings.Cut(strings.TrimSpace(raw), ":")
			specs = append(specs, sceneclothproxy.HookSpec{Node: strings.TrimSpace(node), Group: strings.TrimSpace(group)})
		}
		if len(specs) == 0 {
			return clicore.Usagef("hook needs -hooks <file> or at least one -hook <node[:group]>")
		}
		if clip != "" {
			for _, f := range []string{"move", "rotate", "scale"} {
				if set[f] {
					return clicore.Usagef("-%s applies without -clip; the clip moves the controllers", f)
				}
			}
			if fps <= 0 {
				return clicore.Usagef("-fps must be positive, got %d", fps)
			}
		} else if set["fps"] {
			return clicore.Usagef("-fps applies only to -clip")
		}
		for i := range specs {
			specs[i] = specs[i].WithDefaults(def)
			if err := sceneclothproxy.ValidateHookSpec(specs[i]); err != nil {
				return clicore.Usagef("%v", err)
			}
		}

		var groups map[string]scenecore5.MaskSpec
		if groupsPath != "" {
			st, err := sceneclothproxy.LoadModifierStackFile(groupsPath)
			if err != nil {
				return fmt.Errorf("-groups %s: %w", groupsPath, err)
			}
			groups = st.VertexGroups
		}
		for _, h := range specs {
			if g, ok := strings.CutPrefix(h.Group, "group:"); ok {
				if _, found := groups[strings.TrimSpace(g)]; !found {
					if groupsPath == "" {
						return clicore.Usagef("%s needs -groups <file.modifiers.yaml>", h.Group)
					}
					return clicore.Usagef("-groups %s has no vertex group %q", groupsPath, g)
				}
			}
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", clicore.SanitizeFilePart(stem)+"-hook.glb")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		doc := HookResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "hook"}, Input: inPath, Clip: clip}
		sc, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		rep, err := sceneclothproxy.Hook(sc.Built, sceneclothproxy.HookOptions{Hooks: specs, Groups: groups, Object: object, Clip: clip, FPS: fps})
		doc.HookReport = rep
		if err != nil {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		data, _, err := sceneexportglb.ExportGLB(sc.Built, rep.Animations)
		if err != nil {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, data); err != nil {
			return err
		}
		doc.File = out
		doc.Bytes = len(data)
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%d hooks, %d/%d vertices moved, max %.4g m", out, len(rep.Hooks), rep.Moved, rep.Vertices, rep.MaxDisplacement)
			if clip != "" {
				fmt.Fprintf(a.Stdout, ", %d frames, %d morph targets", rep.Frames, rep.Morphs)
			}
			fmt.Fprintf(a.Stdout, ", %d bytes)\n", doc.Bytes)
			for _, w := range rep.Warnings {
				fmt.Fprintf(a.Stdout, "warning: %s\n", w)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

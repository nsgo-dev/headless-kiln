package cliassemble3

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/framedata"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritesheet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var FramedataCommand = &cliassemble2.Command{
	Name:    "framedata",
	Args:    "<rig.glb>",
	Summary: "Write combat frame data of attack clips: startup, active and recovery frames, invulnerability, per-frame hitboxes and reach, as Unity, Unreal, Godot and NSGo Game tables",
	Define:  defineFramedata,
}

type FramedataResult struct {
	clicore.JSONResult
	Input   string            `json:"input"`
	Output  string            `json:"output,omitempty"`
	Written []string          `json:"written"`
	Report  *framedata.Report `json:"report,omitempty"`
	// Sprite names the -sprite atlas clips the windows were written into.
	Sprite []string `json:"sprite,omitempty"`
}

func defineFramedata(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		clip, hitboxes, volumes, bone, out, engines, debug, sprite, facing string
		fps, damage, hitstun, blockstun                                    int
		radius, hitActive, scale, knockbackX, knockbackY                   float64
		jsonOut                                                            bool
	)
	fs.StringVar(&clip, "clip", "", "the clip `name` or 0-based index to read (default: every clip with hit_start/hit_end, hit or iframe_start/iframe_end events)")
	fs.IntVar(&fps, "fps", 60, "frame `rate` frames are counted at, 1 to 240")
	fs.StringVar(&hitboxes, "hitboxes", "", "kiln hitbox manifest `file` (hitboxes.json) whose volumes the moves sweep (default: the model's humanoid volumes, as kiln hitbox makes them)")
	fs.StringVar(&volumes, "volume", "", "comma-separated hitbox volume `names` to sweep (default: the hitbox-role volumes, or else the hand, forearm or upper arm on the side the hit event's payload names, right unless left)")
	fs.StringVar(&bone, "bone", "", "sweep a sphere of -radius at this bone's or socket's `node` origin instead of hitbox volumes")
	fs.Float64Var(&radius, "radius", 0.1, "-bone sphere radius in `metres`")
	fs.Float64Var(&hitActive, "hit-active", framedata.DefaultHitActive, "`seconds` a lone hit event, as kiln clip attack writes, stays active in a clip with no hit_start/hit_end")
	fs.StringVar(&out, "o", "", "frame data JSON `file` in glTF axes (default: <rig>.framedata.json); engine tables are written beside it")
	fs.StringVar(&engines, "engine", "", "comma-separated `engines` to write tables for: unity (<o stem>.unity.json, for JsonUtility into a ScriptableObject), unreal (<o stem>.unreal.csv DataTable and its KilnFrameData.h row struct), godot (<o stem>.tres Resource) or nsgo (<o stem less .framedata>.frames.yaml, NSGo Game framedata with side-view hit and hurt boxes)")
	fs.Float64Var(&scale, "scale", 0, "-engine nsgo: box `points` per metre (default: the -sprite atlas's fit pixelsPerMetre, else 100)")
	fs.StringVar(&facing, "facing", "+z", "-engine nsgo: the glTF `axis` the rig faces along, +z, -z, +x or -x; boxes are projected across the rig onto it and up, the fighter facing right")
	fs.IntVar(&damage, "damage", 0, "-engine nsgo: damage `N` of every hitbox")
	fs.IntVar(&hitstun, "hitstun", 0, "-engine nsgo: hitstun `frames` of every hitbox")
	fs.IntVar(&blockstun, "blockstun", 0, "-engine nsgo: blockstun `frames` of every hitbox")
	fs.Float64Var(&knockbackX, "knockback-x", 0, "-engine nsgo: knockback of every hitbox away from the attacker in `points` per frame")
	fs.Float64Var(&knockbackY, "knockback-y", 0, "-engine nsgo: knockback of every hitbox downward in `points` per frame (negative lifts)")
	fs.StringVar(&debug, "debug", "", "write the swept per-frame hitboxes and each move's reach bounds to this `.glb`")
	fs.StringVar(&sprite, "sprite", "", "kiln sprite atlas `file` (-atlas-format kiln) whose clips of the same name get each frame's phase and invulnerability and the clip's windows in its frames, rewritten in place")
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("framedata takes one rigged .glb, got %d arguments", len(args))
		}
		in := args[0]
		if !strings.EqualFold(filepath.Ext(in), ".glb") {
			return clicore.Usagef("%q must be a .glb rig file", in)
		}
		if fps < 1 || fps > 240 {
			return clicore.Usagef("-fps must be 1 to 240, got %d", fps)
		}
		if hitActive <= 0 || math.IsNaN(hitActive) || math.IsInf(hitActive, 0) {
			return clicore.Usagef("-hit-active must be a positive number of seconds, got %v", hitActive)
		}
		if bone != "" && (hitboxes != "" || volumes != "") {
			return clicore.Usagef("-bone sweeps a sphere instead of hitbox volumes; drop -hitboxes and -volume")
		}
		if bone != "" && (radius <= 0 || math.IsNaN(radius) || math.IsInf(radius, 0)) {
			return clicore.Usagef("-radius must be positive, got %v", radius)
		}
		if debug != "" && !strings.EqualFold(filepath.Ext(debug), ".glb") {
			return clicore.Usagef("-debug expects a .glb output path, got %q", debug)
		}
		engineList := clicore.SplitClipList(engines)
		for _, e := range engineList {
			if !slices.Contains(framedata.Engines, e) {
				return clicore.Usagef("-engine: unknown engine %q (want %s)", e, strings.Join(framedata.Engines, ", "))
			}
		}
		nsgo := slices.Contains(engineList, "nsgo")
		if !nsgo {
			var set []string
			fs.Visit(func(f *flag.Flag) {
				switch f.Name {
				case "scale", "facing", "damage", "hitstun", "blockstun", "knockback-x", "knockback-y":
					set = append(set, "-"+f.Name)
				}
			})
			if len(set) > 0 {
				return clicore.Usagef("%s only apply to -engine nsgo", strings.Join(set, ", "))
			}
		}
		if scale < 0 || math.IsNaN(scale) || math.IsInf(scale, 0) {
			return clicore.Usagef("-scale must be a positive number of points per metre, got %v", scale)
		}
		if !slices.Contains(framedata.Facings, facing) {
			return clicore.Usagef("-facing: unknown axis %q (want %s)", facing, strings.Join(framedata.Facings, ", "))
		}
		if damage < 0 || hitstun < 0 || blockstun < 0 {
			return clicore.Usagef("-damage, -hitstun and -blockstun must not be negative")
		}
		if math.IsNaN(knockbackX) || math.IsInf(knockbackX, 0) || math.IsNaN(knockbackY) || math.IsInf(knockbackY, 0) {
			return clicore.Usagef("-knockback-x and -knockback-y must be finite")
		}
		if out == "" {
			out = strings.TrimSuffix(in, filepath.Ext(in)) + ".framedata.json"
		}
		if !strings.EqualFold(filepath.Ext(out), ".json") {
			return clicore.Usagef("-o %q must end with .json", out)
		}

		rep := FramedataResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "framedata", Diagnostics: []diag.Diagnostic{}}, Input: in, Output: out, Written: []string{}}
		fail := func(err error) error {
			return a.Fail(jsonOut, &rep, &rep.JSONResult, err)
		}

		data, err := os.ReadFile(in)
		if err != nil {
			return fail(err)
		}
		doc, err := modelfile.Load(data, nil)
		if err != nil {
			return fail(fmt.Errorf("%s: %w", in, err))
		}
		opts := framedata.Options{FPS: fps, Clip: clip, HitActive: hitActive, Names: clicore.SplitClipList(volumes), Bone: bone, Radius: radius, Hurt: nsgo}
		if bone == "" {
			if opts.Manifest, err = framedataHitboxes(in, hitboxes, &rep.JSONResult); err != nil {
				return fail(err)
			}
			if opts.Manifest == nil {
				return a.Finish(jsonOut, &rep, &rep.JSONResult)
			}
		}
		report, err := framedata.Analyze(doc, opts)
		if err != nil {
			return fail(err)
		}
		rep.Report = report
		var atlas *spritesheet.Atlas
		if sprite != "" {
			raw, err := os.ReadFile(sprite)
			if err != nil {
				return fail(err)
			}
			if atlas, err = framedata.ReadAtlas(raw); err != nil {
				return fail(fmt.Errorf("%s: %w", sprite, err))
			}
		}

		write := func(path string, data []byte) error {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(path, data); err != nil {
				return err
			}
			rep.Written = append(rep.Written, path)
			return nil
		}
		body, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return fail(err)
		}
		if err := write(out, append(body, '\n')); err != nil {
			return fail(err)
		}
		stem := strings.TrimSuffix(out, filepath.Ext(out))
		for _, e := range engineList {
			switch e {
			case "unity":
				b, err := framedata.Unity(report)
				if err == nil {
					err = write(stem+".unity.json", b)
				}
				if err != nil {
					return fail(err)
				}
			case "unreal":
				b, err := framedata.UnrealCSV(report)
				if err == nil {
					err = write(stem+".unreal.csv", b)
				}
				if err == nil {
					err = write(filepath.Join(filepath.Dir(out), framedata.UnrealHeader), []byte(framedata.UnrealHeaderSource))
				}
				if err != nil {
					return fail(err)
				}
			case "godot":
				if err := write(stem+".tres", framedata.Godot(report)); err != nil {
					return fail(err)
				}
			case "nsgo":
				no := framedata.NSGoOptions{Scale: scale, Facing: facing, Damage: damage, Hitstun: hitstun, Blockstun: blockstun, KnockbackX: knockbackX, KnockbackY: knockbackY}
				if atlas != nil {
					no.Animations = framedata.SpriteAnimations(atlas, report)
					if no.Scale == 0 && atlas.Fit != nil {
						no.Scale = atlas.Fit.PixelsPerMetre
					}
				}
				b, err := framedata.NSGo(report, no)
				if err == nil {
					err = write(strings.TrimSuffix(stem, ".framedata")+".frames.yaml", b)
				}
				if err != nil {
					return fail(err)
				}
			}
		}
		if debug != "" {
			b, err := framedata.DebugGLB(report)
			if err == nil {
				err = write(debug, b)
			}
			if err != nil {
				return fail(err)
			}
		}
		if atlas != nil {
			var err error
			if rep.Sprite, err = framedata.AnnotateAtlas(atlas, report); err != nil {
				return fail(fmt.Errorf("%s: %w", sprite, err))
			}
			b, err := spritesheet.Encode(atlas, spritesheet.FormatKiln)
			if err == nil {
				err = write(sprite, append(b, '\n'))
			}
			if err != nil {
				return fail(err)
			}
		}

		return a.FinishReport(jsonOut, &rep, &rep.JSONResult, func(w io.Writer) {
			fmt.Fprintf(w, "frame data at %d fps\n", report.FPS)
			tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
			fmt.Fprintln(tw, "CLIP\tFRAMES\tSTARTUP\tACTIVE\tRECOVERY\tINVULNERABLE\tREACH")
			for _, m := range report.Moves {
				inv := make([]string, len(m.Invulnerable))
				for i, w := range m.Invulnerable {
					inv[i] = fmt.Sprintf("%d-%d", w.First, w.Last)
				}
				reach := "-"
				if m.Reach != nil {
					reach = fmt.Sprintf("%.3f m", m.Reach.Distance)
				}
				fmt.Fprintf(tw, "%s\t%d\t%d\t%d\t%d\t%s\t%s\n", m.Clip, m.Frames, m.Startup, m.Active, m.Recovery, strings.Join(inv, ","), reach)
			}
			_ = tw.Flush()
			for _, p := range rep.Written {
				fmt.Fprintf(w, "wrote %s\n", p)
			}
		})
	}
}

// framedataHitboxes reads the -hitboxes manifest, or makes the model's humanoid volumes as kiln hitbox does; a nil manifest with no error means the model did not load, its diagnostics in r.
func framedataHitboxes(in, path string, r *clicore.JSONResult) (*authormeshchest.HitboxManifest, error) {
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var m authormeshchest.HitboxManifest
		if err := json.Unmarshal(data, &m); err != nil {
			return nil, fmt.Errorf("-hitboxes %s: %w", path, err)
		}
		return &m, nil
	}
	sc, ds, err := climesh.LoadMeshInput(in)
	r.Diagnostics = append(r.Diagnostics, ds...)
	if err != nil {
		return nil, err
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return nil, nil
	}
	m, err := authormeshchest.GenerateHitboxes(sc, authormeshchest.HitboxOptions{Preset: authormeshchest.HitboxPresetHumanoid})
	if err != nil {
		return nil, err
	}
	if !m.Rigged {
		return nil, fmt.Errorf("%s has no skin, so its hitboxes follow no bones; rig it, or sweep a node with -bone", in)
	}
	return m, nil
}

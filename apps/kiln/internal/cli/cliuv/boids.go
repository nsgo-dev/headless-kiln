package cliuv

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneboids"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// boidsCommand bakes Blender-style boid particle physics into a glTF flock animation.
var BoidsCommand = &cliassemble2.Command{
	Name:    "boids",
	Summary: "Bake a Blender-style boid flock (separate, flock, goal, avoid, avoid_collision, follow_leader, average_speed rules) into a glTF animation with one node per boid",
	Define:  defineBoids,
}

type BoidsResult struct {
	clicore.JSONResult
	Agent      string                      `json:"agent"`
	World      string                      `json:"world,omitempty"`
	File       string                      `json:"file,omitempty"`
	Bytes      int                         `json:"bytes,omitempty"`
	Report     string                      `json:"report,omitempty"`
	Rules      []sceneboids.BoidRuleWeight `json:"rules"`
	BodyRadius float64                     `json:"bodyRadius"`
	Separation float64                     `json:"separation"`
	Goal       [][3]float64                `json:"goal,omitempty"`
	Predators  [][3]float64                `json:"predators,omitempty"`
	Seed       int64                       `json:"seed"`
	Fields     []scenesculpt.ForceField    `json:"fields,omitempty"`
	Stats      sceneboids.BoidStats        `json:"stats"`
	Export     sceneboids.BoidExportReport `json:"export"`
	// Keyframes counts the clip's keyframes, after -decimate when it is set.
	Keyframes         int `json:"keyframes"`
	OriginalKeyframes int `json:"originalKeyframes"`
}

func defineBoids(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		agentPath, agentClip, worldPath, out, reportPath string
		includeWorld, asJSON                             bool
		count, frames, substeps                          int
		fps                                              float64
		seed                                             int64
		rulesStr, eval                                   string
		fuzziness                                        float64
		maxSpeed, minSpeed, maxAcc, maxAng               float64
		banking, pitch, height                           float64
		separation, flockRadius, lookAhead, avoidRadius  float64
		avgSpeed, wander, level, leaderDist              float64
		spawnStr, spawnSizeStr, goalStr, avoidStr        string
		scale                                            float64
		forward                                          string
		decimate, decimateRot                            float64
		fields                                           ForceFieldFlags
	)
	fs.StringVar(&agentPath, "agent", "", "boid model `file` ("+clicore.ModelArgExts+", *.cad.yaml, *.sculpt.yaml), facing -forward with +Y up; required")
	fs.StringVar(&agentClip, "agent-clip", "", "agent animation `name` or 0-based index each boid loops from a random phase, such as a flap cycle (default: the agent's first clip)")
	fs.StringVar(&worldPath, "world", "", "optional scene, terrain or collider `file` the boids avoid, cannot fly through and keep -height above")
	fs.BoolVar(&includeWorld, "include-world", false, "write the -world mesh into the output .glb")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.StringVar(&reportPath, "report-out", "", "output JSON report `file` (default: <out>.boids.json)")
	fs.IntVar(&count, "count", sceneboids.DefaultBoidCount, "number of boids `N`")
	fs.IntVar(&frames, "frames", sceneboids.DefaultBoidFrames, "number of baked `frames`")
	fs.Float64Var(&fps, "fps", sceneboids.DefaultBoidFPS, "frames per `second`")
	fs.IntVar(&substeps, "substeps", sceneboids.DefaultBoidSubsteps, "fixed simulation `steps` per frame")
	fs.Int64Var(&seed, "seed", 1, "deterministic PRNG `seed`")
	fs.StringVar(&rulesStr, "rules", "avoid_collision,separate,flock", "ordered boid brain `rules` with optional weights, such as separate:1.5,flock,goal:0.5 ("+strings.Join(sceneboids.BoidRules, ", ")+")")
	fs.StringVar(&eval, "eval", sceneboids.BoidEvalFuzzy, "rule evaluation `mode`: fuzzy (first rule that changes course decides), random (one rule picked by weight) or average (weighted mean)")
	fs.Float64Var(&fuzziness, "fuzziness", sceneboids.DefaultBoidFuzziness, "fuzzy mode `threshold`: a rule decides when its wanted velocity differs by more than this times the current speed")
	fs.Float64Var(&maxSpeed, "max-speed", sceneboids.DefaultBoidMaxSpeed, "maximum flight speed in `m/s`")
	fs.Float64Var(&minSpeed, "air-min-speed", sceneboids.DefaultBoidMinSpeed, "minimum flight speed as a `fraction` of -max-speed")
	fs.Float64Var(&maxAcc, "max-acc", sceneboids.DefaultBoidMaxAcc, "maximum speed change per second as a `fraction` of -max-speed")
	fs.Float64Var(&maxAng, "max-ang-acc", sceneboids.DefaultBoidMaxAngVel, "maximum turn rate as a `fraction` of 180 degrees per second (Blender's Max Angular Velocity)")
	fs.Float64Var(&banking, "banking", sceneboids.DefaultBoidBanking, "roll into turns `factor` (1 banks like a coordinated turn, 0 stays level)")
	fs.Float64Var(&pitch, "pitch", sceneboids.DefaultBoidPitch, "nose follows climb and dive `factor` in [0, 1]")
	fs.Float64Var(&height, "height", 0, "clearance in `metres` kept above the -world surface below each boid")
	fs.Float64Var(&separation, "separation", 0, "separate rule personal space radius in `metres` (0: three body radii)")
	fs.Float64Var(&flockRadius, "flock-radius", sceneboids.DefaultBoidFlockRadius, "flock rule neighbourhood radius in `metres`")
	fs.Float64Var(&lookAhead, "look-ahead", sceneboids.DefaultBoidLookAhead, "avoid_collision look-ahead in `seconds`")
	fs.Float64Var(&avoidRadius, "avoid-radius", sceneboids.DefaultBoidAvoidRadius, "avoid rule fear radius around each predator in `metres`")
	fs.Float64Var(&avgSpeed, "avg-speed", sceneboids.DefaultBoidAverageSpeed, "average_speed rule speed as a `fraction` of -max-speed")
	fs.Float64Var(&wander, "wander", sceneboids.DefaultBoidWander, "average_speed rule random heading change `amount`")
	fs.Float64Var(&level, "level", 0, "average_speed rule `amount` in [0, 1] that levels the flight")
	fs.Float64Var(&leaderDist, "leader-distance", sceneboids.DefaultBoidLeaderDistance, "follow_leader distance in `metres` behind the boid ahead (boid 0 leads)")
	fs.StringVar(&spawnStr, "spawn", "0,2,0", "spawn box centre `x,y,z`")
	fs.StringVar(&spawnSizeStr, "spawn-size", "6,2,6", "spawn box size `w,h,d`")
	fs.StringVar(&goalStr, "goal", "", "goal rule target: a point `x,y,z`, a path x,y,z;x,y,z;... travelled over the clip, or a -world node name")
	fs.StringVar(&avoidStr, "avoid", "", "avoid rule predators: `points` x,y,z or -world node names, separated by ;")
	fs.Var(&fields, "field", ForceFieldUsage+"; accelerates every boid after its brain steers, still capped at -max-speed")
	fs.Float64Var(&scale, "scale", 1, "uniform boid `scale`")
	fs.StringVar(&forward, "forward", "+z", "agent forward `axis`: +z, -z, +x or -x")
	fs.Float64Var(&decimate, "decimate", 0, "drop keyframes within this translation error in `metres` (0 keeps every frame)")
	fs.Float64Var(&decimateRot, "decimate-rot", 0.5, "rotation error in `degrees` allowed when -decimate is set")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("boids takes no positional arguments, got %d", len(args))
		}
		if strings.TrimSpace(agentPath) == "" {
			return clicore.Usagef("boids needs -agent <model>")
		}
		if strings.TrimSpace(out) == "" {
			return clicore.Usagef("boids needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}
		if reportPath == "" {
			reportPath = strings.TrimSuffix(out, filepath.Ext(out)) + ".boids.json"
		} else if !strings.EqualFold(filepath.Ext(reportPath), ".json") {
			return clicore.Usagef("-report-out must end in .json, got %q", reportPath)
		}
		if count < 1 {
			return clicore.Usagef("-count must be >= 1, got %d", count)
		}
		if frames < 1 {
			return clicore.Usagef("-frames must be >= 1, got %d", frames)
		}
		if substeps < 1 {
			return clicore.Usagef("-substeps must be >= 1, got %d", substeps)
		}
		finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
		if !finite(fps) || fps <= 0 {
			return clicore.Usagef("-fps must be > 0, got %v", fps)
		}
		if !finite(scale) || scale <= 0 {
			return clicore.Usagef("-scale must be > 0, got %v", scale)
		}
		if !finite(decimate) || decimate < 0 {
			return clicore.Usagef("-decimate must be >= 0, got %v", decimate)
		}
		if !finite(decimateRot) || decimateRot <= 0 {
			return clicore.Usagef("-decimate-rot must be > 0, got %v", decimateRot)
		}
		rules, err := parseBoidRules(rulesStr)
		if err != nil {
			return clicore.Usagef("-rules: %v", err)
		}
		spawn, err := clispatial.ParseVec3CSV(spawnStr)
		if err != nil {
			return clicore.Usagef("-spawn: %v", err)
		}
		spawnSize, err := clispatial.ParseVec3CSV(spawnSizeStr)
		if err != nil {
			return clicore.Usagef("-spawn-size: %v", err)
		}
		goalItems := splitBoidPoints(goalStr)
		avoidItems := splitBoidPoints(avoidStr)
		forceFields, err := fields.Parse()
		if err != nil {
			return err
		}

		doc := BoidsResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "boids", Diagnostics: []diag.Diagnostic{}},
			Agent:      agentPath,
			World:      worldPath,
			Rules:      rules,
			Seed:       seed,
			Fields:     forceFields,
		}

		var world *sceneclothedit1.Scene
		if worldPath != "" {
			wsc, wds, _, werr := clibakemaps.LoadBakeInput(worldPath)
			doc.Diagnostics = append(doc.Diagnostics, wds...)
			if werr != nil {
				return werr
			}
			if diag.HasErrors(wds) {
				return a.FinishReport(asJSON, &doc, &doc.JSONResult, nil)
			}
			world = wsc
		}
		goal, err := resolveBoidPoints(world, goalItems, "-goal")
		if err != nil {
			return err
		}
		predators, err := resolveBoidPoints(world, avoidItems, "-avoid")
		if err != nil {
			return err
		}

		agent, ads, stem, aerr := clibakemaps.LoadBakeInput(agentPath)
		doc.Diagnostics = append(doc.Diagnostics, ads...)
		if aerr != nil {
			return aerr
		}
		if diag.HasErrors(ads) {
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, nil)
		}
		var agentDoc *gltf.Document
		if ext := strings.ToLower(filepath.Ext(agentPath)); ext == ".glb" || ext == ".gltf" {
			abs, err := filepath.Abs(agentPath)
			if err != nil {
				return err
			}
			if agentDoc, err = modelfile.LoadFS(os.DirFS(filepath.Dir(abs)), filepath.Base(abs)); err != nil {
				return fmt.Errorf("boids: read agent animations: %w", err)
			}
		}

		bodyRadius := boidBodyRadius(agent) * scale
		if separation == 0 {
			separation = 3 * bodyRadius
		}
		doc.BodyRadius, doc.Separation = round6(bodyRadius), round6(separation)
		doc.Goal, doc.Predators = goal, predators

		opts := sceneboids.BoidOptions{
			Count: count, Frames: frames, FPS: fps, Substeps: substeps, Seed: seed,
			Rules: rules, Eval: eval, Fuzziness: fuzziness,
			MaxSpeed: maxSpeed, MinSpeed: minSpeed, MaxAcc: maxAcc, MaxAngVel: maxAng,
			Banking: banking, Pitch: pitch, Height: height,
			Separation: separation, FlockRadius: flockRadius, LookAhead: lookAhead, AvoidRadius: avoidRadius,
			AverageSpeed: avgSpeed, Wander: wander, Level: level, LeaderDistance: leaderDist,
			SpawnCenter: spawn, SpawnSize: spawnSize, Goal: goal, Predators: predators,
			BodyRadius: bodyRadius, Forward: forward, Fields: forceFields,
		}
		if err := sceneboids.ValidateBoidOptions(&opts); err != nil {
			return clicore.Usagef("%v", strings.TrimPrefix(err.Error(), "scene: "))
		}
		res, err := sceneboids.SimulateBoids(world, opts)
		if err != nil {
			return err
		}
		doc.Stats = res.Stats

		glb, exp, err := sceneboids.ExportBoidsGLB(res, sceneboids.BoidExportOptions{
			Name: stem, Agent: agent, AgentDoc: agentDoc, AgentClip: agentClip,
			World: world, IncludeWorld: includeWorld, Scale: scale, Seed: seed,
		})
		if err != nil {
			return err
		}
		doc.Export = exp
		doc.OriginalKeyframes = exp.Channels * frames
		doc.Keyframes = doc.OriginalKeyframes
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := WriteBytesAtomic(out, glb); err != nil {
			return err
		}
		if decimate > 0 {
			drep, err := animrootmotion.DecimateAnimGLB(out, out, animrootmotion.AnimDecimateOptions{
				Clip: sceneboids.BoidsClipName, PosTol: decimate, PosTolSet: true, RotTolDeg: decimateRot, RotTolSet: true,
			})
			if err != nil {
				return err
			}
			doc.OriginalKeyframes, doc.Keyframes = drep.OriginalKeyframes, drep.OutputKeyframes
			if glb, err = os.ReadFile(out); err != nil {
				return err
			}
		}
		doc.File, doc.Bytes = out, len(glb)

		doc.Report = reportPath
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetIndent("", "  ")
		if err := enc.Encode(struct {
			Agent      string                      `json:"agent"`
			World      string                      `json:"world,omitempty"`
			File       string                      `json:"file"`
			Rules      []sceneboids.BoidRuleWeight `json:"rules"`
			BodyRadius float64                     `json:"bodyRadius"`
			Separation float64                     `json:"separation"`
			Seed       int64                       `json:"seed"`
			Fields     []scenesculpt.ForceField    `json:"fields,omitempty"`
			Stats      sceneboids.BoidStats        `json:"stats"`
			Export     sceneboids.BoidExportReport `json:"export"`
			Keyframes  int                         `json:"keyframes"`
		}{agentPath, worldPath, out, rules, doc.BodyRadius, doc.Separation, seed, opts.Fields, res.Stats, exp, doc.Keyframes}); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(reportPath), 0o755); err != nil {
			return err
		}
		if err := WriteBytesAtomic(reportPath, buf.Bytes()); err != nil {
			return err
		}

		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			st := res.Stats
			fmt.Fprintf(w, "baked %d boids over %d frames at %g fps -> %s (%d bytes, %d keyframes); min separation %.3f m, mean speed %.3f m/s, %d world collisions; report %s\n",
				st.Count, st.Frames, st.FPS, out, len(glb), doc.Keyframes, st.MinSeparationSettled, st.MeanSpeed, st.WorldCollisions, reportPath)
		})
	}
}

// parseBoidRules reads rule[:weight],... in brain order.
func parseBoidRules(s string) ([]sceneboids.BoidRuleWeight, error) {
	var rules []sceneboids.BoidRuleWeight
	for _, item := range strings.Split(s, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		name, weightStr, hasWeight := strings.Cut(item, ":")
		r := sceneboids.BoidRuleWeight{Rule: strings.TrimSpace(name), Weight: 1}
		if hasWeight {
			w, err := strconv.ParseFloat(strings.TrimSpace(weightStr), 64)
			if err != nil || math.IsNaN(w) || math.IsInf(w, 0) || w < 0 {
				return nil, fmt.Errorf("rule %q weight must be a number >= 0", r.Rule)
			}
			r.Weight = w
		}
		rules = append(rules, r)
	}
	if len(rules) == 0 {
		return nil, fmt.Errorf("want at least one of %s", strings.Join(sceneboids.BoidRules, ", "))
	}
	return rules, nil
}

func splitBoidPoints(s string) []string {
	var items []string
	for _, it := range strings.Split(s, ";") {
		if it = strings.TrimSpace(it); it != "" {
			items = append(items, it)
		}
	}
	return items
}

// resolveBoidPoints reads each item as x,y,z or as the world position of the -world node so named.
func resolveBoidPoints(world *sceneclothedit1.Scene, items []string, flagName string) ([][3]float64, error) {
	var pts [][3]float64
	for _, it := range items {
		if strings.Count(it, ",") == 2 {
			p, err := clispatial.ParseVec3CSV(it)
			if err != nil {
				return nil, clicore.Usagef("%s: %v", flagName, err)
			}
			pts = append(pts, p)
			continue
		}
		if world == nil || world.Built == nil {
			return nil, clicore.Usagef("%s: %q is not x,y,z, and a node name needs -world", flagName, it)
		}
		layers := make([]string, 0, len(world.Built.Layers))
		for name := range world.Built.Layers {
			layers = append(layers, name)
		}
		sort.Strings(layers)
		found := false
		for _, ln := range layers {
			if n := world.Built.Layers[ln].FindByName(it); n != nil {
				p := n.WorldTransform().Pos
				pts = append(pts, [3]float64{float64(p.X), float64(p.Y), float64(p.Z)})
				found = true
				break
			}
		}
		if !found {
			return nil, clicore.Usagef("%s: -world has no node %q", flagName, it)
		}
	}
	return pts, nil
}

// boidBodyRadius is half the agent's largest extent, its collision radius at scale 1.
func boidBodyRadius(sc *sceneclothedit1.Scene) float64 {
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, wm := range sceneclothedit3.WorldMeshes(sc) {
		for _, v := range wm.Verts {
			for a := range 3 {
				lo[a], hi[a] = math.Min(lo[a], v[a]), math.Max(hi[a], v[a])
			}
		}
	}
	r := 0.0
	for a := range 3 {
		if hi[a] > lo[a] {
			r = math.Max(r, 0.5*(hi[a]-lo[a]))
		}
	}
	if r == 0 {
		return 0.5
	}
	return r
}

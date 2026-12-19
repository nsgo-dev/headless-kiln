package cli

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/collision"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
)

var ragdollCommand = &command{
	name:    "ragdoll",
	args:    "<rigged.glb>",
	summary: "Simulate a rigged character as a ragdoll of per-bone rigid bodies and joint limits and bake its fall into a skeletal clip",
	define:  defineRagdoll,
}

type ragdollResult struct {
	result
	Input string `json:"input"`
	// Rig is the -rig file, empty when the ragdoll was fitted to the model.
	Rig      string                            `json:"rig,omitempty"`
	File     string                            `json:"file,omitempty"`
	Bytes    int                               `json:"bytes,omitempty"`
	Impulses []animrootmotion.RagdollImpulse   `json:"impulses,omitempty"`
	Bake     *animrootmotion.RagdollBakeReport `json:"bake,omitempty"`
}

func defineRagdoll(a *app, fs *flag.FlagSet) func([]string) error {
	var (
		rigPath   string
		out       string
		clipName  string
		fromClip  string
		fromTime  float64
		impulses  multiFlag
		groundStr string
		colliders string
		duration  float64
		fps       int
		substeps  int
		seed      int64
		blendIn   float64
		motor     float64
		asJSON    bool
	)
	fs.StringVar(&rigPath, "rig", "", "ragdoll `file` (*.ragdoll.yaml) from kiln collision -ragdoll; without it one is fitted to the model's skin for a 70 kg character")
	fs.StringVar(&out, "o", "", "output `file` (.glb): the input with the baked clip added (default out/<name>-ragdoll.glb)")
	fs.StringVar(&clipName, "clip-name", "ragdoll", "`name` of the baked clip")
	fs.StringVar(&fromClip, "from-clip", "", "start from the pose and velocities of the clip `name` at -from-time (a death fall from a run) instead of standing still in the rest pose")
	fs.Float64Var(&fromTime, "from-time", 0, "time in `seconds` into -from-clip to start from")
	fs.Var(&impulses, "impulse", "hit `bone:x,y,z`: an impulse in N*s at the centre of the bone's body at the first frame (repeatable)")
	fs.StringVar(&groundStr, "ground", "", "add a static floor whose top is at this height `y` in metres")
	fs.StringVar(&colliders, "colliders", "", "scene or model `file` whose geometry the ragdoll collides with, held still")
	fs.Float64Var(&duration, "duration", animrootmotion.DefaultRagdollDuration, "`seconds` to simulate")
	fs.IntVar(&fps, "fps", animrootmotion.DefaultRagdollFPS, "key `rate` of the baked clip, per second")
	fs.IntVar(&substeps, "substeps", animrootmotion.DefaultRagdollSubsteps, "simulation substeps `N` per key")
	fs.Int64Var(&seed, "seed", 0, "nonzero `seed` of a small random spin on every body, so a balanced pose topples")
	fs.Float64Var(&blendIn, "blend-in", 0, "crossfade from -from-clip, which keeps playing, into the simulation over this many `seconds`")
	fs.Float64Var(&motor, "motor", 0, "powered ragdoll `strength` in [0, 1]: each joint pulls toward the -from-clip pose (the rest pose without one); 0 is limp")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("ragdoll takes one rigged .glb file, got %d arguments", len(args))
		}
		inPath := args[0]
		if !strings.EqualFold(filepath.Ext(inPath), ".glb") {
			return usagef("ragdoll input %q must be a .glb file", inPath)
		}
		finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
		switch {
		case !finite(duration) || duration <= 0 || duration > 600:
			return usagef("-duration must be in (0, 600] seconds, got %v", duration)
		case fps < 1 || fps > animcore.MaxFPS:
			return usagef("-fps must be in [1, %d], got %d", animcore.MaxFPS, fps)
		case substeps < 1 || substeps > 1000:
			return usagef("-substeps must be in [1, 1000], got %d", substeps)
		case !finite(fromTime) || fromTime < 0:
			return usagef("-from-time must be >= 0, got %v", fromTime)
		case !finite(blendIn) || blendIn < 0:
			return usagef("-blend-in must be >= 0, got %v", blendIn)
		case !finite(motor) || motor < 0 || motor > 1:
			return usagef("-motor must be in [0, 1], got %v", motor)
		case fromClip == "" && fromTime != 0:
			return usagef("-from-time needs -from-clip")
		case fromClip == "" && blendIn != 0:
			return usagef("-blend-in needs -from-clip")
		case blendIn > duration:
			return usagef("-blend-in %gs is longer than -duration %gs", blendIn, duration)
		case strings.TrimSpace(clipName) == "":
			return usagef("-clip-name must not be empty")
		}
		var hits []animrootmotion.RagdollImpulse
		for _, s := range impulses {
			bone, vec, ok := strings.Cut(s, ":")
			if !ok || strings.TrimSpace(bone) == "" {
				return usagef("-impulse expects bone:x,y,z, got %q", s)
			}
			v, err := parseRigidVec("-impulse "+bone, vec)
			if err != nil {
				return err
			}
			hits = append(hits, animrootmotion.RagdollImpulse{Bone: strings.TrimSpace(bone), Impulse: v})
		}
		ground := strings.TrimSpace(groundStr) != ""
		var groundY float64
		if ground {
			v, err := parseFloatList(groundStr)
			if err != nil || len(v) != 1 || !finite(v[0]) {
				return usagef("-ground expects a height y, got %q", groundStr)
			}
			groundY = v[0]
		}
		if out == "" {
			out = filepath.Join("out", sanitizeFilePart(strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath)))+"-ragdoll.glb")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o must end in .glb, got %q", out)
		}
		var rag *collision.Ragdoll
		if rigPath != "" {
			data, err := os.ReadFile(rigPath)
			if err != nil {
				return err
			}
			if rag, err = parseRagdollRig(data); err != nil {
				return usagef("-rig %s: %v", rigPath, err)
			}
		}

		doc := ragdollResult{result: result{Version: jsonVersion, Command: "ragdoll", Diagnostics: []diag.Diagnostic{}}, Input: inPath, Rig: rigPath, Impulses: hits}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.finish(asJSON, &doc, &doc.result)
		}
		glb, err := os.ReadFile(inPath)
		if err != nil {
			return fail(err)
		}
		if rag == nil {
			sc, ds, _, err := loadModelGLB(inPath, modelVars{})
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if err != nil {
				return fail(err)
			}
			if diag.HasErrors(ds) {
				return a.finish(asJSON, &doc, &doc.result)
			}
			if rag, err = fitRagdoll(sc, collision.DefaultRagdollMass); err != nil {
				return fail(err)
			}
		}
		var tris [][3][3]float64
		if colliders != "" {
			sc, ds, _, err := loadBakeInput(colliders)
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if err != nil {
				return fail(fmt.Errorf("-colliders: %w", err))
			}
			if diag.HasErrors(ds) {
				return a.finish(asJSON, &doc, &doc.result)
			}
			for _, t := range visualTriangles(sc) {
				tris = append(tris, [3][3]float64{{t[0].X, t[0].Y, t[0].Z}, {t[1].X, t[1].Y, t[1].Z}, {t[2].X, t[2].Y, t[2].Z}})
			}
			if len(tris) == 0 {
				return fail(fmt.Errorf("-colliders %s draws no geometry", colliders))
			}
		}

		res, rep, err := animrootmotion.BakeRagdoll(glb, animrootmotion.RagdollBakeOptions{
			Rig:       ragdollAnimRig(rag),
			FromClip:  fromClip,
			FromTime:  fromTime,
			Impulses:  hits,
			Ground:    ground,
			GroundY:   groundY,
			Colliders: tris,
			Duration:  duration,
			FPS:       fps,
			Substeps:  substeps,
			Seed:      seed,
			BlendIn:   blendIn,
			Motor:     motor,
			ClipName:  clipName,
		})
		if err != nil {
			return fail(err)
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return fail(err)
		}
		if err := mediaexr.WriteFile(out, res); err != nil {
			return fail(err)
		}
		doc.File, doc.Bytes, doc.Bake = out, len(res), &rep
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			settled := "still moving at the end"
			if rep.SettledAt >= 0 {
				settled = fmt.Sprintf("at rest from frame %d", rep.SettledAt)
			}
			fmt.Fprintf(w, "baked %d bodies and %d joints over %gs at %d fps (%s) -> %s clip %q (%d bytes)\n", rep.Bodies, rep.Joints, rep.Duration, rep.FPS, settled, out, clipName, len(res))
			fmt.Fprintf(w, "root %s from %v to %v; joints at most %.3g m apart and %.3g degrees past their limits\n", rep.Root, rep.RootStart, rep.RootEnd, rep.MaxJointGap, rep.MaxLimitExcessDeg)
		})
	}
}

// parseRagdollRig decodes a *.ragdoll.yaml strictly.
func parseRagdollRig(data []byte) (*collision.Ragdoll, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var r collision.Ragdoll
	if err := dec.Decode(&r); err != nil {
		return nil, err
	}
	if r.Version != collision.RagdollVersion {
		return nil, fmt.Errorf("version must be %d, got %d", collision.RagdollVersion, r.Version)
	}
	if len(r.Bodies) == 0 {
		return nil, fmt.Errorf("no bodies")
	}
	return &r, nil
}

// ragdollAnimRig is r as anim.BakeRagdoll takes it.
func ragdollAnimRig(r *collision.Ragdoll) animrootmotion.RagdollRig {
	var out animrootmotion.RagdollRig
	for _, b := range r.Bodies {
		ab := animrootmotion.RagdollBody{Bone: b.Bone, Shape: string(b.Shape), Center: b.Center, Rotation: b.Rotation, Radius: b.Radius, Height: b.Height, Mass: b.Mass}
		if b.HalfExtents != nil {
			ab.HalfExtents = *b.HalfExtents
		}
		out.Bodies = append(out.Bodies, ab)
	}
	for _, j := range r.Joints {
		out.Joints = append(out.Joints, animrootmotion.RagdollJoint{
			Parent: j.Parent, Child: j.Child, Type: j.Type, Anchor: j.Anchor, Axis: j.Axis,
			Swing1Deg: j.Swing1Deg, Swing2Deg: j.Swing2Deg, TwistMinDeg: j.TwistMinDeg, TwistMaxDeg: j.TwistMaxDeg,
		})
		if j.Bend != nil {
			out.Joints[len(out.Joints)-1].Bend = &animrootmotion.RagdollBend{MinDeg: j.Bend.MinDeg, MaxDeg: j.Bend.MaxDeg}
		}
	}
	out.IgnorePairs = r.IgnorePairs
	return out
}

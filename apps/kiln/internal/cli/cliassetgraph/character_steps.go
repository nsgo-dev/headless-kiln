package cliassetgraph

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/basebody"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/gen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
)

// chainStep runs the kiln command args as a local step that reads p.cur and reads, and writes out, which then becomes p.cur.
func (p *CharacterRun) chainStep(step, out, note string, args []string, reads ...string) (clicore.CharacterStep, error) {
	st, err := p.local(step, clicore.InputsOf(args, append([]string{p.cur}, reads...)...), note, []string{out}, func() error { return p.sub(args...) })
	if err == nil {
		p.cur = out
	}
	return st, err
}

// meshStep scales the model to the character's height on the ground first, so every later step, the clips' strides and the rig's springs included, works in metres, then decimates it to the budget, keeping the face finer where kiln mesh can. It scales by the height, not the largest extent, since a T-pose's arms or a prop held sideways can reach wider than the character is tall.
func (p *CharacterRun) meshStep() (clicore.CharacterStep, error) {
	g := &p.C.Game
	out := p.file("-mesh.glb")
	// A generated model's UV atlas is cut into many charts; decimating across their seams keeps the budget for the shape.
	args := []string{"mesh", p.cur, "-o", out, "-center", "-ground", "-normalize-height", clispatial.Num(p.C.Height), "-target-tris", strconv.Itoa(g.Tris), "-protect", "head", "-max-texture", strconv.Itoa(g.Texture), "-free-seams"}
	return p.chainStep(clicore.StepMesh, out, "", args)
}

// textureStep paints the concept views over the generated colours, whose lighting the generator baked in.
func (p *CharacterRun) textureStep() (clicore.CharacterStep, error) {
	out := p.file("-textured.glb")
	args := []string{"project", p.cur, "-o", out, "-size", strconv.Itoa(p.C.Game.Texture)}
	var views []string
	for _, v := range p.C.Views {
		if slices.Contains(clicore.ProjectViews, v) {
			path := gen.ViewPath(p.viewsDir, v)
			args = append(args, "-view", v+"="+path)
			views = append(views, path)
		}
	}
	if len(views) == 0 {
		return clicore.CharacterStep{State: "skipped", Note: "no front, back, left or right view to paint"}, nil
	}
	// Flatten the shading painted into the views and, where no view sees, keep the model's own texture matched to the views' colours, rather than spreading the seen colours over the hidden parts.
	args = append(args, "-flatten", "-fill", "texture")
	// kiln project -parts splits the model into part materials, and so does kiln mesh -toon, which splits every material it is given again: only one of them may split, and the toon step's split is the one that carries the toon looks.
	if p.C.Game.Look != "toon" {
		args = append(args, "-parts")
	}
	// The face takes a texture of its own at the concept's resolution, as a generated model's atlas gives the head few texels; not where the parts' own face replaces the model's.
	if p.C.Parts.Face == nil || p.C.KeepsSurface() {
		args = append(args, "-face-texture", "-face-eyes")
	}
	p.Projected = true
	return p.chainStep(clicore.StepTexture, out, "", args, views...)
}

// toonStep splits the model into face, skin, hair and cloth, each with a toon material of its own, before the rig, so every later file carries them.
func (p *CharacterRun) toonStep() (clicore.CharacterStep, error) {
	out := p.file("-toon.glb")
	return p.chainStep(clicore.StepToon, out, "", p.ToonArgs(p.cur, out))
}

// toonArgs is the kiln mesh -toon command the toon step runs from in to out.
func (p *CharacterRun) ToonArgs(in, out string) []string {
	args := []string{"mesh", in, "-o", out, "-toon"}
	if f := p.C.Game.ToonFlat; f != nil {
		args = append(args, "-toon-flat", clispatial.Num(*f))
	} else if keep := clicore.ToonFlatKeep(p.C, p.Projected); len(keep) == len(clicore.ToonParts) {
		args = append(args, "-toon-flat", "0")
	} else if len(keep) > 0 {
		args = append(args, "-toon-flat-keep", strings.Join(keep, ","))
	}
	return args
}

// rigReport is the file the rig step keeps kiln rig's report in, which the review step frames the face from.
func (p *CharacterRun) rigReport() string { return p.file("-rig.json") }

func (p *CharacterRun) rigStep() (clicore.CharacterStep, error) {
	out := p.file("-rigged.glb")
	args := []string{"rig", p.cur, "-o", out}
	if len(p.C.Game.Chains) > 0 {
		args = append(args, "-chains", strings.Join(p.C.Game.Chains, ","))
	}
	inputs := []string{p.cur}
	if p.C.Parts.Body != nil {
		front, back := gen.ViewPath(p.viewsDir, "front"), gen.ViewPath(p.viewsDir, "back")
		args = append(args, "-body", "-body-front", front, "-body-back", back)
		if t := p.C.Parts.Body.Template; t != "" && t != basebody.TemplateAnimeFemale {
			args = append(args, "-body-template", t)
		}
		if len(p.C.Parts.Outfit) > 0 {
			args = append(args, "-outfit", strings.Join(p.C.Parts.Outfit, ","))
			if p.C.Parts.OutfitFit != "" {
				args = append(args, "-outfit-fit", p.C.Parts.OutfitFit)
			}
		}
		if p.C.Parts.ClothFrom != "" {
			args = append(args, "-cloth-from", p.C.Parts.ClothFrom)
		}
		if p.C.KeepsSurface() {
			args = append(args, "-body-keep-surface")
			if p.C.TemplateHands() {
				args = append(args, "-body-hands", sceneassembly.HandsTemplate)
			}
		}
		inputs = append(inputs, front, back)
	}
	// The springs' version stands for the rig's chains and weights: a work dir rigged before they changed is rigged again.
	settings := append(slices.Clone(args), fmt.Sprintf("springs=%d", animbvh.SpringSetupVersion))
	st, err := p.local(clicore.StepRig, clicore.InputsOf(settings, inputs...), "", []string{out, p.rigReport()}, func() error {
		data, err := p.subOut(args...)
		if err != nil {
			return err
		}
		return os.WriteFile(p.rigReport(), data, 0o644)
	})
	if err == nil {
		p.cur = out
	}
	return st, err
}

// expressionsStep adds the face shapes. They are dense morph targets on every vertex of each part they move, so the file grows with the budget times the shapes; a model NSGo Game would refuse for its size fails here, where the fix is plain, rather than in the clips step that loads it next.
func (p *CharacterRun) expressionsStep() (clicore.CharacterStep, error) {
	g := &p.C.Game
	out := p.file("-face.glb")
	sets := g.Expressions
	inputs := []string{p.cur}
	// A face built from parts carries every VRM expression, and its shapes move it alone.
	var parts []string
	if f := p.C.Parts.Face; f != nil {
		if !slices.Contains(sets, "vrm") {
			sets = append([]string{"vrm"}, sets...)
		}
		front := gen.ViewPath(p.viewsDir, "front")
		parts = []string{"-face-parts", front, "-face-blush=" + strconv.FormatBool(f.HasBlush())}
		inputs = append(inputs, front)
		// The hair is built on the face's head template, in the same pass that lays it, from where its registration placed the concept.
		if len(p.C.Parts.Hair) > 0 {
			back := gen.ViewPath(p.viewsDir, "back")
			parts = append(parts, "-hair-parts", back, "-hair-kinds", strings.Join(p.C.HairKindsOf(), ","))
			if from := p.C.HairFrom(); from != gen.HairSources[0] {
				parts = append(parts, "-hair-from", from)
			}
			// Over the model's own surface the face is only measured, to place the hair's chains along the model's locks, and the painted face keeps its decals.
			if p.C.KeepsSurface() {
				parts = append(parts, "-parts-keep-surface")
			}
			inputs = append(inputs, back)
		}
	}
	key := append([]string{"mesh", p.cur, "-o", out, "-add-shapes", strings.Join(sets, ",")}, parts...)
	// Whether the face is painted follows from the model alone, so it is looked for only when the step runs, not on every run that finds the step's output current.
	detect := g.ExpressionsDefaulted && !slices.Contains(sets, "vrm")
	if detect {
		key = append(key, "vrm if painted")
	}
	st, err := p.local(clicore.StepExpressions, clicore.InputsOf(key, inputs...), "", []string{out}, func() error {
		if detect && climesh.PaintedFace(p.cur) {
			sets = append([]string{"vrm"}, sets...)
		}
		args := append([]string{"mesh", p.cur, "-o", out, "-add-shapes", strings.Join(sets, ",")}, parts...)
		if err := p.sub(args...); err != nil {
			return err
		}
		if _, err := climesh.ConvertToGLB(out, ""); err != nil {
			return fmt.Errorf("NSGo Game cannot load %s with the %s shapes on %d triangles (%w); lower game.tris or drop a set from game.expressions", out, strings.Join(sets, " and "), g.Tris, err)
		}
		return nil
	})
	if err == nil {
		p.cur = out
	}
	return st, err
}

// clipsFile, beside the clips model, lists each clip's length, which the review step plays it for.
func (p *CharacterRun) clipsFile() string { return p.file("-clips.json") }

func (p *CharacterRun) clipsStep() (clicore.CharacterStep, error) {
	out := p.file("-clips.glb")
	settings := []string{"clips=" + strings.Join(p.C.Game.Clips, ","), "springs=baked"}
	note := ""
	in := p.cur
	st, err := p.local(clicore.StepClips, clicore.InputsOf(settings, in), note, []string{out, p.clipsFile()}, func() error {
		var clips []clicore.CharacterClip
		src := in
		for _, c := range p.C.Game.Clips {
			args := []string{"clip", c, src, "-o", out}
			data, err := p.subOut(args...)
			if err != nil {
				return err
			}
			var doc clispatial.ClipResult
			if err := json.Unmarshal(data, &doc); err != nil {
				return fmt.Errorf("kiln clip %s: %w", c, err)
			}
			if doc.Gait == nil || doc.Gait.Duration <= 0 {
				return fmt.Errorf("kiln clip %s reported no duration", c)
			}
			gr := doc.Gait
			cl := clicore.CharacterClip{Name: c, Duration: gr.Duration, Lift: gr.Height}
			if !gr.InPlace {
				cl.Travel = max(gr.Speed*gr.Duration, gr.Distance)
			}
			if sp := doc.Springs; sp != nil {
				cl.SpringSeam, cl.HairHits, cl.SkirtHits = sp.Seam, sp.HairHits, sp.SkirtHits
			}
			clips = append(clips, cl)
			if doc.Springs != nil {
				// kiln clip bakes the rig's hair and skirt springs into every clip, so a game without spring bones and the review show them moving.
				note = fmt.Sprintf("%d spring chains baked into every clip", doc.Springs.Chains)
			}
			src = out
		}
		data, err := json.MarshalIndent(clips, "", "  ")
		if err != nil {
			return err
		}
		return os.WriteFile(p.clipsFile(), append(data, '\n'), 0o644)
	})
	if st.State == "ran" {
		st.Note = note
	}
	if err == nil {
		p.cur = out
	}
	return st, err
}

// vrmArgs is the kiln command that writes in as a VRM to out, with the character's name and game.authors in its meta, or nil with the reason when it cannot: the character names no author, which a VRM's meta requires.
func (p *CharacterRun) VrmArgs(in, out string) ([]string, string) {
	if len(p.C.Game.Authors) == 0 {
		return nil, "a VRM's meta needs an author: list them in game.authors"
	}
	args := []string{"vrm", in, "-o", out, "-name", p.C.Name}
	for _, au := range p.C.Game.Authors {
		args = append(args, "-author", au)
	}
	return args, ""
}

// exportStep writes the deliverables into export/: the game .glb with its LOD chain and import sidecar, a .vrm and a USD-ready .glb, one level with no LOD nodes, which Apple's USDZ tools would show all at once. They carry the materials of the model they come from: the toon look only when the toon step gave the model toon materials.
func (p *CharacterRun) exportStep() (clicore.CharacterStep, error) {
	g := &p.C.Game
	dir := filepath.Join(p.dir, "export")
	var runs [][]string
	var outputs, notes []string
	var usd, lodGLB string
	for _, kind := range g.Export {
		switch kind {
		case "glb":
			out := filepath.Join(dir, p.name+".glb")
			args := []string{"mesh", p.cur, "-o", out}
			// Level 0 is the budget mesh the mesh step already decimated, the face kept finer; the coarser levels are seen from too far for a finer face to show, so they decimate evenly and land near their ratios.
			if len(g.LODs) > 1 {
				args = append(args, "-lods", clispatial.JoinNums(g.LODs))
				lodGLB = out
				// Expressions show only up close: the finest level alone carries them, which keeps the file within what NSGo Game loads, and the coarser ones the face decals' alone.
				if g.Rigged() && len(g.Expressions) > 0 {
					args = append(args, "-lod-shapes", "1")
				}
			} else if len(g.LODs) == 1 && g.LODs[0] < 1 {
				args = append(args, "-decimate", clispatial.Num(g.LODs[0]))
			}
			runs, outputs = append(runs, args), append(outputs, out)
		case "vrm":
			out := filepath.Join(dir, p.name+".vrm")
			args, why := p.VrmArgs(p.cur, out)
			if args == nil {
				notes = append(notes, "no .vrm: "+why)
				p.doc.Warnings = append(p.doc.Warnings, "no "+out+": "+why)
				continue
			}
			runs, outputs = append(runs, args), append(outputs, out)
		case "usd":
			usd = filepath.Join(dir, p.name+"-usd.glb")
			runs, outputs = append(runs, []string{"mesh", p.cur, "-o", usd}), append(outputs, usd)
		}
	}
	var settings []string
	for _, r := range runs {
		settings = append(settings, strings.Join(r, " "))
	}
	in := p.cur
	var made []string
	st, err := p.local(clicore.StepExport, clicore.InputsOf(settings, in), clicore.JoinNotes(notes...), outputs, func() error {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		for _, r := range runs {
			data, err := p.subOut(r...)
			if err != nil {
				return err
			}
			if r[0] == "mesh" && r[2] == "-o" && r[3] == lodGLB {
				made = append(made, p.checkLODs(data)...)
			}
		}
		// A file NSGo Game refuses, such as one past its decoded geometry cap, fails here rather than in the game.
		for _, out := range outputs {
			if strings.HasSuffix(out, ".glb") {
				if _, err := climesh.ConvertToGLB(out, ""); err != nil {
					return fmt.Errorf("NSGo Game cannot load %s: %w", out, err)
				}
			}
			if fi, err := os.Stat(out); err == nil {
				made = append(made, fmt.Sprintf("%s %.1f MB", filepath.Base(out), float64(fi.Size())/1e6))
			}
		}
		return nil
	})
	if st.State == "ran" {
		st.Note = clicore.JoinNotes(append(notes, made...)...)
	}
	if err == nil && usd != "" && st.State != "planned" {
		issues, err := clicore.UsdIssues(usd)
		if err != nil {
			return st, err
		}
		for _, is := range issues {
			p.doc.Warnings = append(p.doc.Warnings, usd+" is not USD-ready: "+is)
		}
	}
	return st, err
}

// checkLODs reads kiln mesh's report of a LOD chain, warns about each level that kept more than lodSlack past its ratio, and returns the levels' triangle counts, their share of level 0 and the coarser levels' largest deviation from it for the step's note.
func (p *CharacterRun) checkLODs(data []byte) []string {
	var doc struct {
		LODs []clicore.LodLevelResult `json:"lods"`
	}
	if json.Unmarshal(data, &doc) != nil || len(doc.LODs) == 0 {
		return nil
	}
	base := doc.LODs[0].Triangles
	counts := make([]string, len(doc.LODs))
	var devs []string
	for i, l := range doc.LODs {
		counts[i] = fmt.Sprintf("%d (%.0f%%)", l.Triangles, 100*float64(l.Triangles)/float64(max(base, 1)))
		// The face decals every level keeps whole are no part of the share a level decimates to.
		kept := l.KeptTriangles
		want := float64(base-kept) * l.Ratio / doc.LODs[0].Ratio
		if i > 0 && float64(l.Triangles-kept) > want*(1+clicore.LodSlack) {
			p.doc.Warnings = append(p.doc.Warnings, fmt.Sprintf("LOD %d kept %d triangles, %.0f%% of level 0 against its ratio of %g: seams or borders held the decimator back", i, l.Triangles, 100*float64(l.Triangles)/float64(base), l.Ratio))
		}
		if i > 0 && l.Deviation != nil {
			devs = append(devs, fmt.Sprintf("%.1f", l.Deviation.Max*1000))
		}
	}
	out := []string{"LOD triangles " + strings.Join(counts, "/")}
	if len(devs) > 0 {
		out = append(out, "LOD max deviation "+strings.Join(devs, "/")+" mm")
	}
	return out
}

// sceneStep lays the finished model in a studio scene in the character's look; the model is already at height on the ground.
func (p *CharacterRun) sceneStep() (clicore.CharacterStep, error) {
	args := []string{"import", p.cur, "-o", p.scene, "-look", p.C.Game.Look}
	return p.local(clicore.StepScene, clicore.InputsOf(args, p.cur), "", []string{p.scene}, func() error { return p.sub(args...) })
}

// target is the scene object the import made for the model, which the review frames.
func (p *CharacterRun) target() string {
	return clicore.SanitizeFilePart(strings.TrimSuffix(filepath.Base(p.cur), filepath.Ext(p.cur)))
}

func (p *CharacterRun) turntable() (clicore.CharacterStep, error) {
	lookPath := p.A.LookPath
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	anim := filepath.Join(p.turnDir, "anim.gif")
	flagAnim, note := "-gif", ""
	if _, err := lookPath("ffmpeg"); p.mp4 && err == nil {
		anim, flagAnim = filepath.Join(p.turnDir, "anim.mp4"), "-mp4"
	} else if p.mp4 {
		note = "ffmpeg is not on PATH, so the turntable is a GIF"
	}
	// kiln turntable frames a scene's subject without its floor. The bounding box frames it tighter than its sphere, which a prop held out to one side widens, so the figure stays large in the portrait frame.
	args := append([]string{"turntable", p.scene, "-o", p.turnDir, flagAnim, "-frames", strconv.Itoa(p.frames), "-size", p.size.String(), "-fit", "box", "-margin", clicore.TurntableMargin}, p.antialias()...)
	settings := args[4:len(args):len(args)]
	return p.local(clicore.StepTurntable, clicore.InputsOf(settings, p.scene, p.cur), note, []string{anim, filepath.Join(p.turnDir, "contact.png")}, func() error {
		return p.sub(append(args, "-device", p.device)...)
	})
}

// antialias is the -ss and -msaa every turntable and review render takes: a toon model's outlines and thin props stair-step without them.
func (p *CharacterRun) antialias() []string {
	return []string{"-ss", strconv.Itoa(p.ss), "-msaa", "4"}
}

// reviewStep renders what a person checks before shipping: the views sheet, a close-up of the face and a contact sheet of every clip.
func (p *CharacterRun) reviewStep() (clicore.CharacterStep, error) {
	dir := filepath.Join(p.dir, "review")
	views, face := filepath.Join(dir, "views.png"), filepath.Join(dir, "face.png")
	outputs := []string{views, face}
	reads := []string{p.scene, p.cur}
	var clips []clicore.CharacterClip
	hasClips := p.C.Game.Rigged() && len(p.C.Game.Clips) > 0
	if hasClips {
		reads = append(reads, p.clipsFile())
		if data, err := os.ReadFile(p.clipsFile()); err == nil {
			if err := json.Unmarshal(data, &clips); err != nil {
				return clicore.CharacterStep{}, fmt.Errorf("%s: %w", p.clipsFile(), err)
			}
		}
		for _, c := range p.C.Game.Clips {
			outputs = append(outputs, filepath.Join(dir, "clips", c, "contact.png"))
		}
	}
	if p.C.Game.Rigged() {
		reads = append(reads, p.rigReport())
	}
	// The face's score against the front view, for a character exported as a .glb with a face to score.
	front := gen.ViewPath(p.viewsDir, "front")
	exported := filepath.Join(p.dir, "export", p.name+".glb")
	score := filepath.Join(dir, "score.json")
	scored := p.C.Game.Rigged() && slices.Contains(p.C.Game.Export, "glb") && clicore.AllExist(front)
	if scored {
		reads = append(reads, front)
		outputs = append(outputs, score)
	}
	target := p.target()
	aa := p.antialias()
	settings := append([]string{"size=" + p.size.String(), "target=" + target, "fps=" + strconv.Itoa(clicore.ReviewFPS)}, aa...)
	return p.local(clicore.StepReview, clicore.InputsOf(settings, reads...), "", outputs, func() error {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		if err := p.sub(append([]string{"views", p.scene, "-o", views, "-target", target, "-size", p.size.String(), "-device", p.device}, aa...)...); err != nil {
			return err
		}
		eye, at := p.faceCamera()
		side := strconv.Itoa(min(p.size.W, p.size.H))
		if err := p.sub(append([]string{"render", p.scene, "-o", face, "-size", side + "x" + side, "-cam-pos", eye, "-look-at", at, "-device", p.device}, aa...)...); err != nil {
			return err
		}
		frameSize := clicore.Size{W: max(max(p.size.W, p.size.H)/2, 16), H: max(min(p.size.W, p.size.H)/2, 12)}
		for _, c := range clips {
			cut, err := p.writeClipCutscene(c)
			if err != nil {
				return err
			}
			eye, at := p.clipCamera(c, frameSize)
			if err := p.sub(append([]string{"frames", p.scene, "-anim", cut, "-o", filepath.Join(dir, "clips", c.Name), "-fps", strconv.Itoa(clicore.ReviewFPS), "-size", frameSize.String(), "-cam-pos", eye, "-look-at", at, "-device", p.device}, aa...)...); err != nil {
				return err
			}
		}
		if scored {
			args := []string{"facescore", exported, "-concept", front, "-o", score, "-device", p.device}
			if vrm := filepath.Join(p.dir, "export", p.name+".vrm"); clicore.AllExist(vrm) {
				args = append(args, "-vrm", vrm)
			}
			if err := p.sub(args...); err != nil {
				return err
			}
		}
		return nil
	})
}

// faceCamera places the face close-up's camera in front of the rig's Head bone, at the eyes, a third of the way from its joint to the top of the head, as far away as frames the head and the hair around it; without a rig report it takes the head as the top eighth of the height.
func (p *CharacterRun) faceCamera() (eye, at string) {
	h := p.C.Height
	center := [3]float64{0, h * 0.9, 0}
	length := h / 8
	if data, err := os.ReadFile(p.rigReport()); err == nil {
		var doc clitintmask.RigResult
		if json.Unmarshal(data, &doc) == nil {
			for _, b := range doc.Bones {
				if b.Name != "Head" {
					continue
				}
				d := [3]float64{b.Tail[0] - b.Head[0], b.Tail[1] - b.Head[1], b.Tail[2] - b.Head[2]}
				if l := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2]); l > 0 {
					length = l
					center = [3]float64{b.Head[0] + d[0]*0.35, b.Head[1] + d[1]*0.35, b.Head[2] + d[2]*0.35}
				}
			}
		}
	}
	return clispatial.Vec3(center[0], center[1], center[2]+length*3.2), clispatial.Vec3(center[0], center[1], center[2])
}

// clipCamera looks at the character's left side from far enough that the whole clip stays in a frame of fs: its travel forward and a jump's rise, under the vertical field of view kiln import gives the scene's camera.
func (p *CharacterRun) clipCamera(c clicore.CharacterClip, fs clicore.Size) (eye, at string) {
	const fov = 40 * math.Pi / 180
	h := p.C.Height
	tanV := math.Tan(fov / 2)
	tanH := tanV * float64(fs.W) / float64(fs.H)
	// The body reaches about 0.45 of its height ahead of and behind the hips, arms and skirt included.
	wide, tall := c.Travel+0.9*h, 1.15*h+c.Lift
	d := max(wide/2/tanH, tall/2/tanV)
	y, z := tall/2-0.05*h, c.Travel/2
	return clispatial.Vec3(d, y+0.1*h, z), clispatial.Vec3(0, y, z)
}

// writeClipCutscene writes the timeline that plays clip c on the model for its length, beside the scene, whose file it names. A clip that keys the face's blink shape also gets a morph track playing it, in an animation file beside the cutscene: NSGo Game's timeline plays a gltfClip's joints but not its morph weights.
func (p *CharacterRun) writeClipCutscene(c clicore.CharacterClip) (string, error) {
	path := p.file("." + c.Name + ".cutscene.yaml")
	length := strconv.FormatFloat(c.Duration, 'f', 4, 64) + "s"
	body := fmt.Sprintf("version: 2\nkind: timeline\nscene: %s\nlength: %s\ntracks:\n  - id: play\n    kind: animation\n    target: %s\n    clips:\n      - {start: 0s, duration: %s, gltfClip: %s}\n", filepath.Base(p.scene), length, p.target(), length, c.Name)
	keys, err := clicore.ClipBlink(p.cur, c.Name)
	if err != nil {
		return "", err
	}
	if len(keys) > 0 {
		face := p.file("." + c.Name + ".blink.animation.yaml")
		var b strings.Builder
		fmt.Fprintf(&b, "type: animation\nversion: 1\nlength: %s\ntracks:\n- target: %s\n  property: morph.blink\n  keys:\n", strconv.FormatFloat(c.Duration, 'f', 4, 64), p.target())
		end, _ := strconv.ParseFloat(strconv.FormatFloat(c.Duration, 'f', 4, 64), 64)
		for _, k := range keys {
			// Keys on the timeline's 4-decimal length, the last one at its end.
			t, _ := strconv.ParseFloat(strconv.FormatFloat(k[0], 'f', 4, 64), 64)
			fmt.Fprintf(&b, "  - {time: %s, value: %s}\n", strconv.FormatFloat(min(t, end), 'f', -1, 64), strconv.FormatFloat(k[1], 'f', 4, 64))
		}
		if err := os.WriteFile(face, []byte(b.String()), 0o644); err != nil {
			return "", err
		}
		body += fmt.Sprintf("  - id: blink\n    kind: animation\n    target: %s\n    clips:\n      - {start: 0s, duration: %s, animation: %s}\n", p.target(), length, filepath.Base(face))
	}
	return path, os.WriteFile(path, []byte(body), 0o644)
}

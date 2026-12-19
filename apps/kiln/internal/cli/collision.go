package cli

import (
	"errors"
	"flag"
	"fmt"
	"image/color"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/collision"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sceneoffice"
)

var collisionCommand = &command{
	name:    "collision",
	args:    "<model.glb|.gltf|.obj|.stl>",
	summary: "Fit physics colliders or a ragdoll rig (per-bone colliders, mass distribution and anatomical joint limits) to a model",
	define:  defineCollision,
}

type collisionCommandResult struct {
	result
	Input     string             `json:"input"`
	Output    string             `json:"output,omitempty"`
	GLB       string             `json:"glb,omitempty"`
	Ragdoll   *collision.Ragdoll `json:"ragdoll,omitempty"`
	Collision *collisionReport   `json:"collision,omitempty"`
	// ExportFiles are the engine physics assets -export wrote.
	ExportFiles []string `json:"exportFiles,omitempty"`
}

const collisionUsage = "add game collision to the .glb as collision-only nodes NSGo Game's glTF loader reads: `shape` hull (one convex hull), box (an oriented box), capsule, decompose[:N] (an approximate convex decomposition into at most N hulls, default 32, at most 64), or bones[:capsule|box] (for a skinned model, a hitbox per bone fitted to the vertices whose largest weight is that bone's, as a child of the joint named <bone>-capsulecolonly or <bone>-boxcolonly); every hull keeps at most 256 corners"

// colliderSuffix is the glTF node-name suffix by which NSGo Game's gltf.ParseNodeCollider knows a collision-only node of each shape.
var colliderSuffix = map[collision.Kind]string{
	collision.Box:     "-boxcolonly",
	collision.Sphere:  "-spherecolonly",
	collision.Capsule: "-capsulecolonly",
	collision.Convex:  "-convcolonly",
}

type colliderInfo = authormeshchest.ColliderInfo
type collisionReport = authormeshchest.CollisionReport
type namedShape = authormeshchest.NamedShape

func visualTriangles(sc *sceneclothedit1.Scene) [][3]cadcore.Vec3 {
	return authormeshchest.VisualTriangles(sc)
}

// collisionOutput is the colliders -collision fitted to a model, ready to add to its .glb.
type collisionOutput struct {
	shapes []namedShape
	// parents names, for each shape, the node it becomes a child of, empty for a root node.
	parents []string
	report  collisionReport
}

// fitCollision fits mode's colliders to what sc draws, naming them after base.
func fitCollision(sc *sceneclothedit1.Scene, mode collision.Mode, base string) (*collisionOutput, error) {
	tris := visualTriangles(sc)
	if mode.Kind == "bones" {
		return fitBoneColliders(sc, mode, tris)
	}
	shapes, err := collision.Fit(tris, mode)
	if errors.Is(err, collision.ErrNoVolume) {
		return nil, fmt.Errorf("-collision %s: the model's triangles span no volume", mode)
	}
	if err != nil {
		return nil, err
	}
	out := &collisionOutput{}
	for i, s := range shapes {
		name := base + colliderSuffix[s.Kind]
		if len(shapes) > 1 {
			// The ".NNN" duplicate numbering keeps the suffix readable to gltf.ParseNodeCollider and gives every piece the same tag.
			name = fmt.Sprintf("%s.%03d", name, i)
		}
		out.shapes = append(out.shapes, namedShape{Name: name, Shape: s})
		out.parents = append(out.parents, "")
	}
	out.report = measureColliders(tris, out.shapes)
	out.report.Mode = mode.String()
	return out, nil
}

// fitBoneColliders fits a capsule or box to the rest vertices each joint of sc's skins dominates, named after the joint and placed under it, so a hit names the bone it struck and the collider follows the joint where the skeleton moves its nodes. A joint dominating too few vertices to span a volume gets none and is reported.
func fitBoneColliders(sc *sceneclothedit1.Scene, mode collision.Mode, tris [][3]cadcore.Vec3) (*collisionOutput, error) {
	groups := sceneoffice.BoneVertexGroups(sc.Built)
	if len(groups) == 0 {
		return nil, fmt.Errorf("-collision %s needs a skinned model; rig it with kiln rig or give the sculpt bones", mode)
	}
	out := &collisionOutput{}
	taken := map[string]int{}
	var skipped []string
	for i, g := range groups {
		bone := g.Joint.Name
		if bone == "" {
			bone = fmt.Sprintf("bone%d", i)
		}
		pts := make([]cadcore.Vec3, len(g.Points))
		for k, p := range g.Points {
			pts[k] = cadcore.Vec3{X: float64(p.X), Y: float64(p.Y), Z: float64(p.Z)}
		}
		s, err := collision.FitPoints(pts, mode.Bone)
		if errors.Is(err, collision.ErrNoVolume) {
			skipped = append(skipped, bone)
			continue
		}
		if err != nil {
			return nil, err
		}
		name := bone + colliderSuffix[s.Kind]
		if n := taken[name]; n > 0 {
			name = fmt.Sprintf("%s.%03d", name, n)
		}
		taken[bone+colliderSuffix[s.Kind]]++
		out.shapes = append(out.shapes, namedShape{Name: name, Shape: s})
		out.parents = append(out.parents, g.Joint.Name)
	}
	if len(out.shapes) == 0 {
		return nil, fmt.Errorf("-collision %s: no bone dominates enough vertices to span a volume", mode)
	}
	out.report = measureColliders(tris, out.shapes)
	out.report.Mode = mode.String()
	out.report.SkippedBones = skipped
	return out, nil
}

// apply adds the colliders to glb as collision-only root nodes.
func (c *collisionOutput) apply(glb []byte) ([]byte, error) {
	nodes := make([]scenecore2.GLBColliderNode, 0, len(c.shapes))
	for i, ns := range c.shapes {
		s := ns.Shape
		verts, tris := s.LocalMesh()
		n := scenecore2.GLBColliderNode{Name: ns.Name, Parent: c.parents[i], Rotation: s.Rotation()}
		if s.Kind != collision.Convex {
			n.Translation = [3]float64{s.Center.X, s.Center.Y, s.Center.Z}
		}
		for _, v := range verts {
			n.Positions = append(n.Positions, [3]float32{float32(v.X), float32(v.Y), float32(v.Z)})
		}
		for _, t := range tris {
			n.Indices = append(n.Indices, uint32(t[0]), uint32(t[1]), uint32(t[2]))
		}
		nodes = append(nodes, n)
	}
	return scenecore4.AppendGLBColliders(glb, nodes)
}

// summary is the text line kiln mesh and kiln cad print for the colliders.
func (c *collisionOutput) summary(w io.Writer) {
	r := c.report
	fmt.Fprintf(w, "collision %s: %d collider(s), cover %.1f%% of the mesh, %.4g m^3 outside it\n", r.Mode, len(r.Colliders), 100*r.Coverage, r.ExcessVolume)
	if len(r.SkippedBones) > 0 {
		fmt.Fprintf(w, "no collider for bones dominating too few vertices: %s\n", strings.Join(r.SkippedBones, ", "))
	}
}

func measureColliders(tris [][3]cadcore.Vec3, shapes []namedShape) collisionReport {
	return authormeshchest.MeasureColliders(tris, shapes)
}

func modelColliderShapes(sc *sceneclothedit1.Scene) []namedShape {
	return authormeshchest.ModelColliderShapes(sc)
}

// Overlay colours: green for solid colliders and amber for triggers, each darker where the model hides it.
var (
	colliderColor       = color.RGBA{R: 64, G: 230, B: 120, A: 255}
	colliderHiddenColor = color.RGBA{R: 30, G: 110, B: 60, A: 255}
	triggerColor        = color.RGBA{R: 255, G: 185, B: 45, A: 255}
	triggerHiddenColor  = color.RGBA{R: 130, G: 92, B: 20, A: 255}
)

// colliderSegments returns the wireframes of the colliders of sc's models for render -colliders.
func colliderSegments(sc *sceneclothedit1.Scene) []renderlookdev.Segment {
	var out []renderlookdev.Segment
	for _, ns := range modelColliderShapes(sc) {
		col, hid := colliderColor, colliderHiddenColor
		if ns.Trigger {
			col, hid = triggerColor, triggerHiddenColor
		}
		for _, e := range ns.Shape.Edges() {
			out = append(out, renderlookdev.Segment{
				A:     math3d.Vec3{X: float32(e[0].X), Y: float32(e[0].Y), Z: float32(e[0].Z)},
				B:     math3d.Vec3{X: float32(e[1].X), Y: float32(e[1].Y), Z: float32(e[1].Z)},
				Color: col, Hidden: hid,
			})
		}
	}
	return out
}

func colliderFindings(file string, sc *sceneclothedit1.Scene, tol float64) ([]diag.Diagnostic, *collisionReport) {
	return authormeshchest.ColliderFindings(file, sc, tol)
}

// writeCollisionSummary writes the text form of kiln check's collision report.
func writeCollisionSummary(w io.Writer, r *collisionReport) {
	if r == nil {
		return
	}
	fmt.Fprintf(w, "collision: %d collider(s) cover %.1f%% of the mesh's %.4g m^3, %.4g m^3 outside it, reaching up to %.3g m past it\n", len(r.Colliders), 100*r.Coverage, r.MeshVolume, r.ExcessVolume, r.Overshoot)
}

// parseCollisionFlag parses a -collision value, nil when it is empty.
func parseCollisionFlag(s string) (*collision.Mode, error) {
	if s == "" {
		return nil, nil
	}
	m, err := collision.ParseMode(s)
	if err != nil {
		return nil, usagef("-collision: %v", err)
	}
	return &m, nil
}

func defineCollision(a *app, fs *flag.FlagSet) func(args []string) error {
	ragdoll := fs.Bool("ragdoll", false, "generate per-bone ragdoll colliders, mass distribution and anatomical joint limits for a rigged character")
	out := fs.String("o", "", "output `file` (`*.ragdoll.yaml` with `-ragdoll`, or `.glb` with `-mode`)")
	mass := fs.Float64("mass", collision.DefaultRagdollMass, "total character mass in `kg` for `-ragdoll` segment mass distribution")
	glbOut := fs.String("glb", "", "optional `.glb` `file` to write with fitted ragdoll bone colliders embedded as collision-only nodes")
	modeStr := fs.String("mode", "", "collider `mode` for `.glb` export: hull, box, capsule, decompose[:N] or bones[:capsule|box]")
	jsonOut := fs.Bool("json", false, "write a JSON report to stdout")
	export := fs.String("export", "", "write physics assets of the -ragdoll fit for the `engines` "+strings.Join(authormeshislands.RagdollExportEngines, ", ")+" (comma-separated): a sidecar and script building the engine's ragdoll for Unreal, Unity and Godot, an NSGo Game scene of bodies and joints for nsgo")
	outDir := fs.String("out-dir", "", "output `directory` for -export")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("collision takes one model file")
		}
		inPath := args[0]
		if *ragdoll && *modeStr != "" {
			return usagef("-ragdoll and -mode cannot be combined")
		}
		if !*ragdoll && *modeStr == "" {
			return usagef("collision needs -ragdoll or -mode <hull|box|capsule|decompose[:N]|bones[:capsule|box]>")
		}
		engines, err := parseExportEngines(*export, authormeshislands.RagdollExportEngines)
		if err != nil {
			return err
		}
		if len(engines) > 0 && !*ragdoll {
			return usagef("-export needs -ragdoll")
		}
		if (len(engines) > 0) != (*outDir != "") {
			return usagef("-export and -out-dir go together")
		}
		if *ragdoll {
			return runCollisionRagdoll(a, inPath, *out, *glbOut, *mass, *jsonOut, engines, *outDir)
		}
		return runCollisionMode(a, inPath, *modeStr, *out, *jsonOut)
	}
}

func runCollisionRagdoll(a *app, inPath, outPath, glbOutPath string, mass float64, jsonOut bool, engines []string, outDir string) error {
	if mass <= 0 || math.IsNaN(mass) || math.IsInf(mass, 0) {
		return usagef("-mass must be finite and positive")
	}
	if outPath == "" && glbOutPath == "" && !jsonOut && len(engines) == 0 {
		return usagef("collision -ragdoll needs -o <file.ragdoll.yaml>, -glb <file.glb>, -export <engines> or -json")
	}
	if glbOutPath != "" && !strings.EqualFold(filepath.Ext(glbOutPath), ".glb") {
		return usagef("-glb needs a .glb output path")
	}
	if glbOutPath != "" && !strings.EqualFold(filepath.Ext(inPath), ".glb") {
		return usagef("-glb needs a .glb input model")
	}

	sc, ds, _, err := loadModelGLB(inPath, modelVars{})
	if err != nil {
		return err
	}
	rep := collisionCommandResult{
		result: result{Version: jsonVersion, Command: "collision", Diagnostics: ds},
		Input:  inPath,
		Output: outPath,
		GLB:    glbOutPath,
	}
	if diag.HasErrors(ds) {
		return a.finishReport(jsonOut, &rep, &rep.result, nil)
	}

	rag, err := fitRagdoll(sc, mass)
	if err != nil {
		return err
	}

	colOut := ragdollCollisionOutput(rag, visualTriangles(sc))

	if outPath != "" {
		yamlBytes, err := yaml.Marshal(rag)
		if err != nil {
			return fmt.Errorf("encode ragdoll yaml: %w", err)
		}
		if err := mediaexr.WriteFile(outPath, yamlBytes); err != nil {
			return err
		}
	}
	if glbOutPath != "" {
		srcGLB, err := os.ReadFile(inPath)
		if err != nil {
			return err
		}
		outGLB, err := colOut.apply(srcGLB)
		if err != nil {
			return err
		}
		if err := mediaexr.WriteFile(glbOutPath, outGLB); err != nil {
			return err
		}
	}

	if len(engines) > 0 {
		stem := sanitizeFilePart(strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath)))
		pairs, err := animrootmotion.RagdollTouchingPairs(ragdollAnimRig(rag).Bodies)
		if err != nil {
			return err
		}
		touching := make([][2]string, len(pairs))
		for i, p := range pairs {
			touching[i] = [2]string{rag.Bodies[p[0]].Bone, rag.Bodies[p[1]].Bone}
		}
		files, err := authormeshislands.ExportRagdoll(stem, rag, ragdollBoneRest(sc), touching, engines)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		for _, f := range files {
			p := filepath.Join(outDir, f.Name)
			if err := mediaexr.WriteFile(p, f.Data); err != nil {
				return err
			}
			rep.ExportFiles = append(rep.ExportFiles, p)
		}
	}

	rep.Ragdoll = rag
	rep.Collision = &colOut.report
	return a.finishReport(jsonOut, &rep, &rep.result, func(w io.Writer) {
		fmt.Fprintf(w, "ragdoll: %d bodies (%.1f kg), %d joints, %d ignore pairs\n", len(rag.Bodies), rag.TotalMass, len(rag.Joints), len(rag.IgnorePairs))
		colOut.summary(w)
		if outPath != "" {
			fmt.Fprintf(w, "wrote %s\n", outPath)
		}
		if glbOutPath != "" {
			fmt.Fprintf(w, "wrote %s\n", glbOutPath)
		}
		for _, p := range rep.ExportFiles {
			fmt.Fprintf(w, "wrote %s\n", p)
		}
	})
}

// fitRagdoll fits a ragdoll of mass kg to the bones of sc's skins: a collider per bone around the rest vertices it dominates, joints at the child bones.
func fitRagdoll(sc *sceneclothedit1.Scene, mass float64) (*collision.Ragdoll, error) {
	groups := sceneoffice.BoneVertexGroups(sc.Built)
	if len(groups) == 0 {
		return nil, fmt.Errorf("a ragdoll needs a skinned model; rig it with kiln rig or give the sculpt bones")
	}

	nameByNode := ragdollBoneNames(groups)

	ragBones := make([]collision.RagdollBone, 0, len(groups))
	for _, g := range groups {
		parentName := ""
		for p := g.Joint.Parent(); p != nil; p = p.Parent() {
			if n, ok := nameByNode[p]; ok {
				parentName = n
				break
			}
		}
		wp := g.Joint.WorldTransform().Pos
		pts := make([]cadcore.Vec3, len(g.Points))
		for k, p := range g.Points {
			pts[k] = cadcore.Vec3{X: float64(p.X), Y: float64(p.Y), Z: float64(p.Z)}
		}
		ragBones = append(ragBones, collision.RagdollBone{
			Name:     nameByNode[g.Joint],
			Parent:   parentName,
			JointPos: cadcore.Vec3{X: float64(wp.X), Y: float64(wp.Y), Z: float64(wp.Z)},
			Points:   pts,
		})
	}

	rag, err := collision.BuildRagdoll(ragBones, collision.RagdollOptions{TotalMass: mass})
	if errors.Is(err, collision.ErrNoVolume) {
		return nil, fmt.Errorf("ragdoll: no bone dominates enough vertices to span a volume")
	}
	return rag, err
}

// ragdollBoneNames names the joints of groups as the ragdoll does: by node name, else bone<i>.
func ragdollBoneNames(groups []sceneoffice.BoneVertices) map[*scene3d.Node]string {
	nameByNode := make(map[*scene3d.Node]string, len(groups))
	for i, g := range groups {
		name := g.Joint.Name
		if name == "" {
			name = fmt.Sprintf("bone%d", i)
		}
		nameByNode[g.Joint] = name
	}
	return nameByNode
}

// ragdollBoneRest returns the rest transform in model space of every bone of sc's skins, by ragdoll bone name.
func ragdollBoneRest(sc *sceneclothedit1.Scene) map[string]authormeshislands.RagdollBoneRest {
	groups := sceneoffice.BoneVertexGroups(sc.Built)
	out := make(map[string]authormeshislands.RagdollBoneRest, len(groups))
	for node, name := range ragdollBoneNames(groups) {
		wt := node.WorldTransform()
		out[name] = authormeshislands.RagdollBoneRest{
			Pos:   cadcore.Vec3{X: float64(wt.Pos.X), Y: float64(wt.Pos.Y), Z: float64(wt.Pos.Z)},
			Rot:   [4]float64{float64(wt.Rot.X), float64(wt.Rot.Y), float64(wt.Rot.Z), float64(wt.Rot.W)},
			Scale: float64(wt.Scale.X),
		}
	}
	return out
}

func ragdollCollisionOutput(rag *collision.Ragdoll, tris [][3]cadcore.Vec3) *collisionOutput {
	out := &collisionOutput{}
	taken := map[string]int{}
	for _, b := range rag.Bodies {
		s := b.FittedShape()
		base := b.Bone + colliderSuffix[s.Kind]
		name := base
		if n := taken[base]; n > 0 {
			name = fmt.Sprintf("%s.%03d", base, n)
		}
		taken[base]++
		out.shapes = append(out.shapes, namedShape{Name: name, Shape: s})
		out.parents = append(out.parents, b.Bone)
	}
	out.report = measureColliders(tris, out.shapes)
	out.report.Mode = "ragdoll"
	out.report.SkippedBones = rag.SkippedBones
	return out
}

func runCollisionMode(a *app, inPath, modeStr, outPath string, jsonOut bool) error {
	mode, err := parseCollisionFlag(modeStr)
	if err != nil {
		return err
	}
	if outPath == "" || !strings.EqualFold(filepath.Ext(outPath), ".glb") {
		return usagef("collision -mode needs -o <file.glb>")
	}
	if !strings.EqualFold(filepath.Ext(inPath), ".glb") {
		return usagef("collision -mode needs a .glb input model")
	}
	sc, ds, _, err := loadModelGLB(inPath, modelVars{})
	if err != nil {
		return err
	}
	rep := collisionCommandResult{
		result: result{Version: jsonVersion, Command: "collision", Diagnostics: ds},
		Input:  inPath,
		Output: outPath,
	}
	if diag.HasErrors(ds) {
		return a.finishReport(jsonOut, &rep, &rep.result, nil)
	}
	colOut, err := fitCollision(sc, *mode, sceneBase(inPath))
	if err != nil {
		return err
	}
	srcGLB, err := os.ReadFile(inPath)
	if err != nil {
		return err
	}
	outGLB, err := colOut.apply(srcGLB)
	if err != nil {
		return err
	}
	if err := mediaexr.WriteFile(outPath, outGLB); err != nil {
		return err
	}
	rep.Collision = &colOut.report
	return a.finishReport(jsonOut, &rep, &rep.result, func(w io.Writer) {
		colOut.summary(w)
		fmt.Fprintf(w, "wrote %s\n", outPath)
	})
}

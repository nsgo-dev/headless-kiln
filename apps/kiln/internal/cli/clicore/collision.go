package clicore

import (
	"errors"
	"fmt"
	"image/color"
	"io"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/collision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneoffice"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

type CollisionCommandResult struct {
	JSONResult
	Input     string             `json:"input"`
	Output    string             `json:"output,omitempty"`
	GLB       string             `json:"glb,omitempty"`
	Ragdoll   *collision.Ragdoll `json:"ragdoll,omitempty"`
	Collision *CollisionReport   `json:"collision,omitempty"`
	// ExportFiles are the engine physics assets -engine wrote.
	ExportFiles []string `json:"exportFiles,omitempty"`
	// UnityPackage is the .unitypackage -unitypackage wrote.
	UnityPackage string `json:"unityPackage,omitempty"`
}

const CollisionUsage = "add game collision to the .glb as collision-only nodes NSGo Game's glTF loader reads: `shape` hull (one convex hull), box (an oriented box), capsule, decompose[:N] (an approximate convex decomposition into at most N hulls, default 32, at most 64), or bones[:capsule|box] (for a skinned model, a hitbox per bone fitted to the vertices whose largest weight is that bone's, as a child of the joint named <bone>-capsulecolonly or <bone>-boxcolonly); every hull keeps at most 256 corners"

// colliderSuffix is the glTF node-name suffix by which NSGo Game's gltf.ParseNodeCollider knows a collision-only node of each shape.
var colliderSuffix = map[collision.Kind]string{
	collision.Box:     "-boxcolonly",
	collision.Sphere:  "-spherecolonly",
	collision.Capsule: "-capsulecolonly",
	collision.Convex:  "-convcolonly",
}

type colliderInfo = authormeshchest.ColliderInfo

type CollisionReport = authormeshchest.CollisionReport

type namedShape = authormeshchest.NamedShape

func VisualTriangles(sc *sceneclothedit1.Scene) [][3]cadcore.Vec3 {
	return authormeshchest.VisualTriangles(sc)
}

// collisionOutput is the colliders -collision fitted to a model, ready to add to its .glb.
type CollisionOutput struct {
	shapes []namedShape
	// parents names, for each shape, the node it becomes a child of, empty for a root node.
	parents []string
	Report  CollisionReport `json:"-" yaml:"-" xml:"-"`
}

// fitCollision fits mode's colliders to what sc draws, naming them after base.
func FitCollision(sc *sceneclothedit1.Scene, mode collision.Mode, base string) (*CollisionOutput, error) {
	tris := VisualTriangles(sc)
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
	out := &CollisionOutput{}
	for i, s := range shapes {
		name := base + colliderSuffix[s.Kind]
		if len(shapes) > 1 {
			// The ".NNN" duplicate numbering keeps the suffix readable to gltf.ParseNodeCollider and gives every piece the same tag.
			name = fmt.Sprintf("%s.%03d", name, i)
		}
		out.shapes = append(out.shapes, namedShape{Name: name, Shape: s})
		out.parents = append(out.parents, "")
	}
	out.Report = measureColliders(tris, out.shapes)
	out.Report.Mode = mode.String()
	return out, nil
}

// fitBoneColliders fits a capsule or box to the rest vertices each joint of sc's skins dominates, named after the joint and placed under it, so a hit names the bone it struck and the collider follows the joint where the skeleton moves its nodes. A joint dominating too few vertices to span a volume gets none and is reported.
func fitBoneColliders(sc *sceneclothedit1.Scene, mode collision.Mode, tris [][3]cadcore.Vec3) (*CollisionOutput, error) {
	groups := sceneoffice.BoneVertexGroups(sc.Built)
	if len(groups) == 0 {
		return nil, fmt.Errorf("-collision %s needs a skinned model; rig it with kiln rig or give the sculpt bones", mode)
	}
	out := &CollisionOutput{}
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
	out.Report = measureColliders(tris, out.shapes)
	out.Report.Mode = mode.String()
	out.Report.SkippedBones = skipped
	return out, nil
}

// apply adds the colliders to glb as collision-only root nodes.
func (c *CollisionOutput) Apply(glb []byte) ([]byte, error) {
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
func (c *CollisionOutput) Summary(w io.Writer) {
	r := c.Report
	fmt.Fprintf(w, "collision %s: %d collider(s), cover %.1f%% of the mesh, %.4g m^3 outside it\n", r.Mode, len(r.Colliders), 100*r.Coverage, r.ExcessVolume)
	if len(r.SkippedBones) > 0 {
		fmt.Fprintf(w, "no collider for bones dominating too few vertices: %s\n", strings.Join(r.SkippedBones, ", "))
	}
}

func measureColliders(tris [][3]cadcore.Vec3, shapes []namedShape) CollisionReport {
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
func ColliderSegments(sc *sceneclothedit1.Scene) []renderlookdev.Segment {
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

func ColliderFindings(file string, sc *sceneclothedit1.Scene, tol float64) ([]diag.Diagnostic, *CollisionReport) {
	return authormeshchest.ColliderFindings(file, sc, tol)
}

// writeCollisionSummary writes the text form of kiln check's collision report.
func WriteCollisionSummary(w io.Writer, r *CollisionReport) {
	if r == nil {
		return
	}
	fmt.Fprintf(w, "collision: %d collider(s) cover %.1f%% of the mesh's %.4g m^3, %.4g m^3 outside it, reaching up to %.3g m past it\n", len(r.Colliders), 100*r.Coverage, r.MeshVolume, r.ExcessVolume, r.Overshoot)
}

// parseCollisionFlag parses a -collision value, nil when it is empty.
func ParseCollisionFlag(name, s string) (*collision.Mode, error) {
	if s == "" {
		return nil, nil
	}
	m, err := collision.ParseMode(s)
	if err != nil {
		return nil, Usagef("-%s: %v", name, err)
	}
	return &m, nil
}

// fitRagdoll fits a ragdoll of mass kg to the bones of sc's skins: a collider per bone around the rest vertices it dominates, joints at the child bones.
func FitRagdoll(sc *sceneclothedit1.Scene, mass float64) (*collision.Ragdoll, error) {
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
func RagdollBoneRest(sc *sceneclothedit1.Scene) map[string]authormeshislands.RagdollBoneRest {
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

func RagdollCollisionOutput(rag *collision.Ragdoll, tris [][3]cadcore.Vec3) *CollisionOutput {
	out := &CollisionOutput{}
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
	out.Report = measureColliders(tris, out.shapes)
	out.Report.Mode = "ragdoll"
	out.Report.SkippedBones = rag.SkippedBones
	return out
}

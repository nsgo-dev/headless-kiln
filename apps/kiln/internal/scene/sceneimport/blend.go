package sceneimport

import (
	"errors"
	"fmt"
	"image"
	"io/fs"
	"maps"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendconstraint"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendhair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendmod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendshader"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendsim"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// IsBlend reports whether name is a Blender .blend file.
func IsBlend(name string) bool { return strings.EqualFold(path.Ext(name), ".blend") }

// blendModifiers evaluate Blender modifiers on an object's mesh in stack order, by blend.Modifier.Kind (the modifier's SDNA struct name without ModifierData, lower case: subsurf, mirror, array...): blend.Modifiers, the deform modifiers of blendmod.Modifiers, the generate and cache modifiers of blendgen.Modifiers, the Geometry Nodes modifier of blendgeo.Modifiers, the baked Cloth, Soft Body, Fluid and Dynamic Paint modifiers and the Collision and Surface modifiers, which leave the mesh as it is, of blendsim.Modifiers and the Particle System modifier of blendhair.Modifiers, which leaves the mesh as it is (blendImport.hair draws the hair), with the Particle Instance modifier, each given the mesh the modifiers before it made and returning the mesh it makes, with its weights and shape keys carried along. A modifier on in the viewport whose kind has no entry, or whose evaluator returns an error for a setting it does not cover, is reported for its object and skipped, the mesh going on as it was; the armature modifier skins the mesh instead (blendImport.skin), after the others as Blender's glTF exporter does when it applies modifiers, and a geometry nodes modifier whose group has a node kiln does not evaluate (blend.ErrNodeGroup) is reported with the node.
var blendModifiers = func() map[string]func(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	all := maps.Clone(blend.Modifiers)
	maps.Copy(all, blendmod.Modifiers)
	maps.Copy(all, blendgen.Modifiers)
	maps.Copy(all, blendgeo.Modifiers)
	maps.Copy(all, blendsim.Modifiers)
	maps.Copy(all, blendhair.Modifiers)
	return all
}()

// BlendOptions are how ReadBlend and ConvertBlend read a .blend file.
type BlendOptions struct {
	// Pose is the pose the model is left in: PoseRest (or empty), the objects and shape keys as Blender shows them at frame 0 and the armatures in rest pose, as Blender's glTF exporter writes them by default; or PoseCurrent, the objects, shape keys and bones as Blender shows them at the frame the file was saved on. Each ID's unmuted NLA strips and active action are evaluated at the frame.
	Pose string
	// BakeSize is the width and height of the maps a material's node tree is baked to; 0 takes the size of the largest image the material samples, or 1024 when it samples none.
	BakeSize int
	// PointCloud is how a point cloud object, and the particles an emitter shows, are drawn: PointCloudPoints (or empty), as a POINTS primitive of the GLB, or PointCloudSpheres, each point as a sphere of its radius.
	PointCloud string
	// FileName is the .blend's own file name, such as scene.blend, which names the directory Blender keeps a simulation's disk cache in (blendcache_scene); without it such caches are not found.
	FileName string
	// Extras writes the custom properties of the file's objects, mesh data, materials, cameras, lights, bones, actions and scenes to the extras of the nodes, meshes, materials, cameras, lights, joints, animations and scenes made from them, as Blender's glTF exporter does with its Custom Properties option (setExtras).
	Extras bool
	// Evaluate is which of its settings the file is evaluated with: EvaluateViewport (or empty), the viewport's, as Blender's glTF exporter evaluates it; or EvaluateRender, those Blender renders with: each modifier on or off as in renders, the Subdivision Surface, Multiresolution, Screw and Ocean modifiers' render levels, steps and resolutions, the curves', surfaces', texts' and metaballs' render resolutions and the Geometry Nodes Is Viewport node off, and the objects and collections disabled in renders drawing nothing (blend.Options.Render).
	Evaluate string
	// Prepare, when set, changes the scene read before anything is made of it, as package meshnodes gives the objects of a graph their meshes.
	Prepare func(*blend.Scene) error
	// scene names the scene read, empty for the active one; anyScene lets it draw nothing, as ConvertBlend reads every scene and requires only one of them to draw.
	scene    string
	anyScene bool
}

// The poses BlendOptions.Pose takes.
const (
	PoseRest    = "rest"
	PoseCurrent = "current"
)

// The evaluations BlendOptions.Evaluate takes.
const (
	EvaluateViewport = "viewport"
	EvaluateRender   = "render"
)

// ReadBlend reads a Blender .blend file into a built scene in glTF's frame, as Blender's glTF exporter turns it (Z up to Y up, metres): the active scene's objects with their hierarchy and transforms, each mesh triangulated with one part per material slot, its vertices split where Blender's corner normals, the render UV map or a colour attribute a material reads differ; materials converted from their shader node trees by package blendshader, constant parts as factors and the rest baked to maps over the render UV map; armature modifiers as skins on the armature's bones in rest pose, with each vertex's four strongest deforming vertex groups; shape keys as morph targets at their values. Images are read from the file when packed, else from fsys relative to dir (the file's directory in fsys) as Blender's // paths are. Point clouds drawn as points are left out of the built scene, which has no place for them; ConvertBlend writes them.
func ReadBlend(data []byte, fsys fs.FS, dir string, opts BlendOptions) (b *scenemodel.Built, anims []scenemodel.GLBAnimation, rep Report, err error) {
	rep.Format = "blend"
	defer damagedBlend(&err)
	b, anims, rep, _, err = readBlend(data, fsys, dir, opts)
	return b, anims, rep, err
}

// damagedBlend turns a panic into an error, for the functions that take a whole .blend file, which may come from anywhere: every value a reader finds wrong it reports or refuses itself, and this is for those it does not know of.
func damagedBlend(err *error) {
	if p := recover(); p != nil {
		*err = fmt.Errorf("scene: the .blend file is damaged or holds something kiln does not support: %v", p)
	}
}

// MaxBakeSize is the largest BlendOptions.BakeSize.
const MaxBakeSize = 16384

// readBlend is ReadBlend that also returns the import, whose textures hold the bytes of each PNG or JPEG image it read, by texture name.
func readBlend(data []byte, fsys fs.FS, dir string, opts BlendOptions) (*scenemodel.Built, []scenemodel.GLBAnimation, Report, *blendImport, error) {
	rep := Report{Format: "blend"}
	switch opts.Pose {
	case "", PoseRest, PoseCurrent:
	default:
		return nil, nil, rep, nil, fmt.Errorf("scene: pose %q is not %s or %s", opts.Pose, PoseRest, PoseCurrent)
	}
	switch opts.PointCloud {
	case "", PointCloudPoints, PointCloudSpheres:
	default:
		return nil, nil, rep, nil, fmt.Errorf("scene: point cloud mode %q is not %s or %s", opts.PointCloud, PointCloudPoints, PointCloudSpheres)
	}
	switch opts.Evaluate {
	case "", EvaluateViewport, EvaluateRender:
	default:
		return nil, nil, rep, nil, fmt.Errorf("scene: evaluation %q is not %s or %s", opts.Evaluate, EvaluateViewport, EvaluateRender)
	}
	if opts.BakeSize < 0 || opts.BakeSize > MaxBakeSize {
		return nil, nil, rep, nil, fmt.Errorf("scene: bake size %d is out of range: use 0 for automatic or 1 to %d", opts.BakeSize, MaxBakeSize)
	}
	if dir == "" || !fs.ValidPath(dir) {
		dir = "."
	}
	sc, err := blend.ReadOptions(data, blend.Options{Open: func(p string) ([]byte, error) { return readBeside(fsys, dir, p) }, FileName: opts.FileName, Scene: opts.scene, Render: opts.Evaluate == EvaluateRender})
	if err != nil {
		return nil, nil, rep, nil, fmt.Errorf("scene: %w", err)
	}
	if opts.Prepare != nil {
		if err := opts.Prepare(sc); err != nil {
			return nil, nil, rep, nil, err
		}
	}
	rep.Version = fmt.Sprintf("%d.%d", sc.Version/100, sc.Version%100)
	rep.Creator = "Blender " + rep.Version
	for _, w := range sc.Warnings {
		rep.Dropped = append(rep.Dropped, Drop{Kind: w.Kind, Target: w.Target, Detail: w.Detail})
	}
	read := len(sc.Warnings)
	bd := newBuilder(&rep)
	bd.skinsInPlace, bd.meshNames = true, true
	bd.mayDrawNothing = opts.anyScene
	bi := &blendImport{
		sc: sc, bd: bd, ix: &ixScene{up: "z", unit: 1},
		tex:            &textures{fsys: fsys, dir: dir, cache: map[string]*scenemodel.Texture{}, keepEncoded: true, report: &rep, drop: bd.drop},
		mats:           map[blendMatKey]int{},
		shaders:        map[*blend.Material]*blendshader.Shader{},
		named:          map[string]bool{},
		baked:          map[blendMatKey][]bakedMat{},
		colorMats:      map[int]bool{},
		bakeSize:       opts.BakeSize,
		spheres:        opts.PointCloud == PointCloudSpheres,
		nodes:          map[*blend.Object]*ixNode{},
		joints:         map[*blend.Object][]*ixNode{},
		bbones:         map[*blend.Object]bboneJoints{},
		posedBasis:     map[*blend.Object]func(b *blend.Bone) blend.Transform{},
		morphs:         map[*blend.Object]*ixMorph{},
		oriented:       map[*blend.Object]bool{},
		draws:          map[*blend.Object]ixDraw{},
		armatureBakes:  map[*blend.Object]armatureBake{},
		unskinned:      map[*blend.Object]bool{},
		modifiedMeshes: map[*blend.Object]*blend.Mesh{},
		evaluating:     map[*blend.Object]bool{},
		instanceDraws:  map[*blend.Mesh]ixDraw{},
		shown:          map[*blend.Object]blend.Transform{},
		evaluated:      map[*ixMesh]blendSource{},
		current:        opts.Pose == PoseCurrent,
		gpKeys:         map[*blend.Object][]gpKey{},
		drivenSockets:  map[*blend.Material]map[blend.Channel]float32{},
		timeMeshes:     map[*blend.Object]map[int]*blend.Mesh{},
		tooLong:        map[*blend.Object]bool{},
		memo:           map[any]any{},
		readMemo:       map[*blend.Object]map[any]any{},
		readMeshes:     map[readAs]*blend.Mesh{},
		stepping:       map[*blend.Object]bool{},
		failed:         map[modifierOf]bool{},
		taking:         map[modifierOf]bool{},
		held:           map[heldKey]*heldMesh{},
		diverged:       map[*blend.Object]bool{},
		framed:         map[*blend.Object]bool{},
		modReads:       map[*blend.Object]map[string]map[string]bool{},
	}
	// Blender's glTF exporter writes the scene as it is at frame 0, its armatures in rest pose; -pose current takes the frame the file was saved on, bones posed.
	frame := 0.0
	if opts.Pose == PoseCurrent {
		frame = sc.Frame
		rep.Pose, rep.Frame = PoseCurrent, &sc.Frame
	}
	at := *sc
	at.Frame = frame
	bi.at = &at
	bi.driveData(frame)
	// Objects a curve parent moves along its path are placed where its path time at the posed frame puts them, before their nodes take their matrices.
	bi.cons = blendconstraint.Read(sc)
	bi.cons.FollowPaths(sc.Evaluate(frame))
	bi.read()
	bi.readConstraints()
	bi.readRigid()
	bi.pose(frame, opts.Pose == PoseCurrent)
	bi.poseRigid(frame)
	bi.bakeArmatures()
	bi.clips()
	bi.reportModifierDrivers()
	bi.reportDataAnim()
	bi.unshearJoints()
	bi.simClip()
	bi.ptrClips = bi.pointerClips()
	// Evaluating modifiers reads data-blocks Read did not, such as a String to Curves node's font, and reports on the scene what they replace.
	for _, w := range sc.Warnings[read:] {
		rep.Dropped = append(rep.Dropped, Drop{Kind: w.Kind, Target: w.Target, Detail: w.Detail})
	}
	b, anims, err := bd.build(bi.ix)
	if err == nil {
		rep.ActiveClips = bi.activeClips(rep.Clips)
		rep.EdgeMarks, rep.Seams = bi.edgeMarks()
		rep.World = bi.world()
		rep.Stage = bi.stage(rep.World, len(rep.ActiveClips) > 0)
		rep.Render = &rep.Stage.Render
	}
	return b, anims, rep, bi, err
}

// ConvertBlend converts a .blend file to a GLB, as ReadBlend reads it, even one that draws nothing, whose objects are written as nodes, cameras and lights as Blender's glTF exporter writes them (Report.Draws tells), with its PNG and JPEG images as they were in the file or beside it, as Blender's glTF exporter keeps them; images of other formats are written as PNG. Every scene of the file, a background set among them, is read the same way into a glTF scene of its own, named after it, in the file's order, the active scene the GLB's default, as Blender's glTF exporter writes them by default (exportBlendScenes); the report describes the active scene, with what the other scenes leave out and the clips they add.
func ConvertBlend(data []byte, fsys fs.FS, dir string, opts BlendOptions) (glb []byte, rep Report, err error) {
	rep.Format = "blend"
	defer damagedBlend(&err)
	return convertBlend(data, fsys, dir, opts)
}

// convertBlend is ConvertBlend, which may panic on a damaged file.
func convertBlend(data []byte, fsys fs.FS, dir string, opts BlendOptions) ([]byte, Report, error) {
	opts.anyScene = true
	active, err := readBlendScene(data, fsys, dir, opts)
	if err != nil {
		return nil, active.rep, err
	}
	sc := active.bi.sc
	parts := []*blendScene{active}
	for _, name := range sc.Scenes {
		if len(sc.Scenes) < 2 || name == sc.Name {
			continue
		}
		o := opts
		o.scene = name
		p, err := readBlendScene(data, fsys, dir, o)
		if err != nil {
			return nil, active.rep, fmt.Errorf("%w (scene %s)", err, name)
		}
		parts = append(parts, p)
	}
	glb, err := exportBlendScenes(parts, sc.Scenes)
	if err != nil {
		return nil, active.rep, err
	}
	rep := active.rep
	rep.anyDraws = rep.draws()
	if len(parts) > 1 {
		rep.Scenes = sc.Scenes
		var others []sceneReport
		for _, p := range parts[1:] {
			others = append(others, sceneReport{name: p.name, rep: p.rep})
			rep.anyDraws = rep.anyDraws || p.rep.draws()
		}
		addSceneReports(&rep, others)
	}
	return glb, rep, nil
}

// ErrBlendDrawsNothing is the error of a command that needs a model given a .blend file none of whose scenes draws anything, such as one of cameras, lights and empties alone, which ConvertBlend writes as a GLB of its nodes as Blender's glTF exporter does (Report.Draws).
var ErrBlendDrawsNothing = errors.New("scene: the .blend file draws no triangles, points or curves")

// readBlendScene reads one scene of a .blend file, opts.scene or the active one, for exportBlendScenes.
func readBlendScene(data []byte, fsys fs.FS, dir string, opts BlendOptions) (*blendScene, error) {
	b, anims, rep, bi, err := readBlend(data, fsys, dir, opts)
	p := &blendScene{b: b, anims: anims, rep: rep, bi: bi}
	if err != nil {
		return p, err
	}
	p.name = bi.sc.Name
	optimizeChannels(anims, bi.bd.chans)
	// Every object keeps its node, as Blender's glTF exporter writes an empty, a speaker or anything else without geometry as a plain node, and the nodes that carry point clouds draw nothing ExportGLB knows of.
	p.keep = map[*scene3d.Node]bool{}
	for _, n := range bi.nodes {
		if n.node != nil {
			p.keep[n.node] = true
		}
	}
	for _, pt := range bi.bd.points {
		p.keep[pt.node] = true
	}
	// A skinned mesh node without children has no transform, as Blender's glTF exporter writes it and glTF 2.0 ignores it anyway; one with children or that is a joint, as the mesh's own node is for the vertices no bone weighs on, keeps the transform they follow.
	joint := map[*scene3d.Node]bool{}
	for _, sk := range bi.bd.skins {
		for _, j := range sk.Joints {
			joint[j] = true
		}
	}
	for _, n := range bi.bd.inPlace {
		if !joint[n] && !slices.ContainsFunc(n.Children(), func(c *scene3d.Node) bool { return p.keep[c] }) {
			n.SetLocal(math3d.TransformIdentity())
		}
	}
	// The joints of an armature no mesh deforms are kept with a skin, as Blender's glTF exporter writes them.
	p.skins = bi.armatureSkins(p.keep, joint)
	if opts.Extras {
		p.extras = &blendExtras{}
		if *p.extras, err = setExtras(bi, b, anims); err != nil {
			return p, fmt.Errorf("scene: the .blend's custom properties: %w", err)
		}
	}
	return p, nil
}

type blendImport struct {
	// ptrClips are the light, camera and material clips ConvertBlend writes as KHR_animation_pointer channels.
	ptrClips []pointerClip
	// drivenSockets holds the values the drivers of a material's node tree give the default values of its own nodes' sockets and the properties blendshader.Options.Property sets, by RNA path and component (driveData).
	drivenSockets map[*blend.Material]map[blend.Channel]float32
	sc            *blend.Scene
	// at is the scene as the modifiers see it: at frame 0 in rest pose, as Blender's glTF exporter evaluates time-dependent modifiers such as Wave, or at the file's frame with -pose current.
	at   *blend.Scene
	bd   *builder
	ix   *ixScene
	tex  *textures
	mats map[blendMatKey]int
	// shaders holds each material's compiled node tree; named the names given to scene materials, and colorMats the scene materials that multiply the mesh's colours.
	shaders   map[*blend.Material]*blendshader.Shader
	named     map[string]bool
	colorMats map[int]bool
	// baked holds the materials baked for one object each, by their source material and tile.
	baked    map[blendMatKey][]bakedMat
	bakeSize int
	nodes    map[*blend.Object]*ixNode
	joints   map[*blend.Object][]*ixNode
	// bbones holds where the joints of each armature object's B-Bone segments start among its joints, and posedBasis each armature object's bones' pose bases at the frame the scene is read at (blendImport.pose), which its B-Bones' curves read under constraints.
	bbones     map[*blend.Object]bboneJoints
	posedBasis map[*blend.Object]func(b *blend.Bone) blend.Transform
	// morphs holds each mesh object's shape keys' morph targets, which its shape key actions key.
	morphs map[*blend.Object]*ixMorph
	// sims and fluids hold the objects whose baked simulations simClip plays, and particleAnims the copies emitters make on their cached particles.
	sims          []simAnim
	fluids        []fluidAnim
	particleAnims []particleAnim
	// timeMeshes holds, by frame, the meshes frameNodes evaluated for an object whose modifier stack changes over time and keeps its vertex count, which simTargets bakes; framed the objects frameNodes drew a child for each frame of, which get no morph targets.
	timeMeshes map[*blend.Object]map[int]*blend.Mesh
	framed     map[*blend.Object]bool
	// tooLong holds the objects frameNodes keeps as posed, since their stacks change over more frames than kiln keeps or make loose edges and vertices alone.
	tooLong map[*blend.Object]bool
	// modReads holds, by object and modifier name, the fields of a modifier with animated properties that its evaluation read while its stack was baked (animateModifiers).
	modReads map[*blend.Object]map[string]map[string]bool
	// nodeReads holds what each Geometry Nodes modifier reads, by object and modifier name (reads).
	nodeReads map[*blend.Object]map[string][]blendgeo.Read
	// solved holds the scene evaluated at each frame a time-varying modifier stack is baked at (solvedAt).
	solved map[int]solvedFrame
	// memo is the modifiers' blend.Modifier.Memo, and keep their Keep, set while meshAt has the scene at a frame as it plays.
	memo map[any]any
	keep bool
	// readMemo is memo for the objects other objects read in another shape than their own drawable has (readsApart), whose simulation zones step from it, by the armature that rests.
	readMemo map[*blend.Object]map[any]any
	// resting is the armature object that the modifiers being evaluated read other objects with in rest pose (rest), as those after the Armature modifier that skins a mesh do: what they add to the mesh, the skin moves with it. Nil when they read every armature posed.
	resting *blend.Object
	// readMeshes holds the meshes objects read of others at each frame (readMesh), which hold readVertices vertices, and cutShort says that one being evaluated reads itself in turn.
	readMeshes   map[readAs]*blend.Mesh
	readVertices int
	cutShort     bool
	// stepping holds the objects stepTo is stepping, and failed the Geometry Nodes modifiers that could not be evaluated at some frame.
	stepping map[*blend.Object]bool
	failed   map[modifierOf]bool
	// taking memoizes takesIn of the Geometry Nodes modifiers.
	taking map[modifierOf]bool
	// held holds each mesh object's mesh at the last frame it was sound at, and diverged those reported to have none at a later frame (sound).
	held     map[heldKey]*heldMesh
	diverged map[*blend.Object]bool
	// rigid is the scene's rigid body world, nil for none, and rigidAnims the bodies its baked cache moves.
	rigid      *blendsim.RigidWorld
	rigidAnims []rigidAnim
	// draws holds each mesh object's drawable, which the copies of a collection it is in share.
	draws map[*blend.Object]ixDraw
	// armatureBakes holds, with -pose current, the mesh objects whose deform modifiers come after their Armature modifier, which bakeArmatures poses as Blender does; unskinned holds the objects it draws unskinned.
	armatureBakes map[*blend.Object]armatureBake
	unskinned     map[*blend.Object]bool
	// modifiedMeshes holds each mesh object's mesh after its modifiers, with the instances and points a Geometry Nodes modifier makes beside it; evaluating the objects a Geometry Nodes tree is reading, so two that read each other stop.
	modifiedMeshes map[*blend.Object]*blend.Mesh
	evaluating     map[*blend.Object]bool
	// instanceDraws holds the drawable of each mesh Geometry Nodes instances, made once.
	instanceDraws map[*blend.Mesh]ixDraw
	// oriented holds the camera and light objects whose own node is turned to aim as glTF does.
	oriented map[*blend.Object]bool
	// shown holds each animated object's transform at the frame the scene is read at (blendImport.pose), which a clip's unkeyed channels keep.
	shown map[*blend.Object]blend.Transform
	// evaluated holds the mesh each drawable's mesh was made from, after the modifiers, whose edge marks edgeMarks names.
	evaluated map[*ixMesh]blendSource
	// spheres draws point clouds as spheres rather than glTF points.
	spheres bool
	// cons holds the scene's constraint stacks, which pose and clips bake.
	cons *blendconstraint.Stacks
	// bakedCons holds the constraints a clip bakes.
	bakedCons map[*blendconstraint.Constraint]bool
	// current says the scene is read at the frame the file was saved on (PoseCurrent).
	current bool
	// gpKeys holds the nodes that draw each Grease Pencil object's keys, and gpClipNames the clips that play them, which Blender plays with the timeline.
	gpKeys      map[*blend.Object][]gpKey
	gpClipNames []string
}

func (bi *blendImport) read() {
	var boneParented []*blend.Object
	for _, o := range bi.sc.Objects {
		if o.InstancedBy != nil {
			// An object its parent instances on its vertices or faces is hidden where it is; its copies hang from the parent (blendImport.duplis).
			continue
		}
		n := &ixNode{name: o.Name, m: o.Local}
		bi.nodes[o] = n
		parent := bi.nodes[o.Parent]
		if parent == nil {
			if o.Parent != nil {
				n.m = o.World
			}
			bi.ix.roots = append(bi.ix.roots, n)
			continue
		}
		if o.ParentBone != "" {
			// A bone-parented object hangs from its bone's joint, placed once the joints exist.
			boneParented = append(boneParented, o)
			continue
		}
		parent.kids = append(parent.kids, n)
	}
	for _, o := range bi.sc.Objects {
		if o.Armature != nil && bi.nodes[o] != nil {
			bi.addJoints(o, bi.nodes[o])
		}
	}
	for _, o := range boneParented {
		// The joint is at the bone's head in rest pose, the object at its world place below it, so the bone's animation carries it.
		n, parent := bi.nodes[o], bi.nodes[o.Parent]
		j := -1
		if o.Parent.Armature != nil {
			j = slices.IndexFunc(o.Parent.Armature.Bones, func(b *blend.Bone) bool { return b.Name == o.ParentBone })
		}
		if j >= 0 && j < len(bi.joints[o.Parent]) {
			parent = bi.joints[o.Parent][j]
			if inv, ok := o.Parent.World.Mul(o.Parent.Armature.Bones[j].Rest).Mul(boneAxes).Inverse(); ok {
				n.m = inv.Mul(o.World)
			}
		} else if inv, ok := o.Parent.World.Inverse(); ok {
			n.m = inv.Mul(o.World)
		}
		parent.kids = append(parent.kids, n)
	}
	// An object disabled in renders (blend.Object.Hidden, with -evaluate render) keeps its node but draws nothing: no mesh, light, instances, strokes or hair.
	for _, o := range bi.sc.Objects {
		if o.Instance != nil && bi.nodes[o] != nil && !o.Hidden {
			bi.instance(o, bi.nodes[o], nil)
		}
	}
	for _, o := range bi.sc.Objects {
		if bi.nodes[o] != nil && !(o.Hidden && o.Light != nil) && bi.lens(o, bi.nodes[o]) {
			bi.oriented[o] = true
		}
		switch {
		case o.Speaker != nil:
			bi.bd.drop("object_type", o.Name, "a speaker has no glTF counterpart, so the GLB keeps only its node, as Blender's glTF exporter does; kiln import plays its sound from a sound emitter of the scene file")
		case o.LightProbe != nil:
			bi.bd.drop("object_type", o.Name, "a light probe has no glTF counterpart, so the GLB keeps only its node, as Blender's glTF exporter does; kiln import draws a sphere or volume probe as a reflection probe or probe grid of the scene file")
		case o.Volume != nil:
			bi.bd.drop("object_type", o.Name, "a volume has no glTF counterpart, so the GLB keeps only its node; kiln import draws its density grid as a fog volume of the scene file")
		}
	}
	for _, o := range bi.sc.Objects {
		if n := bi.nodes[o]; n != nil && len(o.Duplis) > 0 && !o.Hidden {
			bi.duplis(o, n)
		}
	}
	for _, o := range bi.sc.Objects {
		if n := bi.nodes[o]; n != nil && o.GreasePencil != nil && !o.Hidden {
			bi.greasePencil(o, n)
		}
	}
	for _, o := range bi.sc.Objects {
		if n := bi.nodes[o]; n != nil && !o.HideInstancer && !o.Hidden {
			if bi.fluidNodes(o, n) {
				continue
			}
			if bi.frameNodes(o, n) {
				bi.geometryNodesDraws(o, n)
				continue
			}
			if d, ok := bi.draw(o); ok {
				n.draws = append(n.draws, d)
			}
			bi.geometryNodesDraws(o, n)
		}
	}
	for _, o := range bi.sc.Objects {
		if n := bi.nodes[o]; n != nil && o.Mesh != nil && !o.Hidden {
			bi.hair(o, n)
		}
	}
}

// duplis adds the copies of its children that mesh object o instances on its vertices or faces below its node n, as Blender's glTF exporter does: each at its world transform, drawing its mesh unskinned, with the collection it instances, and not animated.
func (bi *blendImport) duplis(o *blend.Object, n *ixNode) {
	inv, ok := o.World.Inverse()
	if !ok {
		bi.bd.drop("instance", o.Name, "the object's transform has no inverse; the copies of its children it instances are left out")
		return
	}
	reported := map[*blend.Object]bool{}
	for _, d := range o.Duplis {
		bi.copyObject(o, n, d.Object, inv.Mul(d.World), reported)
	}
}

// copyObject adds below node n a copy of object c that object o instances, at transform m in n's space: drawing its mesh unskinned, with the collection it instances, and not animated. reported holds the objects whose copies have been reported, so each is reported once.
func (bi *blendImport) copyObject(o *blend.Object, n *ixNode, c *blend.Object, m polymesh.Mat4, reported map[*blend.Object]bool) {
	in := &ixNode{name: c.Name, m: m}
	n.kids = append(n.kids, in)
	if c.Instance != nil {
		bi.instance(c, in, nil)
	}
	bi.lens(c, in)
	if dr, ok := bi.draw(c); ok {
		if dr.skin != nil {
			dr.skin = nil
			if !reported[c] {
				bi.bd.drop("skin", c.Name, fmt.Sprintf("the copies of the mesh that %s instances are left in their rest pose, unskinned", o.Name))
			}
		}
		in.draws = append(in.draws, dr)
	}
	if reported[c] {
		return
	}
	reported[c] = true
	if c.Anim.Actions() != nil {
		bi.bd.drop("animation", c.Name, fmt.Sprintf("the copies of the object that %s instances are not animated", o.Name))
	}
	if len(c.Duplis) > 0 {
		bi.bd.drop("instance", c.Name, fmt.Sprintf("the copies of the object that %s instances do not instance its own children in turn", o.Name))
	}
}

// instance adds the objects of the collection empty o instances below its node n, as Blender's glTF exporter does: each object the collection does not parent at its world transform moved by the collection's offset, the others below their parents, and the collections they instance in turn. busy holds the collections being added, so a collection that instances itself is reported instead of added without end. A copy draws its mesh unskinned and is not animated. Read as Blender renders it, a collection or a copy disabled in renders draws nothing.
func (bi *blendImport) instance(o *blend.Object, n *ixNode, busy []*blend.Collection) {
	c := o.Instance
	if c.Hidden {
		return
	}
	if slices.Contains(busy, c) {
		bi.bd.drop("collection_instance", o.Name, fmt.Sprintf("the collection %s instances itself; the copy inside itself is left out", c.Name))
		return
	}
	busy = append(busy, c)
	off := polymesh.Translate([3]float64{-c.Offset[0], -c.Offset[1], -c.Offset[2]})
	nodes := map[*blend.Object]*ixNode{}
	for _, io := range c.Objects {
		in := &ixNode{name: io.Name, m: off.Mul(io.World)}
		parent := n
		if pn := nodes[io.Parent]; pn != nil {
			parent = pn
			in.m = io.Local
			if io.ParentBone != "" {
				// The copy has no joints, so an object a bone parents hangs from the armature at its rest place.
				if inv, ok := io.Parent.World.Inverse(); ok {
					in.m = inv.Mul(io.World)
				}
			}
		}
		nodes[io] = in
		parent.kids = append(parent.kids, in)
		if io.Anim.Actions() != nil {
			bi.bd.drop("animation", io.Name, fmt.Sprintf("the copy of the object that %s instances is not animated", o.Name))
		}
		if io.Instance != nil && !io.Hidden {
			bi.instance(io, in, busy)
		}
	}
	for _, io := range c.Objects {
		if io.Hidden {
			continue
		}
		in := nodes[io]
		bi.lens(io, in)
		d, ok := bi.draw(io)
		if !ok {
			continue
		}
		if d.skin != nil {
			d.skin = nil
			bi.bd.drop("skin", io.Name, fmt.Sprintf("the copy of the mesh that %s instances is left in its rest pose, unskinned", o.Name))
		}
		in.draws = append(in.draws, d)
	}
}

// blendZUp turns Blender's Z-up frame into glTF's Y-up one, and blendYUp back.
var (
	blendZUp = axisChange("z")
	blendYUp = polymesh.Mat4{1, 0, 0, 0, 0, 0, 1, 0, 0, -1, 0, 0, 0, 0, 0, 1}
)

// lens puts camera or light object o's camera or light on its node n and turns n as Blender's glTF exporter does: Blender aims both down their local -Z with +Y up, which the change to Y up turns into -Y, so the node is turned by the axis change and the objects hanging from it turned back. An area light, which glTF has no light for, turns its node all the same. It reports whether it turned n, which the animation of o and its children must then turn too.
func (bi *blendImport) lens(o *blend.Object, n *ixNode) bool {
	switch {
	case o.Camera != nil:
		n.camera = bi.cameraDoc(o.Camera)
	case o.Light != nil:
		n.light = bi.lightDoc(o)
	default:
		return false
	}
	n.m = n.m.Mul(blendZUp)
	for _, k := range n.kids {
		k.m = blendYUp.Mul(k.m)
	}
	return true
}

// cameraDoc is c as Blender's glTF exporter writes it: the vertical field of view of the scene's render size and the clipping distances, or an orthographic camera's height.
func (bi *blendImport) cameraDoc(c *blend.Camera) *sceneformat.Camera3DDoc {
	f32 := func(v float64) *float32 { x := float32(v); return &x }
	doc := &sceneformat.Camera3DDoc{Near: f32(c.ClipStart), Far: f32(c.ClipEnd)}
	if bi.sc.Camera != nil && bi.sc.Camera.Camera == c {
		doc.Current = true
	}
	w, h := bi.sc.Width, bi.sc.Height
	if c.Ortho {
		doc.Projection = sceneformat.ProjectionOrthographic
		doc.OrthoHeight = f32(c.OrthoScale * h / max(w, h))
		return doc
	}
	doc.Projection = sceneformat.ProjectionPerspective
	doc.FOV = f32(c.YFov(w, h) * 180 / math.Pi)
	return doc
}

// lightDoc is o's light as Blender's glTF exporter writes it in its default standard lighting mode: a sun's strength as lux (W/m² × 683 lm/W), a point or spot light's watts as candela (W / 4π × 683 lm/W), both scaled by the exposure, and a spot's cone. Its colour is the light's linear colour at full precision, as Blender's exporter writes it. An area light, which glTF has no light for, is reported and left out.
func (bi *blendImport) lightDoc(o *blend.Object) *sceneformat.LightDoc {
	l := o.Light
	col, scale := bi.lightColour(o)
	intensity := l.Energy * math.Exp2(l.Exposure) * scale
	doc := &sceneformat.LightDoc{ColorLinear: linearColour(col)}
	switch l.Type {
	case "sun":
		doc.Kind = sceneformat.LightDirectional
		intensity *= 683
	case "point":
		doc.Kind = sceneformat.LightPoint
		intensity = intensity / (4 * math.Pi) * 683
	case "spot":
		doc.Kind = sceneformat.LightSpot
		intensity = intensity / (4 * math.Pi) * 683
		outer := l.SpotSize / 2
		doc.OuterCone = new(float32)
		*doc.OuterCone = float32(outer * 180 / math.Pi)
		doc.InnerCone = float32((outer - outer*l.SpotBlend) * 180 / math.Pi)
	default:
		bi.bd.drop("light", o.Name, "an area light has no glTF light and is left out of the GLB; kiln import draws it as an area light of the scene file")
		return nil
	}
	v := float32(intensity)
	doc.Intensity = &v
	return doc
}

// linearColour is a linear colour as the full-precision linear colour a scene light takes (LightDoc.ColorLinear), each channel clamped to [0, 1].
func linearColour(c [3]float64) *[3]float32 {
	return &[3]float32{f32(max(0, min(1, c[0]))), f32(max(0, min(1, c[1]))), f32(max(0, min(1, c[2])))}
}

// linearHex writes a linear colour as the sRGB CSS colour a fog takes, rounded to 8 bits, as FogDoc and FogVolumeDoc hold no finer colour.
func linearHex(c [3]float64) string {
	var b [3]uint8
	for i, v := range c {
		v = max(0, min(1, v))
		if v <= 0.0031308 {
			v *= 12.92
		} else {
			v = 1.055*math.Pow(v, 1/2.4) - 0.055
		}
		b[i] = uint8(math.Round(v * 255))
	}
	return fmt.Sprintf("#%02x%02x%02x", b[0], b[1], b[2])
}

// blendUse is one ID an action animates through one of its slots: an object's transform (its bones' too for an armature), or, with keys set, the shape keys of the object's mesh.
type blendUse struct {
	o    *blend.Object
	slot *blend.Slot
	keys bool
}

// clips makes a clip of each action the scene's objects and shape keys play, actively or in the NLA, as Blender's glTF exporter does in its Actions mode: named after the action, sampled at every whole frame of its range at the frame's own time, and keying every ID the action animates through the slot it is played with, so an action with an armature slot and a shape key slot is one clip of bones and morph weights. An ID that plays one action through two slots of its type, actively and in a track or in two tracks, makes a clip of each further slot named after the action and the slot (Walk-Alt), as the exporter names it. An armature's clip keys every bone, at its pose where the action leaves it alone. The file's actions that its one armature does not play are its clips too, as armatureActions finds them.
func (bi *blendImport) clips() {
	byClip := map[blendClip][]blendUse{}
	var order []blendClip
	add := func(k blendClip, u blendUse) {
		if _, ok := byClip[k]; !ok {
			order = append(order, k)
		}
		byClip[k] = append(byClip[k], u)
	}
	play := func(d *blend.AnimData, u blendUse, idType string) {
		slots := map[*blend.Action][]*blend.Slot{}
		for _, st := range slotPlays(d) {
			s := st.Action.SlotFor(st.SlotHandle, idType)
			if s == nil || slices.Contains(slots[st.Action], s) {
				continue
			}
			k := blendClip{st.Action, st.Action.Name}
			if len(slots[st.Action]) > 0 {
				k.name = slotClipName(st.Action, s)
			}
			slots[st.Action] = append(slots[st.Action], s)
			u.slot = s
			add(k, u)
		}
	}
	for _, o := range bi.sc.Objects {
		play(o.Anim, blendUse{o: o}, "OB")
		if o.Mesh != nil && bi.morphs[o] != nil {
			play(o.Mesh.KeyAnim, blendUse{o: o, keys: true}, "KE")
		}
	}
	bi.armatureActions(add)
	fps := bi.sc.FPS
	if fps <= 0 {
		fps = 24
	}
	for _, k := range order {
		a := k.a
		frames, times := bi.clipFrames(a, fps)
		channels := 0
		for _, u := range byClip[k] {
			channels++
			if u.o.Armature != nil && !u.keys {
				channels += len(u.o.Armature.Bones)
			}
		}
		if !bi.clipFits(k.name, len(frames), channels) {
			continue
		}
		c := ixClip{name: k.name, times: times}
		hidden := map[*blend.Object]*blend.FCurve{}
		for _, u := range byClip[k] {
			ch := u.slot.Channels()
			for _, fc := range ch.Other {
				if bakesInfluence(fc.Path) || (u.keys && fc.Path == "eval_time" && u.o.Mesh.AbsoluteKeys) || (!u.keys && bi.bakesProperty(u.o, fc.Path)) {
					continue
				}
				if !u.keys && fc.Path == "hide_render" && bi.nodes[u.o] != nil {
					hidden[u.o] = fc
					continue
				}
				bi.bd.drop("animation", u.o.Name, fmt.Sprintf("the action %q animates %s[%d], which kiln does not import", a.Name, fc.Path, fc.Index))
			}
			if u.keys {
				bi.keyWeights(&c, u.o, a, u.slot, frames)
				continue
			}
			if len(ch.Object) > 0 || hidden[u.o] != nil {
				bi.objectChannel(&c, u.o, ch, frames)
			}
			if u.o.Armature != nil && (len(ch.Bones) > 0 || len(ch.Object) == 0) {
				bi.boneChannels(&c, u.o, ch, frames)
			}
		}
		bi.constrainClip(&c, byClip[k], frames)
		bi.hideInClip(&c, a, hidden, frames)
		bi.ix.clips = append(bi.ix.clips, c)
	}
	bi.gpClips()
	if len(order) == 0 {
		return
	}
	// Drivers are evaluated at the posed frame only, but those of the influence of constraints a clip bakes.
	for _, o := range bi.sc.Objects {
		if bi.nodes[o] != nil && o.Anim != nil && slices.ContainsFunc(o.Anim.Drivers, func(c *blend.FCurve) bool {
			return drivesImported(c) && !isModifierPath(c.Path) && !bi.bakesInfluenceDriver(o, c.Path)
		}) {
			bi.bd.drop("animation", o.Name, "its clips leave out the transforms its drivers set, which keep the posed frame's values")
		}
		if bi.morphs[o] != nil && o.Mesh.KeyAnim != nil && len(o.Mesh.KeyAnim.Drivers) > 0 {
			bi.bd.drop("animation", o.Name, "its clips leave out the shape key values its drivers set, which keep the posed frame's values")
		}
	}
}

// clipFrames returns the frames a clip of action a samples, as Blender's glTF exporter does: the whole frames from the start to the end of its range, each truncated toward zero, and their times in seconds. The exporter keys frame f at f / fps, not sliding the clip to start at zero; a range before frame 0 is slid to it. A range that goes past the frames a Blender scene can have, as a key can, is cut there and reported.
func (bi *blendImport) clipFrames(a *blend.Action, fps float64) (frames, times []float64) {
	from, to := a.Range()
	from, to = math.Trunc(from), math.Trunc(to)
	in := func(f float64) float64 { return min(max(f, -blend.MaxFrame), blend.MaxFrame) }
	start, end := in(from), in(to)
	if start > from || start < from || end > to || end < to {
		bi.bd.drop("animation", a.Name, fmt.Sprintf("the action goes from frame %g to %g, and a Blender scene from frame %d to %d; its clip holds frames %.0f to %.0f", float32(from), float32(to), -blend.MaxFrame, blend.MaxFrame, start, end))
	}
	zero := min(start, 0)
	for f := start; f <= end; f++ {
		frames = append(frames, f)
		times = append(times, (f-zero)/fps)
	}
	return frames, times
}

// maxClipMatrices is how many matrices the channels of one clip hold over its frames at most: 100 bones for 167,772 frames, over an hour and a half at 30 frames a second. They take 2 GB.
const maxClipMatrices = 1 << 24

// clipFits reports whether channels keyed at each of frames frames fit in the clip name, which is reported and left out when they do not.
func (bi *blendImport) clipFits(name string, frames, channels int) bool {
	if frames*channels <= maxClipMatrices {
		return true
	}
	bi.bd.drop("animation", name, fmt.Sprintf("the clip would key %d nodes at %d frames, more than the %d keys kiln gives a clip; it is left out", channels, frames, maxClipMatrices))
	return false
}

// armatureActions adds, through add, every action of the file that the scene's one armature does not play, as Blender's glTF exporter does with Export all Armature Actions, on by default: when the scene holds one armature and it has animation data, each such action whose first object slot keys a bone is a clip of the armature through that slot, so a move library kept by fake users comes out whole, and each further slot of it that keys bones a clip of its own named after the action and the slot, as the exporter writes them. Every action of the file no clip plays is reported and left out: one with no slot for bones, or any when the scene holds no armature with animation data or more than one armature, as the exporter leaves them out too.
func (bi *blendImport) armatureActions(add func(blendClip, blendUse)) {
	var rigs []*blend.Object
	for _, o := range bi.sc.Objects {
		if o.Armature != nil {
			rigs = append(rigs, o)
		}
	}
	others := bi.sc.OtherActions()
	var rig *blend.Object
	if len(rigs) == 1 && rigs[0].Anim != nil && bi.nodes[rigs[0]] != nil {
		rig = rigs[0]
		// An action another object plays is the armature's too when it keys bones.
		played := map[*blend.Action]bool{}
		for _, st := range rig.Anim.Actions() {
			played[st.Action] = true
		}
		var more []*blend.Action
		for _, o := range bi.sc.Objects {
			for _, st := range o.Anim.Actions() {
				if !played[st.Action] && !slices.Contains(more, st.Action) {
					more = append(more, st.Action)
				}
			}
		}
		others = append(more, others...)
	}
	why := "Blender's glTF exporter adds the actions no object plays only to a scene's one armature, and only those with bones"
	if len(rigs) > 1 {
		why = fmt.Sprintf("the scene holds %d armatures, and Blender's glTF exporter adds the actions no object plays only to a scene's one armature", len(rigs))
	}
	for _, a := range others {
		var slots []*blend.Slot
		if rig != nil {
			for _, s := range a.Slots {
				if s.IDType == "OB" && slices.ContainsFunc(slices.Concat(s.Curves, s.Muted), func(c *blend.FCurve) bool { return strings.HasPrefix(c.Path, "pose.bones") }) {
					slots = append(slots, s)
				}
			}
		}
		if len(slots) == 0 {
			if !bi.played(a) {
				bi.bd.drop("animation", a.Name, unplayed+", which is left out: "+why)
			}
			continue
		}
		add(blendClip{a, a.Name}, blendUse{o: rig, slot: slots[0]})
		for _, s := range slots[1:] {
			add(blendClip{a, slotClipName(a, s)}, blendUse{o: rig, slot: s})
		}
	}
}

// blendClip is one clip clips makes: the action it samples and its name, the action's own or, for a further slot an ID plays it through, slotClipName's.
type blendClip struct {
	a    *blend.Action
	name string
}

// slotClipName names the clip of a further slot s that an ID plays action a through, as Blender's glTF exporter names it: the action's name, a hyphen and the slot's name without its ID type (Walk-Alt for the slot OBAlt).
func slotClipName(a *blend.Action, s *blend.Slot) string {
	name := s.Name
	if len(name) > 2 {
		name = name[2:]
	}
	return a.Name + "-" + name
}

// slotPlays returns what d plays, its active action and then every strip of its tracks in order; unlike AnimData.Actions it keeps an action played again, which may be through another slot.
func slotPlays(d *blend.AnimData) []blend.NLAStrip {
	if d == nil {
		return nil
	}
	var out []blend.NLAStrip
	if d.Action != nil {
		out = append(out, blend.NLAStrip{Name: d.Action.Name, Action: d.Action, SlotHandle: d.SlotHandle})
	}
	for _, t := range d.Tracks {
		for _, s := range t.Strips {
			if s.Action != nil {
				out = append(out, s)
			}
		}
	}
	return out
}

// played reports whether an object, shape keys or Action constraint of the scene plays action a.
func (bi *blendImport) played(a *blend.Action) bool {
	if slices.Contains(bi.sc.Actions, a) {
		return true
	}
	for _, c := range bi.sc.ConstraintActions {
		if c == a {
			return true
		}
	}
	return false
}

// drivesImported reports whether driver curve c drives something an import keeps: a transform or pose bone channel rather than a custom property.
func drivesImported(c *blend.FCurve) bool {
	return !strings.HasPrefix(c.Path, `["`)
}

// objectChannel keys o's node by its animated transform, under its parent inverse as Read places it.
func (bi *blendImport) objectChannel(c *ixClip, o *blend.Object, ch blend.Channels, frames []float64) {
	n := bi.nodes[o]
	if n == nil {
		return
	}
	if o.Parent != nil && bi.nodes[o.Parent] == nil {
		bi.bd.drop("animation", o.Name, "the object's own animation is left out: it hangs from a parent that is not imported")
		return
	}
	out := ixChannel{node: n}
	base, ok := bi.shown[o]
	if !ok {
		base = o.Transform
	}
	for _, f := range frames {
		t := base
		blend.Apply(ch.Object, f, &t)
		out.matrices = append(out.matrices, bi.objectLocal(o, t))
	}
	out.step, out.keyed, out.optional = stepPaths(ch.Object), keyedPaths(ch.Object), true
	c.channels = append(c.channels, out)
}

// hideInClip scales each object of hidden to zero in clip c at the frames its hide_render curve hides it, as glTF has no visibility but KHR_node_visibility, which Blender's exporter does not write and NSGo Game does not play. Between a shown and a hidden frame the object shrinks or grows over the frame, and its children shrink with it, where Blender still renders them; both are reported.
func (bi *blendImport) hideInClip(c *ixClip, a *blend.Action, hidden map[*blend.Object]*blend.FCurve, frames []float64) {
	for _, o := range bi.sc.Objects {
		fc := hidden[o]
		if fc == nil {
			continue
		}
		i := slices.IndexFunc(c.channels, func(ch ixChannel) bool { return ch.node == bi.nodes[o] })
		if i < 0 {
			bi.bd.drop("animation", o.Name, fmt.Sprintf("the action %q animates hide_render, which kiln does not import", a.Name))
			continue
		}
		ms := c.channels[i].matrices
		c.channels[i].step = [3]bool{}
		for k, f := range frames {
			if k < len(ms) && fc.Eval(f) != 0 {
				for _, j := range []int{0, 1, 2, 4, 5, 6, 8, 9, 10} {
					ms[k][j] = 0
				}
			}
		}
		detail := fmt.Sprintf("the action %q animates hide_render, which its clip draws as the object scaled to zero, shrinking and growing over the frame it hides or shows on", a.Name)
		if slices.ContainsFunc(bi.sc.Objects, func(ch *blend.Object) bool { return ch.Parent == o && bi.nodes[ch] != nil }) {
			detail += "; its children, which Blender still renders, shrink with it"
		}
		bi.bd.drop("animation", o.Name, detail)
	}
}

// objectLocal is o's node's matrix for o's own transform t: under its parent inverse, below its bone's joint when it hangs from one, and turned as its node and its parent's are when they are a camera or light.
func (bi *blendImport) objectLocal(o *blend.Object, t blend.Transform) polymesh.Mat4 {
	m := t.Matrix()
	if o.Parent != nil {
		m = o.ParentInverse.Mul(m)
		if below, ok := bi.belowJoint(o); ok {
			m = below.Mul(m)
		} else if bi.oriented[o.Parent] {
			m = blendYUp.Mul(m)
		}
	}
	if bi.oriented[o] {
		m = m.Mul(blendZUp)
	}
	return m
}

// belowJoint is the place, below the joint of the bone o hangs from, of the frame o's parent inverse is in: the bone's tail, or with relative parenting the armature as the bone carries it from its rest. It is false when o hangs from no bone that has a joint.
func (bi *blendImport) belowJoint(o *blend.Object) (polymesh.Mat4, bool) {
	if o.ParentBone == "" || o.Parent == nil || o.Parent.Armature == nil {
		return polymesh.Mat4{}, false
	}
	bones := o.Parent.Armature.Bones
	j := slices.IndexFunc(bones, func(b *blend.Bone) bool { return b.Name == o.ParentBone })
	if j < 0 || j >= len(bi.joints[o.Parent]) {
		return polymesh.Mat4{}, false
	}
	joint, frame := boneAxes, polymesh.Identity()
	if b := bones[j]; b.Relative {
		joint = b.Rest.Mul(boneAxes)
	} else {
		frame[13] = b.Length
	}
	inv, ok := joint.Inverse()
	return inv.Mul(frame), ok
}

// boneChannels keys every bone of armature object o: its pose relative to its parent bone's, each posed by its pose basis, the action's curves set over the rest pose, as Blender's exporter resets every bone's basis before it plays an action, so a bone the action does not key stays in rest pose. At a frame its armature is in Rest Position (blend.Object.RestPositionAt) every bone is at rest.
func (bi *blendImport) boneChannels(c *ixClip, o *blend.Object, ch blend.Channels, frames []float64) {
	joints := bi.joints[o]
	bones := o.Armature.Bones
	n := min(len(bones), len(joints))
	out := make([]ixChannel, n)
	for j := range out {
		out[j] = ixChannel{node: joints[j]}
		out[j].step, out[j].keyed = stepPaths(ch.Bones[bones[j].Name]), keyedPaths(ch.Bones[bones[j].Name])
	}
	var posed []map[*blend.Bone]polymesh.Mat4
	var bases []func(b *blend.Bone) blend.Transform
	var restAt []float64
	for i, f := range frames {
		rest := o.RestPositionAt(f)
		if rest != o.RestPositionAt(frames[max(0, i-1)]) {
			restAt = append(restAt, f)
		}
		basis := func(b *blend.Bone) blend.Transform {
			// Resetting the basis matrix keeps the bone's rotation mode.
			t := restPose
			t.RotMode = bonePose(o, b).RotMode
			if !rest {
				blend.Apply(ch.Bones[b.Name], f, &t)
			}
			return t
		}
		poses := bonePoses(o.Armature, basis)
		for j := range out {
			out[j].matrices = append(out[j].matrices, jointMatrix(bones[j], poses))
		}
		posed, bases = append(posed, poses), append(bases, basis)
	}
	c.channels = append(c.channels, out...)
	bi.segmentChannels(c, o, posed, bases)
	// A bone whose keyed paths all step is a STEP channel, which switches at the frame as Blender does; one any curve interpolates is LINEAR, as Blender's glTF exporter samples it, and ramps over the frame before.
	if len(restAt) == 0 {
		return
	}
	var ramped []string
	for j := range out {
		for k := range 3 {
			if out[j].keyed[k] && !out[j].step[k] {
				ramped = append(ramped, bones[j].Name)
				break
			}
		}
	}
	if len(ramped) > 0 {
		at := make([]string, len(restAt))
		for i, f := range restAt {
			at[i] = strconv.FormatFloat(f, 'f', -1, 64)
		}
		bi.bd.drop("animation", o.Name, fmt.Sprintf("in the clip %q the armature's Pose Position or Rest Position switch changes at frame %s, where Blender switches its bones at once; the keys of %s, whose curves interpolate, are linear and move each over the frame before", c.name, strings.Join(at, ", "), strings.Join(ramped, ", ")))
	}
}

// bonePose is bone b's pose transform in armature object o, the one its actions animate from.
func bonePose(o *blend.Object, b *blend.Bone) blend.Transform {
	if t, ok := o.Pose[b.Name]; ok {
		return t
	}
	return restPose
}

// restPose is a bone's pose transform in rest pose.
var restPose = blend.Transform{Scale: [3]float64{1, 1, 1}, DScale: [3]float64{1, 1, 1}, Quat: [4]float64{1}, DQuat: [4]float64{1}, BBone: blend.UnposedBBone()}

// bonePoses is the pose matrix of every bone of armature a in its armature object's space, each posed by the pose transform basis gives it under its parent's as it inherits it.
func bonePoses(a *blend.Armature, basis func(b *blend.Bone) blend.Transform) map[*blend.Bone]polymesh.Mat4 {
	out := make(map[*blend.Bone]polymesh.Mat4, len(a.Bones))
	// Bones come after their parents.
	for _, b := range a.Bones {
		parent := polymesh.Identity()
		if b.Parent != nil {
			parent = out[b.Parent]
		}
		out[b] = b.PoseMatrix(parent, basis(b).Matrix())
	}
	return out
}

// jointMatrix is the matrix of bone b's joint for the pose matrices poses: its pose relative to its parent bone's, in the bones' own axes.
func jointMatrix(b *blend.Bone, poses map[*blend.Bone]polymesh.Mat4) polymesh.Mat4 {
	m := poses[b].Mul(boneAxes)
	if b.Parent != nil {
		if inv, ok := poses[b.Parent].Mul(boneAxes).Inverse(); ok {
			m = inv.Mul(m)
		}
	}
	return m
}

// activeClips lists the clips of the actions the scene's objects and shape keys play as their active action, each once, in object order, then the clip of the baked simulations. An action whose clip came out without a channel is left out, as the model has no clip of its name: built names the clips it has, beside the light, camera and material ones.
func (bi *blendImport) activeClips(built []string) []ActiveClip {
	made := map[string]float64{}
	for _, c := range bi.ix.clips {
		if n := len(c.times); n > 0 && (slices.Contains(built, c.name) || slices.ContainsFunc(bi.ptrClips, func(p pointerClip) bool { return p.name == c.name })) {
			made[c.name] = c.times[n-1]
		}
	}
	var out []ActiveClip
	add := func(d *blend.AnimData) {
		if d == nil || d.Action == nil {
			return
		}
		dur, ok := made[d.Action.Name]
		if ok && !slices.ContainsFunc(out, func(c ActiveClip) bool { return c.Name == d.Action.Name }) {
			out = append(out, ActiveClip{Name: d.Action.Name, Duration: dur})
		}
	}
	for _, o := range bi.sc.Objects {
		add(o.Anim)
		if o.Mesh != nil && bi.morphs[o] != nil {
			add(o.Mesh.KeyAnim)
		}
	}
	// Blender plays a baked simulation with the timeline, as it plays an active action.
	if dur, ok := made[simClipName]; ok {
		out = append(out, ActiveClip{Name: simClipName, Duration: dur})
	}
	// Blender plays a Grease Pencil object's keys with the timeline too.
	for _, name := range bi.gpClipNames {
		if dur, ok := made[name]; ok {
			out = append(out, ActiveClip{Name: name, Duration: dur})
		}
	}
	return out
}

// pose leaves every object and shape key, and its bones when bones is set and its armature is not in Rest Position (blend.Object.RestPositionAt), as Blender shows them at a scene frame: the values each ID's layers blend (blend.AnimData.Blend) over its own, then the transform channels, pose bone channels and shape key values its drivers set (blend.State.Driven), a driver kiln cannot evaluate being reported.
func (bi *blendImport) pose(frame float64, bones bool) {
	var st *blend.State
	state := func() *blend.State {
		if st == nil {
			st = bi.sc.Evaluate(frame)
			for _, p := range st.Problems {
				bi.bd.drop("driver", p.Target, p.Detail)
			}
		}
		return st
	}
	for _, o := range bi.sc.Objects {
		poses := map[string]blend.Transform{}
		if n := bi.nodes[o]; n != nil && o.Anim != nil {
			vals := o.Blended(frame)
			t := o.Transform
			var bone func(name string) *blend.Transform
			bp := map[string]*blend.Transform{}
			if o.Armature != nil && bones {
				bone = func(name string) *blend.Transform {
					p := bp[name]
					if p == nil {
						pose, ok := o.Pose[name]
						if !ok {
							pose = restPose
						}
						p = &pose
						bp[name] = p
					}
					return p
				}
			}
			moved := blend.SetTransforms(vals, &t, bone)
			for name, p := range bp {
				poses[name] = *p
			}
			driven := false
			if len(o.Anim.Drivers) > 0 {
				var bp map[string]blend.Transform
				if o.Armature != nil && bones {
					bp = poses
				}
				driven = state().Driven(o, &t, bp, nil)
			}
			// An object hanging from a parent left out keeps its place, as its clips do.
			if (moved || driven) && (o.Parent == nil || bi.nodes[o.Parent] != nil) {
				n.m = bi.objectLocal(o, t)
				bi.shown[o] = t
			}
		}
		// A bone no layer keys stays in the pose the file was saved in, as Blender shows it; an armature in Rest Position keeps every joint at rest.
		if o.Armature != nil && bones && !o.RestPositionAt(frame) {
			basis := func(b *blend.Bone) blend.Transform {
				if p, ok := poses[b.Name]; ok {
					return p
				}
				return bonePose(o, b)
			}
			posed := bonePoses(o.Armature, basis)
			for j, b := range o.Armature.Bones {
				if j < len(bi.joints[o]) {
					bi.joints[o][j].m = jointMatrix(b, posed)
				}
			}
			bi.setSegments(o, posed, basis)
			bi.posedBasis[o] = basis
		}
		morph := bi.morphs[o]
		if morph == nil || o.Mesh.KeyAnim == nil {
			continue
		}
		keys := o.Mesh.ShapeKeys[1:]
		blended := o.KeysBlended(frame)
		for k, kb := range keys {
			if v, ok := blended[kb.Name]; ok && !kb.Mute && k < len(morph.weights) {
				morph.weights[k] = slid(kb, v)
			}
		}
		if len(o.Mesh.KeyAnim.Drivers) > 0 {
			driven := map[string]float64{}
			state().Driven(o, nil, nil, driven)
			for k, kb := range keys {
				if v, ok := driven[kb.Name]; ok && !kb.Mute && k < len(morph.weights) {
					morph.weights[k] = slid(kb, v)
				}
			}
		}
	}
	if bi.cons.Any() {
		bi.constrainPose(state(), bones)
	}
}

// slid is a value an animation or driver gives shape key k, clamped to the key's slider range as Blender clamps it.
func slid(k blend.ShapeKey, v float64) float64 {
	return max(float64(k.SliderMin), min(float64(k.SliderMax), v))
}

// keyWeights keys the morph weights of o's mesh as action a plays its shape keys through slot, each key a value curve does not reach at its value, or for absolute keys by the weights the evaluation time gives them when the slot keys it. As Blender's glTF exporter samples a shape key clip, a is set active over the shape keys' NLA tracks, which play under it.
func (bi *blendImport) keyWeights(c *ixClip, o *blend.Object, a *blend.Action, slot *blend.Slot, frames []float64) {
	morph := bi.morphs[o]
	keys := o.Mesh.ShapeKeys[1:]
	w := ixWeights{morph: morph}
	if o.Mesh.AbsoluteKeys && !slices.ContainsFunc(slot.Curves, func(fc *blend.FCurve) bool { return fc.Path == "eval_time" }) {
		return
	}
	for _, f := range frames {
		vals := o.KeysPlaying(a, slot.Handle, f)
		vs := slices.Clone(morph.weights)
		for i, k := range keys {
			if v, ok := vals[k.Name]; ok && i < len(vs) && (o.Mesh.AbsoluteKeys || !k.Mute) {
				if !o.Mesh.AbsoluteKeys {
					v = slid(k, v)
				}
				vs[i] = v
			}
		}
		w.values = append(w.values, vs)
	}
	c.weights = append(c.weights, w)
}

// boneAxes turns a bone's rest frame, which Blender points along its local +Y, into its joint's frame in the file: the builder's change to Y up conjugates every node by the axis change, so a joint keeps the bone's own axes once it is turned back here, as Blender's glTF exporter keeps them.
var boneAxes = axisChange("z")

// addJoints adds a node per bone of armature object o below its node, each at its rest pose relative to its parent bone (or the armature), in the bone's own axes.
func (bi *blendImport) addJoints(o *blend.Object, n *ixNode) {
	byBone := map[*blend.Bone]*ixNode{}
	var out []*ixNode
	for _, b := range o.Armature.Bones {
		m := b.Rest.Mul(boneAxes)
		parent := n
		if b.Parent != nil {
			if pn := byBone[b.Parent]; pn != nil {
				parent = pn
				if inv, ok := b.Parent.Rest.Mul(boneAxes).Inverse(); ok {
					m = inv.Mul(m)
				}
			}
		}
		jn := &ixNode{name: b.Name, label: o.Name + ":" + b.Name, m: m}
		byBone[b] = jn
		parent.kids = append(parent.kids, jn)
		out = append(out, jn)
	}
	bi.joints[o] = bi.addSegments(o, n, out)
}

// draw returns the drawable of mesh, point cloud or Curves object o, made once however many nodes draw it, and false for an object without a mesh, points or curves to draw.
func (bi *blendImport) draw(o *blend.Object) (ixDraw, bool) {
	if d, ok := bi.draws[o]; ok {
		return d, true
	}
	var d ixDraw
	switch {
	case o.PointCloud != nil && len(o.PointCloud.Positions) > 0:
		var ok bool
		if d, ok = bi.pointCloud(o, o.PointCloud); !ok {
			return ixDraw{}, false
		}
	case o.Curves != nil && (len(o.Curves.Positions) > 0 || len(o.Modifiers) > 0):
		var ok bool
		if d, ok = bi.curves(o); !ok {
			return ixDraw{}, false
		}
	case o.Mesh != nil && (len(o.Mesh.Positions) > 0 || len(o.Modifiers) > 0 || len(o.Mesh.Instances) > 0 || o.Mesh.Points != nil):
		// An empty mesh draws what its modifiers make, as a Volume to Mesh modifier does, and BlendOptions.Prepare gives an object the instances and points a graph made.
		m := bi.modifiedMeshes[o]
		if m == nil {
			m = bi.modified(o)
			bi.modifiedMeshes[o] = m
		}
		if len(m.Positions) == 0 {
			return ixDraw{}, false
		}
		d = bi.meshDraw(o, m)
	default:
		return ixDraw{}, false
	}
	bi.draws[o] = d
	return d, true
}

// modified returns mesh object o's mesh after the modifiers kiln evaluates at the frame the scene is posed at (posedMesh), reporting those it does not; for a Curves object, the mesh without elements that carries its curves (blend.Mesh.Curves) after them, with what else its Geometry Nodes modifiers make.
func (bi *blendImport) modified(o *blend.Object) *blend.Mesh { return bi.posedMesh(o, reportAll) }

// posedMesh is mesh object o's mesh as its modifiers make it at the frame the scene is posed at, bi.at's, reporting what report says: with everything they read, bones posed too, and the properties of the modifiers and mesh data as the scene's animation has them there (meshThen) rather than as the file saves them, as Blender's glTF exporter evaluates the mesh at that frame.
func (bi *blendImport) posedMesh(o *blend.Object, report stackReport) *blend.Mesh {
	names, placed := bi.timeVarying(o)
	if len(names) == 0 && animatedModifiers(o) == nil {
		return bi.sound(o, bi.modifiedAt(o, bi.at, report), bi.at.Frame, report)
	}
	return bi.meshThen(o, placed, bi.at.Frame, report)
}

// restPositionFlag is the object's modifier flag that adds the rest_position attribute to its evaluated mesh (Object.add_rest_position_attribute), which Deform Curves on Surface moves hair from.
const restPositionFlag = 1

// withRestPosition is m with its positions copied to the point attribute rest_position, as Blender gives them to the modifiers of an object set to add them.
func withRestPosition(m *blend.Mesh) *blend.Mesh {
	out := *m
	vals := make([]float32, 0, 3*len(m.Positions))
	for _, p := range m.Positions {
		vals = append(vals, p[0], p[1], p[2])
	}
	out.Attributes = append(slices.DeleteFunc(slices.Clone(m.Attributes), func(a blend.Attribute) bool { return a.Name == "rest_position" }), blend.Attribute{Name: "rest_position", Domain: "point", Type: "float3", Components: 3, Values: vals})
	return &out
}

// modifierOf names a modifier of an object.
type modifierOf struct {
	object *blend.Object
	name   string
}

// stackReport is what modifiedFrom reports of the modifier stack it evaluates.
type stackReport int

const (
	// asRead reports nothing but what readArmature leaves out, and gives the object the shape other objects' modifiers read: its shape keys mixed and its Armature modifiers applied, which its own drawable carries as morph targets and a skin.
	asRead stackReport = iota
	reportNothing
	// reportFailures reports the modifiers it cannot evaluate and nothing else, for the meshes of frames other than the posed one, which may be all that is drawn of an object whose stack changes its vertex count over time (frameNodes).
	reportFailures
	// reportAll also reports the edge marks a modifier loses and records the deform modifiers after the armature that skins the mesh (afterArmature), for the mesh drawn at the posed frame.
	reportAll
)

// modifiedAt is modified with the scene at, such as at another frame, reporting what report says.
func (bi *blendImport) modifiedAt(o *blend.Object, at *blend.Scene, report stackReport) *blend.Mesh {
	bi.stepTo(o, at, report)
	return bi.modifiedFrom(o, at, report, false, nil, nil)
}

// stepTo evaluates o's modifiers at each frame before at's that a simulation zone without a bake among them has not stepped through, so each step reads the scene as it is at the step's own frame, as Blender's do. A modifier that fails once keeps no state to go on from and is not stepped again, and an object being stepped, which its own steps evaluate and an object it reads may read back, is not stepped inside.
func (bi *blendImport) stepTo(o *blend.Object, at *blend.Scene, report stackReport) {
	if bi.stepping[o] {
		return
	}
	next := at.Frame
	var steps []modifierOf
	for _, md := range o.Modifiers {
		k := modifierOf{o, md.Name}
		if md.Viewport && md.Kind == "nodes" && !bi.failed[k] {
			md.Scene, md.Memo = at, bi.memoOf(o, report)
			if f, ok := blendgeo.NextStep(o, md); ok {
				next, steps = min(next, float64(f)), append(steps, k)
			}
		}
	}
	// The modifier reports a longer way.
	if next >= at.Frame || at.Frame-next > gn.MaxSteps {
		return
	}
	_, placed := bi.timeVarying(o)
	bi.stepping[o] = true
	defer delete(bi.stepping, o)
	for f := next; f < at.Frame; f++ {
		if steps = slices.DeleteFunc(steps, func(k modifierOf) bool { return bi.failed[k] }); len(steps) == 0 {
			return
		}
		bi.meshThen(o, placed, f, min(report, reportFailures))
	}
}

// geometryAt returns all of object o's geometry after its modifiers with the scene at, as Object Info reads it (blend.Modifier.Geometry, asRead).
func (bi *blendImport) geometryAt(o *blend.Object, at *blend.Scene) *blend.Mesh {
	if o.PointCloud != nil {
		return bi.modifiedFrom(o, at, asRead, true, o.Geometry(), o.Modifiers)
	}
	bi.stepTo(o, at, asRead)
	m := bi.modifiedFrom(o, at, asRead, true, nil, nil)
	if !bi.readsApart(o) {
		bi.hold(heldKey{o, true}, m, at.Frame)
	}
	return m
}

// splinesFirst reports whether the modifiers left to run on curve or text object o once its control points are moved, rest, start from its splines as curves rather than from the mesh Blender tessellates of them: Blender gives it curves (blend.Object.GivesCurves) and the first of rest that is on is a Geometry Nodes modifier, any other kind running on the mesh. With none on, they do for an object read whole and not for one drawn.
func splinesFirst(o *blend.Object, rest []blend.Modifier, whole bool) bool {
	if !o.GivesCurves() {
		return false
	}
	for _, md := range rest {
		if md.Viewport && (md.Kind != "nodes" || md.Value.Ptr("node_group") != 0) {
			return md.Kind == "nodes"
		}
	}
	return whole
}

// modifiedFrom is modifiedAt that, when start is set, runs the modifiers from on mesh start rather than the object's own stack on its own mesh, and for an object read whole (geometryAt) keeps the splines of a curve or text object that no modifier makes a mesh of as curves.
func (bi *blendImport) modifiedFrom(o *blend.Object, at *blend.Scene, report stackReport, whole bool, start *blend.Mesh, from []blend.Modifier) *blend.Mesh {
	m, what := o.Mesh, "mesh"
	if start != nil {
		m = start
	} else if o.Curves != nil {
		m, what = &blend.Mesh{Name: o.Curves.Name, Materials: o.Curves.Materials, Curves: o.Curves}, "curves"
	}
	drop := func(kind, detail string) {
		if report > reportNothing {
			bi.bd.drop(kind, o.Name, detail)
		}
	}
	// points runs md on the control points m of curve ob, which another object follows or is made with, or reports it and returns m when it is not evaluated there.
	var points blend.PointEval
	points = func(ob *blend.Object, m *blend.Mesh, md blend.Modifier) *blend.Mesh {
		md.Scene, md.Points = at, points
		out, err := blendmod.EvalPoints(ob, m, md)
		if err != nil {
			drop("modifier", fmt.Sprintf("the %s modifier %q of the curve %s, which the %s follows, is left out there: %v; export glTF from Blender to keep it", md.Kind, md.Name, ob.Name, what, err))
			return m
		}
		return out
	}
	lastNodes := ""
	// apply runs md on ob's mesh m, or reports it and returns m when it is not evaluated.
	apply := func(ob *blend.Object, m *blend.Mesh, md blend.Modifier) *blend.Mesh {
		eval := blendModifiers[md.Kind]
		if md.Kind == "armature" {
			eval = func(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
				return bi.readArmature(o, m, md, at), nil
			}
		}
		if eval == nil {
			drop("modifier", fmt.Sprintf("the %s modifier %q is not evaluated; the %s is read without it; export glTF from Blender to keep it", md.Kind, md.Name, what))
			return m
		}
		md.Scene, md.Points = at, points
		if start == nil {
			md.Memo, md.Keep = bi.memoOf(o, report), bi.keep
		}
		md.Warn = func(detail string) {
			drop("texture_file", fmt.Sprintf("the %s modifier %q: %s", md.Kind, md.Name, detail))
		}
		md.Differs = func(detail string) {
			kind := "modifier"
			if md.Kind == "nodes" {
				kind = "geometry_nodes"
			}
			drop(kind, fmt.Sprintf("the %s modifier %q: %s", md.Kind, md.Name, detail))
		}
		md.Evaluate = func(c *blend.Object) *blend.Mesh {
			if c == o || c.Mesh == nil {
				return nil
			}
			cm := bi.readMesh(c, at, false)
			if md.Kind == "array" {
				// A cap's place comes from the array alone.
				return bi.uncarried(c, cm, bi.resting)
			}
			return cm
		}
		md.Geometry = func(c *blend.Object) *blend.Mesh {
			if c.Volume != nil {
				drop("geometry_nodes", fmt.Sprintf("the geometry nodes modifier %q reads the volume object %q; its grids are not read there and are left out", md.Name, c.Name))
			}
			if c == o || c.Geometry() == nil {
				return nil
			}
			return bi.readMesh(c, at, true)
		}
		out, err := eval(ob, m, md)
		if err != nil && md.Kind == "nodes" {
			bi.failed[modifierOf{ob, md.Name}] = true
		}
		if errors.Is(err, blend.ErrNodeGroup) {
			drop("geometry_nodes", fmt.Sprintf("the geometry nodes modifier %q is not evaluated: %v; the %s is read without it; export glTF from Blender to keep it", md.Name, err, what))
			return m
		}
		if err != nil {
			drop("modifier", fmt.Sprintf("the %s modifier %q is left out: %v; the %s is read without it; export glTF from Blender to keep it", md.Kind, md.Name, err, what))
			return m
		}
		if report == reportAll && ob == o {
			bi.lostMarks(o, md, m, out)
		}
		if md.Kind != "nodes" && out != m && (m.Curves != nil || m.Points != nil || m.Instances != nil) {
			// The other modifiers change the mesh alone and leave the curves, points and instances that Geometry Nodes made as they are.
			c := *out
			c.Curves, c.Points, c.Instances = m.Curves, m.Points, m.Instances
			out = &c
		}
		if md.Kind == "nodes" {
			lastNodes = md.Name
			for _, s := range out.LeftOut {
				drop("geometry_nodes", fmt.Sprintf("the geometry nodes modifier %q makes %s; they are left out", md.Name, s))
			}
		}
		return out
	}
	mods := o.Modifiers
	// onPoints runs md on the control points of the curve object, or as points does on those of a curve it is made with.
	onPoints := func(ob *blend.Object, pm *blend.Mesh, md blend.Modifier) *blend.Mesh {
		if ob.Value.Block() != o.Value.Block() {
			return points(ob, pm, md)
		}
		if md.Kind == "armature" && report == asRead {
			return points(ob, pm, md)
		}
		if md.Kind == "armature" {
			drop("modifier", fmt.Sprintf("the armature modifier %q moves the curve's control points in Blender; kiln skins its mesh instead", md.Name))
			return pm
		}
		return apply(ob, pm, md)
	}
	_, rest := o.PointModifiers()
	curves := start == nil && splinesFirst(o, rest, whole)
	if start != nil {
		mods = from
	} else if curves {
		cm, err := o.SplineCurves(onPoints)
		if err != nil {
			drop("modifier", fmt.Sprintf("the modifiers on the curve's control points are left out: %v; the curve is read without them; export glTF from Blender to keep them", err))
			cm = o.Geometry()
		}
		m, mods, what = cm, rest, "curve"
	} else if o.Curves == nil {
		// A curve's hooks, and the deform modifiers before the last of them or one set to Apply on Spline, move its control points before it is tessellated, as they move those of its bevel and taper objects and of the curve a text follows.
		made, rest, err := o.SplineModifiers(onPoints)
		if err != nil {
			drop("modifier", fmt.Sprintf("the modifiers on the curve's control points are left out: %v; the curve is read without them; export glTF from Blender to keep them", err))
		} else {
			m, mods = made, rest
		}
	}
	if start == nil && o.Curves == nil && m != nil && (len(o.Modifiers) > 0 || report == asRead) && o.Value.Int("modifier_flag")&restPositionFlag != 0 {
		m = withRestPosition(m)
	}
	if start == nil && report == asRead && o.Type == "mesh" {
		m = bi.keyShaped(o, m, at)
	}
	carries := start == nil && report == asRead && bi.resting != nil && m != nil && m.Curves == nil
	if carries {
		m = bi.carry(o, m, bi.resting)
	}
	arm := -1
	if start == nil && report != asRead && o.Type == "mesh" {
		arm = bi.skinningArmature(mods)
	}
	was := bi.resting
	unrest := func() {}
	defer func() { unrest() }()
	skinned := was
	// weighed names the skinGroups the mesh has been given.
	var weighed []string
	for i, md := range mods {
		if i == arm {
			if report == reportAll {
				bi.afterArmature(o, m, mods[i:])
			}
			skinned = md.Objects["object"]
		}
		if a := md.Objects["object"]; md.Viewport && md.Kind == "armature" && (arm >= 0 && bi.skinningArmature(mods[i:i+1]) == 0 && bi.takesIn(o, mods[i+1:]) || carries && a == was) {
			m = bi.weighed(o, m, a, md, at.Frame)
			weighed = append(weighed, bi.skinGroups(a))
		}
		if !md.Viewport || md.Kind == "armature" && report != asRead {
			continue
		}
		if curves && md.Kind != "nodes" && len(m.Positions) == 0 {
			// The other modifiers change only the mesh the Geometry Nodes before them make of the curves.
			continue
		}
		rests := skinned
		if report != asRead {
			rests = readsResting(md, skinned)
		}
		if rests != bi.resting {
			unrest()
			unrest = bi.rest(rests, at.Frame)
		}
		if report == reportAll && rests != nil {
			for _, r := range bi.reads(o, md) {
				if why := bi.movesTwice(r.Object, rests); r.Place && why != "" {
					drop("modifier", fmt.Sprintf("the %s modifier %q comes after the Armature modifier and reads the object %q, %s", md.Kind, md.Name, r.Object.Name, why))
				}
			}
		}
		m = apply(o, m, md)
	}
	if carries {
		m = bi.carry(o, m, was)
	}
	if len(weighed) > 0 {
		// Nodes may have put another mesh in its place.
		m, _ = withGroups(o, m, weighed...)
	}
	if o.Curves == nil && lastNodes != "" && m.Curves != nil && len(m.Curves.Offsets) > 1 {
		// A mesh object's curves are left out, as Blender's glTF exporter leaves them out; a Curves object draws them (blendImport.curves).
		drop("geometry_nodes", fmt.Sprintf("the geometry nodes modifier %q makes %d curves, which kiln does not draw, as Blender's glTF exporter leaves curves out; they are left out", lastNodes, len(m.Curves.Offsets)-1))
	}
	return m
}

// cornerNormals returns m's corner normals as Blender's glTF exporter writes them: blend.Mesh.CornerNormals, each scaled to unit length where Blender's own is shorter, as a custom normal in a fan whose first edge has no length is.
func (bi *blendImport) cornerNormals(m *blend.Mesh) [][3]float32 {
	ns := m.CornerNormals(bi.sc.Version)
	for c, n := range ns {
		l := math.Sqrt(float64(n[0])*float64(n[0]) + float64(n[1])*float64(n[1]) + float64(n[2])*float64(n[2]))
		if l > 0 && math.Abs(l-1) > 1e-3 {
			ns[c] = [3]float32{float32(float64(n[0]) / l), float32(float64(n[1]) / l), float32(float64(n[2]) / l)}
		}
	}
	return ns
}

// meshDraw makes the drawable of object o drawing mesh m: m split into vertices and grouped by material slot, with its skin and shape keys.
func (bi *blendImport) meshDraw(o *blend.Object, m *blend.Mesh) ixDraw {
	normals := bi.cornerNormals(m)
	m, normals, undisplaced := bi.displace(o, m, normals)
	slots := bi.slots(o, m)
	// The colour attribute a material draws as its base colour, the render one when it names none, or the render one of a mesh without materials, is COLOR_0, as Blender's exporter writes them.
	var dc drawnCorners
	dc.col, dc.colored = bi.vertexColor(slots)
	if !dc.colored && !slices.ContainsFunc(slots, func(mt *blend.Material) bool { return mt != nil }) {
		dc.colored = true
	}
	// Blender's exporter writes every UV map as a TEXCOORD set; kiln keeps the render one first, as TEXCOORD_0, which the materials are baked over, and the others follow in their order. A map without data, as one of a mesh without corners, is left out.
	drawn := dc.of(m)
	var uv [][2]float32
	var uvSets [][][2]float32
	if len(drawn.uvs) > 0 {
		uv = drawn.uvs[0]
	}
	if len(drawn.uvs) > 1 {
		uvSets = drawn.uvs[1:]
	}
	if uv != nil {
		uv = finiteVectors(bi, o, m.UVs[0].Name, uv)
		uvSets = slices.Clone(uvSets)
		next := 0
		for _, u := range m.UVs[1:] {
			if next < len(uvSets) && len(u.Data) == len(m.CornerVerts) {
				uvSets[next] = finiteVectors(bi, o, u.Name, u.Data)
				next++
			}
		}
	}
	finiteColor := func(c *blend.ColorAttribute) *blend.ColorAttribute {
		out := *c
		out.Data = finiteVectors(bi, o, c.Name, c.Data)
		return &out
	}
	col := drawn.col
	// Blender's exporter writes the other colour attributes too, as COLOR_1 on, which a game's shaders read as masks; kiln writes them in the mesh's order, the render one first, each channel held to [0, 1] as Blender's normalised integers hold it. Where no material reads a colour, the builder gives them a white COLOR_0, as Blender's exporter does, so the materials draw as they do without it.
	var extraCols []*blend.ColorAttribute
	for i := range m.Colors {
		if c := &m.Colors[i]; c != col {
			extraCols = append(extraCols, finiteColor(c))
		}
	}
	if col != nil {
		col = finiteColor(col)
	}
	var colTable customTable
	colRow := make([]float32, 0, 4*len(extraCols))
	var uvTable customTable
	uvRow := make([]float32, 0, 2*len(uvSets))
	// The UV maps and colour that change over the frames simTargets bakes split vertices on their values at every frame, so each vertex takes one offset at each.
	frames := bi.drawnFrames(o, dc, drawn)
	var frameTable customTable
	var frameRow []float32
	// Blender's exporter splits vertices on every attribute it writes; extra numbers the corner's values of them in table.
	customs := bi.customAttributes(o, m)
	var table customTable
	row := make([]float32, 0, 16)
	// keyNormals holds each shape key's corner normals, on which Blender's exporter splits vertices as on the mesh's own.
	keyNormals := bi.keyCornerNormals(m, undisplaced != nil)
	var keyTable customTable
	var keyRow []float32
	type key struct {
		v     int32
		n     [3]float32
		uv    [2]float32
		uvs   int32
		col   [4]float32
		cols  int32
		extra int32
		keyN  int32
		frame int32
	}
	var w polymesh.Welder[key]
	// corners holds a corner of each vertex, whose normal is the vertex's.
	var corners []int32
	nSlots := max(1, len(slots))
	groups, faces := make([][]uint32, nSlots), make([][]uint32, nSlots)
	// tiles splits the faces of a slot whose material samples a tiled image by their UDIM tile: the slot's group takes the first tile met, each other tile a group appended for it, and the faces' UVs move by their tile into the UV square.
	tiles := newBlendTiles(nSlots, func(slot int) bool { return slot < len(slots) && bi.udimSlot(slots[slot]) })
	for f := range m.Faces() {
		a, b := m.Face(f)
		if b-a < 3 {
			continue
		}
		slot := 0
		if m.MaterialIndex != nil {
			slot = int(max(0, min(m.MaterialIndex[f], int32(nSlots-1))))
		}
		g, tu, tv := tiles.group(m, f, slot)
		for len(groups) <= g {
			groups, faces = append(groups, nil), append(faces, nil)
		}
		tris := m.Triangles(f)
		if len(tris) > 0 {
			faces[g] = append(faces[g], uint32(len(tris)+2))
		}
		for _, t := range tris {
			for _, c := range t {
				// Blender's exporter splits vertices on normals rounded to four decimals and on its own flipped UVs, so the same corners share a vertex.
				kv := key{v: m.CornerVerts[c], n: roundNormal(normals[c])}
				if uv != nil {
					kv.uv = [2]float32{uv[c][0] - tu, 1 - (uv[c][1] - tv)}
				}
				if uvSets != nil {
					uvRow = uvRow[:0]
					for _, set := range uvSets {
						uvRow = append(uvRow, set[c][0], 1-set[c][1])
					}
					kv.uvs = uvTable.id(uvRow)
				}
				if extraCols != nil {
					colRow = colRow[:0]
					for _, ec := range extraCols {
						i := m.CornerVerts[c]
						if ec.Corner {
							i = c
						}
						for _, v := range ec.Data[i] {
							colRow = append(colRow, clamp32(v))
						}
					}
					kv.cols = colTable.id(colRow)
				}
				if col != nil {
					if col.Corner {
						kv.col = col.Data[c]
					} else {
						kv.col = col.Data[kv.v]
					}
				}
				if customs != nil {
					row = row[:0]
					for i := range customs {
						row = append(row, customs[i].at(m, f, int(c))...)
					}
					kv.extra = table.id(row)
				}
				if keyNormals != nil {
					keyRow = keyRow[:0]
					for _, kn := range keyNormals {
						r := roundNormal(kn[c])
						keyRow = append(keyRow, r[:]...)
					}
					kv.keyN = keyTable.id(keyRow)
				}
				if frames != nil {
					frameRow = frameRow[:0]
					for _, fd := range frames {
						frameRow = fd.row(frameRow, c)
					}
					kv.frame = frameTable.id(frameRow)
				}
				vi := w.Vertex(kv)
				if int(vi) == len(corners) {
					corners = append(corners, c)
				}
				groups[g] = append(groups[g], vi)
			}
		}
	}
	im := &ixMesh{name: m.Name, groups: groups, faces: faces}
	bi.evaluated[im] = blendSource{o: o, m: m}
	off := 0
	for _, a := range customs {
		ic := ixCustom{name: a.name, format: a.format, comps: a.comps, data: make([]float32, 0, len(w.Keys)*a.comps)}
		for _, k := range w.Keys {
			ic.data = append(ic.data, table.rows[k.extra][off:off+a.comps]...)
		}
		off += a.comps
		im.custom = append(im.custom, ic)
	}
	for _, k := range w.Keys {
		p := m.Positions[k.v]
		im.pos = append(im.pos, [3]float64{float64(p[0]), float64(p[1]), float64(p[2])})
		im.nrm = append(im.nrm, [3]float64{float64(k.n[0]), float64(k.n[1]), float64(k.n[2])})
		if uv != nil {
			im.uv = append(im.uv, [2]float64{float64(k.uv[0]), 1 - float64(k.uv[1])})
		}
		if uvSets != nil {
			r := uvTable.rows[k.uvs]
			for i := range uvSets {
				if i == len(im.uvSets) {
					im.uvSets = append(im.uvSets, make([][2]float64, 0, len(w.Keys)))
				}
				im.uvSets[i] = append(im.uvSets[i], [2]float64{float64(r[2*i]), 1 - float64(r[2*i+1])})
			}
		}
		if col != nil {
			im.col = append(im.col, [4]float64{float64(k.col[0]), float64(k.col[1]), float64(k.col[2]), float64(k.col[3])})
		}
		if extraCols != nil {
			r := colTable.rows[k.cols]
			for i := range extraCols {
				if i == len(im.cols) {
					im.cols = append(im.cols, make([][4]float64, 0, len(w.Keys)))
				}
				im.cols[i] = append(im.cols[i], [4]float64{float64(r[4*i]), float64(r[4*i+1]), float64(r[4*i+2]), float64(r[4*i+3])})
			}
		}
		im.points = append(im.points, int(k.v))
	}
	colorMats := map[int]bool{}
	d := ixDraw{mesh: im, colorMats: colorMats}
	for gi := range groups {
		i := tiles.slot(gi)
		mi := -1
		if i < len(slots) && slots[i] != nil {
			var colors bool
			mi, colors = bi.slotMaterial(o, slots[i], m, normals, undisplaced, i, nSlots, tiles.tile(gi))
			if colors && col != nil {
				colorMats[mi] = true
			}
		}
		d.mats = append(d.mats, mi)
	}
	d.morph = bi.shapeKeys(o, m, im, corners, normals, keyNormals)
	bi.morphs[o] = d.morph
	base := m.Positions
	if undisplaced != nil {
		base = undisplaced
	}
	d.morph = bi.simTargets(o, base, corners, im, dc, drawn, d.morph)
	if !bi.unskinned[o] {
		d.skin = bi.skin(o, m)
	}
	return d
}

// world bakes the scene's world, nil for none, to an equirectangular image as wide as the widest image its nodes sample, at most 4096 texels, else 1024, or 64 for a world of one colour.
func (bi *blendImport) world() *WorldImage {
	w := bi.sc.World
	if w == nil {
		return nil
	}
	name := "world " + w.Name
	cw := blendshader.CompileWorld(w, blendshader.Options{
		Image: func(img *blend.Image) (image.Image, error) {
			if tex := bi.image(img, name); tex != nil {
				return tex.Image, nil
			}
			return nil, nil
		},
		Warn: func(kind, detail string) { bi.bd.drop(kind, name, detail) },
	})
	width := 1024
	if iw := cw.ImageWidth(); iw > 0 {
		width = min(iw, 4096)
	}
	if _, ok := cw.Constant(); ok {
		width = 64
	}
	width = max(width&^1, 2)
	return &WorldImage{Name: w.Name, Width: width, Height: width / 2, Pix: cw.Equirect(width, width/2)}
}

// slots returns the materials of object o's slots drawing m, its evaluated mesh: the object's, unless its modifiers gave m materials of its own, as a Geometry Nodes modifier's Set Material does.
func (bi *blendImport) slots(o *blend.Object, m *blend.Mesh) []*blend.Material {
	if o.Mesh == nil || len(m.Materials) == 0 || slices.Equal(m.Materials, o.Mesh.Materials) {
		return o.Materials
	}
	return o.SlotMaterials(m.Materials)
}

// displace moves the vertices of m, the object's evaluated mesh, by the displacement of its materials whose method moves them, as Cycles does before it renders, and returns the moved mesh, its corner normals and the positions before the move; m and normals come back unchanged, with no positions, when no material displaces it.
func (bi *blendImport) displace(o *blend.Object, m *blend.Mesh, normals [][3]float32) (*blend.Mesh, [][3]float32, [][3]float32) {
	slots := bi.slots(o, m)
	shaders := make([]*blendshader.Shader, max(1, len(slots)))
	moves := false
	for i, mt := range slots {
		if mt == nil || !mt.Nodes {
			continue
		}
		if sh := bi.shader(mt); sh.Displaces() {
			shaders[i], moves = sh, true
		}
	}
	if !moves {
		return m, normals, nil
	}
	d := blendshader.DisplaceMesh(blendshader.Surface{Name: o.Name, Mesh: m, Normals: normals, World: o.World, Slots: len(shaders), Object: o, Rays: blendRays, Tangents: mikkTangents}, shaders)
	if d == nil {
		return m, normals, nil
	}
	moved := *m
	moved.Positions = d.Positions
	return &moved, d.Normals, m.Positions
}

// keyCornerNormals returns the corner normals of m in the shape of each of its shape keys but the reference key: m's sharp edges, flat faces and custom normals in the key's positions, whatever the key is relative to and its vertex group, as Blender's glTF exporter writes a morph target's NORMAL as the key's normals less the mesh's (observed against ShapeKey.normals_split_get). It is nil for a mesh without such keys, a key that does not fit its vertices, or a displaced mesh, whose keys leave out the material's displacement so their normals would not compare with the displaced mesh's.
func (bi *blendImport) keyCornerNormals(m *blend.Mesh, displaced bool) [][][3]float32 {
	if displaced || len(m.ShapeKeys) < 2 {
		return nil
	}
	out := make([][][3]float32, 0, len(m.ShapeKeys)-1)
	for _, k := range m.ShapeKeys[1:] {
		if len(k.Positions) != len(m.Positions) {
			return nil
		}
		shaped := *m
		shaped.Positions = k.Positions
		out = append(out, bi.cornerNormals(&shaped))
	}
	return out
}

// shapeKeys gives im the mesh's shape keys but the reference key as morph targets, each the offset from the key it is relative to, scaled at each vertex by the key's vertex group if it has one, at its value (0 when muted). Absolute keys are offsets from the reference key at their weights at the mesh's evaluation time. With the keys' corner normals (keyCornerNormals), each target also offsets the normal of each vertex of im, corner corners[i] of vertex i, by the key's corner normal less the mesh's, normals.
func (bi *blendImport) shapeKeys(o *blend.Object, m *blend.Mesh, im *ixMesh, corners []int32, normals [][3]float32, keyNormals [][][3]float32) *ixMorph {
	if len(m.ShapeKeys) < 2 {
		return nil
	}
	morph := &ixMorph{}
	for ki, k := range m.ShapeKeys[1:] {
		rel := m.ShapeKeys[0]
		if k.Relative >= 0 && k.Relative < len(m.ShapeKeys) {
			rel = m.ShapeKeys[k.Relative]
		}
		t := ixTarget{pos: make([][3]float64, len(im.points))}
		mask := keyMask(o, m, k.VertexGroup)
		for i, v := range im.points {
			a, b := k.Positions[v], rel.Positions[v]
			w := 1.0
			if mask != nil {
				w = mask[v]
			}
			t.pos[i] = [3]float64{w * float64(a[0]-b[0]), w * float64(a[1]-b[1]), w * float64(a[2]-b[2])}
		}
		if keyNormals != nil {
			t.nrm = make([][3]float64, len(im.points))
			for i, c := range corners {
				a, b := keyNormals[ki][c], normals[c]
				t.nrm[i] = [3]float64{float64(a[0] - b[0]), float64(a[1] - b[1]), float64(a[2] - b[2])}
			}
		}
		im.targets = append(im.targets, t)
		morph.names = append(morph.names, k.Name)
		w := float64(k.Value)
		if k.Mute {
			w = 0
		}
		morph.weights = append(morph.weights, w)
	}
	if m.AbsoluteKeys {
		morph.weights = m.AbsoluteWeights(m.EvalTime)
	}
	return morph
}

// keyMask is each vertex's weight in o's vertex group name, which scales a shape key's offset there as Blender does (0 outside the group), or nil for no group or one o lacks.
func keyMask(o *blend.Object, m *blend.Mesh, name string) []float64 {
	g := slices.Index(o.VertexGroups, name)
	if name == "" || g < 0 {
		return nil
	}
	out := make([]float64, len(m.Positions))
	for v := range min(len(out), len(m.Weights)) {
		for _, w := range m.Weights[v] {
			if w.Group == g {
				out[v] = float64(w.Weight)
			}
		}
	}
	return out
}

// roundNormal rounds each component of n to four decimals in float32, as numpy's round does in Blender's glTF exporter (ROUNDING_DIGIT).
func roundNormal(n [3]float32) [3]float32 {
	for i, x := range n {
		n[i] = float32(math.RoundToEven(float64(x*10000))) / 10000
	}
	return n
}

// skin binds the mesh to the bones of the armatures its viewport Armature modifiers name, in one skin whose joints are each armature's in the modifiers' order, weighing each vertex as each modifier does (armatureWeights). The inverse bind matrix takes world space to each joint's rest frame. Blender moves the mesh by each modifier in turn, which one skin holds while each vertex is weighed by one modifier at most; a vertex two of them weigh follows the first, and is reported, as is a second modifier naming the same armature, which Blender applies twice over and kiln once.
func (bi *blendImport) skin(o *blend.Object, m *blend.Mesh) *ixSkin {
	sk := o.Skeleton
	if sk == nil {
		return nil
	}
	if o.ParentBone != "" && o.Parent == sk && sk.Armature != nil && bi.joints[sk] != nil {
		// Blender's glTF exporter writes an object parented to a bone under the bone's joint unskinned, Armature modifier or not, observed through its output.
		bi.bd.drop("skin", o.Name, fmt.Sprintf("the object is parented to the bone %q, which Blender's glTF exporter writes unskinned under the bone's joint; its Armature modifier is left out", o.ParentBone))
		return nil
	}
	type part struct {
		sk      *blend.Object
		md      blend.Modifier
		weights [][]ixInfluence
	}
	var parts []part
	modifier := false
	seen := map[*blend.Object]string{}
	for _, md := range o.Modifiers {
		a := md.Objects["object"]
		if md.Kind != "armature" || !md.Viewport || a == nil || a.Armature == nil || bi.joints[a] == nil {
			continue
		}
		modifier = true
		if first, ok := seen[a]; ok {
			bi.bd.drop("skin", o.Name, fmt.Sprintf("the armature modifiers %q and %q both deform the mesh by the armature %q, which Blender applies twice over and one glTF skin once", first, md.Name, a.Name))
			continue
		}
		seen[a] = md.Name
		if ws := bi.armatureWeights(o, m, a, md); ws != nil {
			parts = append(parts, part{sk: a, md: md, weights: ws})
		}
	}
	if !modifier {
		if sk.Armature != nil && bi.joints[sk] != nil {
			// Blender's glTF exporter skins only what an Armature modifier deforms, observed through its output: an object parented to the armature's deform without one is written unskinned under the armature, though Blender's viewport deforms it.
			bi.bd.drop("skin", o.Name, "the object is parented to the armature's deform without an Armature modifier, which Blender's glTF exporter writes unskinned; the mesh follows the armature object in its rest shape")
		}
		return nil
	}
	if len(parts) == 0 {
		return nil
	}
	// As Blender's glTF exporter does, every mesh the armature deforms is written in world space, so they share one skin whose inverse bind matrices are the joints' inverse rest world matrices.
	world := o.World
	out := &ixSkin{name: parts[0].sk.Name, bind: &world, key: parts[0].sk}
	if len(parts) > 1 {
		names := make([]string, len(parts))
		for i, p := range parts {
			names[i] = p.sk.Name
		}
		out.name = strings.Join(names, "+")
		out.key = multiSkin(strings.Join(names, "\x00"))
	}
	out.weights = make([][]ixInfluence, len(m.Positions))
	from := make([]int, len(m.Positions))
	// held is how much of each vertex the skinGroups weigh.
	held := make([]float64, len(m.Positions))
	shared := 0
	for i, p := range parts {
		first := len(out.joints)
		out.joints = append(out.joints, bi.joints[p.sk]...)
		for _, b := range p.sk.Armature.Bones {
			inv, ok := p.sk.World.Mul(b.Rest).Mul(boneAxes).Inverse()
			if !ok {
				inv = polymesh.Identity()
			}
			out.ibm = append(out.ibm, inv)
		}
		out.ibm = append(out.ibm, bi.bboneIBMs(p.sk)...)
		grouped := slices.Contains(m.VertexGroups, bi.skinGroups(p.sk))
		for v, ws := range p.weights {
			if len(ws) == 0 {
				continue
			}
			for _, x := range ws {
				if grouped {
					held[v] += x.weight
				} else {
					held[v] = 1
				}
			}
			if len(out.weights[v]) > 0 {
				if from[v] != i {
					shared++
				}
				continue
			}
			from[v] = i
			for _, x := range ws {
				out.weights[v] = append(out.weights[v], ixInfluence{joint: first + x.joint, weight: x.weight})
			}
		}
	}
	for v, w := range held {
		// What a modifier made between a vertex the skin moves and one it does not is held back by as much as it takes from the latter.
		if w > 0 && w < 1-1e-3 {
			out.weights[v] = append(out.weights[v], ixInfluence{joint: ownNode, weight: 1 - w})
		}
	}
	if shared > 0 {
		bi.bd.drop("skin", o.Name, fmt.Sprintf("%d vertices are weighed by more than one of the armature modifiers, which Blender moves by each in turn and one glTF skin cannot; each follows the first modifier that weighs it", shared))
	}
	return out
}

// multiSkin is the skin key of the meshes several armatures deform, the armatures' names in their modifiers' order.
type multiSkin string

// armatureWeights returns the weights Armature modifier md has moved mesh m by, by the bones of armature object sk: those in sk's skinGroups where m has them, what other modifiers gave it since included, else as it moves m now (weigh). The influences index sk's joints. It returns nil when the modifier weighs no vertex, and reports the modifier's settings a glTF skin cannot hold (preserving volume, its own vertex group, multi-modifier).
func (bi *blendImport) armatureWeights(o *blend.Object, m *blend.Mesh, sk *blend.Object, md blend.Modifier) [][]ixInfluence {
	flag := md.Value.Int("deformflag")
	if flag&armaturePreserveVolume != 0 {
		bi.bd.drop("skin", o.Name, fmt.Sprintf("the armature modifier %q preserves volume, which a glTF skin cannot; the mesh is skinned linearly", md.Name))
	}
	if md.Value.Int("multi") != 0 {
		bi.bd.drop("skin", o.Name, fmt.Sprintf("the armature modifier %q is a multi-modifier, which a glTF skin cannot be; the mesh is skinned from its undeformed positions", md.Name))
	}
	if g := md.Value.String("defgrp_name"); g != "" && slices.Contains(o.VertexGroups, g) {
		bi.bd.drop("skin", o.Name, fmt.Sprintf("the armature modifier %q is limited by the vertex group %q, which a glTF skin cannot be; the whole mesh is skinned", md.Name, g))
	}
	if flag&armatureGroups != 0 && flag&armatureEnvelopes == 0 && m.Weights == nil {
		bi.bd.drop("skin", o.Name, "the armature modifier has no vertex groups to weigh the mesh by; the mesh follows its object")
		return nil
	}
	prefix := bi.skinGroups(sk)
	if !slices.Contains(m.VertexGroups, prefix) || flag&(armatureGroups|armatureEnvelopes) == 0 {
		return bi.weigh(o, m, sk, md)
	}
	joint := make([]int, len(m.VertexGroups))
	for g, name := range m.VertexGroups {
		joint[g] = -1
		if j, ok := strings.CutPrefix(name, prefix); ok && j != "" {
			joint[g], _ = strconv.Atoi(j)
		}
	}
	out := make([][]ixInfluence, len(m.Positions))
	for v := range min(len(out), len(m.Weights)) {
		for _, x := range m.Weights[v] {
			if x.Group >= 0 && x.Group < len(joint) && joint[x.Group] >= 0 && x.Weight > 0 {
				out[v] = append(out[v], ixInfluence{joint: joint[x.Group], weight: float64(x.Weight)})
			}
		}
	}
	return out
}

// weigh weighs each vertex of mesh m by the bones of armature object sk as Armature modifier md does: by the vertex groups of the deforming bones (each times how much the bone's envelope holds the vertex, where the bone multiplies them) when they are on and the vertex is in one, else by the bones' envelopes when those are on, a B-Bone's weight shared between its segment ends (bboneWeights). The influences index sk's joints. It returns nil when the modifier weighs no vertex.
func (bi *blendImport) weigh(o *blend.Object, m *blend.Mesh, sk *blend.Object, md blend.Modifier) [][]ixInfluence {
	flag := md.Value.Int("deformflag")
	groups, envelopes := flag&armatureGroups != 0, flag&armatureEnvelopes != 0
	if !groups && !envelopes || !envelopes && m.Weights == nil {
		return nil
	}
	group := make([]int, len(o.VertexGroups))
	for g, name := range o.VertexGroups {
		group[g] = -1
		for j, b := range sk.Armature.Bones {
			if b.Name == name && b.Deform {
				group[g] = j
				break
			}
		}
	}
	skInv, _ := sk.World.Inverse()
	toArmature := skInv.Mul(o.World)
	out := make([][]ixInfluence, len(m.Positions))
	for v := range m.Positions {
		var p [3]float64
		if envelopes {
			p = toArmature.Point([3]float64{float64(m.Positions[v][0]), float64(m.Positions[v][1]), float64(m.Positions[v][2])})
		}
		if groups && v < len(m.Weights) {
			for _, x := range m.Weights[v] {
				if x.Group < 0 || x.Group >= len(group) || group[x.Group] < 0 || x.Weight <= 0 {
					continue
				}
				j := group[x.Group]
				w := float64(x.Weight)
				if b := sk.Armature.Bones[j]; envelopes && b.Envelope.Multiply {
					w *= b.EnvelopeFalloff(p)
				}
				if w > 0 {
					out[v] = append(out[v], ixInfluence{joint: j, weight: w})
				}
			}
			if slices.ContainsFunc(m.Weights[v], func(x blend.Weight) bool {
				return x.Group >= 0 && x.Group < len(group) && group[x.Group] >= 0 && x.Weight > 0
			}) {
				continue
			}
		}
		if envelopes {
			for j, b := range sk.Armature.Bones {
				if !b.Deform {
					continue
				}
				if w := b.Envelope.Weight * b.EnvelopeFalloff(p); w > 0 {
					out[v] = append(out[v], ixInfluence{joint: j, weight: w})
				}
			}
		}
	}
	if len(bi.bbones[sk]) > 0 {
		for v, ws := range out {
			p := toArmature.Point([3]float64{float64(m.Positions[v][0]), float64(m.Positions[v][1]), float64(m.Positions[v][2])})
			out[v] = bi.bboneWeights(sk, p, ws)
		}
	}
	return out
}

// The armature modifier's deform flags.
const (
	armatureGroups         = 1
	armatureEnvelopes      = 2
	armaturePreserveVolume = 4
)

func clamp32(v float32) float32 { return float32(clamp01(float64(v))) }

// readBeside reads a file a .blend names, such as a font that is not packed, as textures are found: a // path from dir, which may lead above it (BlendDir), else its name in dir.
func readBeside(fsys fs.FS, dir, file string) ([]byte, error) {
	file, linked := blendPath(dir, file)
	data, _, _, err := findFile(fsys, dir, file, linked)
	return data, err
}

// blendPath returns the path of a file as a .blend names it as a path in the file system dir, the .blend's directory, is in, and whether it is a // path, relative to the .blend.
func blendPath(dir, file string) (string, bool) {
	file = strings.ReplaceAll(file, "\\", "/")
	if rel, ok := strings.CutPrefix(file, "//"); ok {
		return path.Join(dir, rel), true
	}
	return file, false
}

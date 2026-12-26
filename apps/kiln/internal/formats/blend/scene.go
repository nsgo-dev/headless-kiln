package blend

import (
	"cmp"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendcurve"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendtext"
)

// Scene is what Read takes from a .blend file: the objects of its active scene with their world transforms, meshes, materials and armatures, and what it could not read.
type Scene struct {
	// Version is the Blender version that wrote the file, such as 502 for 5.2.
	Version int
	// Name is the scene's name.
	Name string
	// Scenes names every scene the file holds, in file order, which is bpy.data.scenes' order and the order Blender's glTF exporter writes them as glTF scenes in; Options.Scene picks the one Read takes out.
	Scenes []string
	// FileName is the .blend's file name as Options.FileName gives it, which Blender names a simulation's disk cache directory after (blendcache_<name without .blend>); empty when not given.
	FileName string
	// Objects lists every object of the scene's collections, each after its parent.
	Objects []*Object
	// FPS is the scene's frame rate; FrameStart and FrameEnd its frame range.
	FPS                  float64
	FrameStart, FrameEnd int
	// Frame is the scene's current frame, the one Blender shows.
	Frame float64
	// Width and Height are the render picture's size times its pixel aspect, which a camera's field of view is fitted to.
	Width, Height float64
	// Camera is the scene's active camera object, nil for none.
	Camera *Object
	// World is the scene's world, nil for none.
	World *World
	// Actions lists every action an object or shape keys of the scene play, actively or in the NLA, each once.
	Actions []*Action
	// ConstraintActions holds the actions Action constraints play, by their data-block, apart from Actions unless an object plays them too.
	ConstraintActions map[*Block]*Action
	// others reads OtherActions.
	others func() []*Action
	// Render says the scene is read as Blender renders it (Options.Render): Modifier.Viewport then says whether a modifier is on in renders, the modifiers and the curve, surface, text and metaball objects take their render levels, steps and resolutions, the Geometry Nodes Is Viewport node is off, and Object.Hidden marks the objects disabled in renders.
	Render bool
	// WorkingSpace is the colour space of the file's colours and of Cycles' shading, Linear Rec.709 unless the file sets another (Blender 5.0 and later).
	WorkingSpace string
	// Warnings names what the file holds that Read left out, each with the object or data it belongs to.
	Warnings []Warning
	// Value views the scene's struct, for its custom properties and what Read does not take out.
	Value Value
	// viewLayer is the view layer a driver's context property reads as the active one, invalid when the scene has none.
	viewLayer Value
	// open is Options.Open, which ReadFile reads through.
	open func(path string) ([]byte, error)
	// material, object and collection read a data-block once, as the reader that made the scene does.
	material   func(v Value) *Material
	object     func(v Value) *Object
	collection func(v Value) *Collection
	font       func(v Value, user string) *blendtext.Font
	builtin    func(user string) *blendtext.Font
}

// OtherActions returns the actions the file holds apart from Actions, in file order, which is bpy.data.actions' order: those a fake user keeps, as a character's move library is kept, and those only Action constraints or other scenes play. What reading them leaves out is reported on the scene. It is nil for a scene Read did not make.
func (s *Scene) OtherActions() []*Action {
	if s.others == nil {
		return nil
	}
	return s.others()
}

// Object returns object data-block v as Read reads it, with its world transform: the same *Object the scene holds when it holds it, read now when it does not, as an object only a Geometry Nodes tree names is. It is nil for a scene Read did not make, or for no data-block.
func (s *Scene) Object(v Value) *Object {
	if s.object == nil || !v.Valid() {
		return nil
	}
	return s.object(v)
}

// Collection returns collection data-block v as Read reads a collection an empty instances: its objects, each with its world transform, and its instance offset. It is nil for a scene Read did not make, or for no data-block.
func (s *Scene) Collection(v Value) *Collection {
	if s.collection == nil || !v.Valid() {
		return nil
	}
	return s.collection(v)
}

// Material returns material data-block v as Read reads it: the same *Material the meshes and objects that use it hold, read now when none does. It is nil for a scene Read did not make, or for no data-block.
func (s *Scene) Material(v Value) *Material {
	if s.material == nil || !v.Valid() {
		return nil
	}
	return s.material(v)
}

// Font returns font data-block v as a text object reads it, packed in the file or from its path, with Go Regular for Blender's built-in font; what it replaces or cannot read is reported against user. It is nil for a scene Read did not make, for no data-block, or for a font that could not be read.
func (s *Scene) Font(v Value, user string) *blendtext.Font {
	if s.font == nil || !v.Valid() {
		return nil
	}
	return s.font(v, user)
}

// BuiltinFont returns Go Regular in place of Blender's built-in font, which text without a font uses, and reports against user that its glyphs and widths differ from Blender's. It is nil for a scene Read did not make.
func (s *Scene) BuiltinFont(user string) *blendtext.Font {
	if s.builtin == nil {
		return nil
	}
	return s.builtin(user)
}

// ReadFile reads a file a path saved in v's .blend names, such as a cache file's, as Options.Open reads it, // standing for the directory of that .blend; it fails when Options.Open was nil.
func (s *Scene) ReadFile(v Value, path string) ([]byte, error) {
	if s.open == nil {
		return nil, fmt.Errorf("%s is not read: files beside the .blend are not open to the import", path)
	}
	return s.open(v.f.mainPath(path))
}

// Warning is one thing Read left out or approximated.
type Warning struct {
	Kind   string
	Target string
	Detail string
}

// Object is one scene object.
type Object struct {
	// Name is the object's name without the OB code; DataName its data's name without its code, such as the mesh's.
	Name     string
	DataName string
	// Type is the object's kind: empty, mesh, curve, surface, text, metaball, light, camera, speaker, light_probe, lattice, armature, grease_pencil, curves, point_cloud or volume.
	Type   string
	Parent *Object
	// ParentBone names the bone of the parent armature a bone-parented object follows.
	ParentBone string
	// Local is the transform relative to the parent, Blender's parent inverse included; World the object's world transform, in Blender's Z-up frame.
	Local, World Mat4
	// Transform is the object's own location, rotation and scale, which Local is ParentInverse times, and what its actions animate; for an object parented to vertices ParentInverse includes the vertices' frame in the parent.
	Transform     Transform
	ParentInverse Mat4
	// Anim is what animates the object: its action and NLA tracks.
	Anim *AnimData
	// DataAnim is what animates the object's data: a curve's, such as its path time (eval_time), which Follow Path reads, a mesh's, such as its vertices' positions (Mesh.Animated), or an armature's.
	DataAnim *AnimData
	// Pose holds an armature object's pose bones' transforms by bone name, the pose its actions animate from.
	Pose map[string]Transform
	// PoseMats, when set, are an armature object's pose bones' matrices (Blender's pose_mat, in the object's space) by bone name, which the modifiers reading its bones take in place of the ones the file saved (PoseMat), as when the scene is evaluated at another frame.
	PoseMats map[string]Mat4
	Mesh     *Mesh
	Armature *Armature
	Camera   *Camera
	Light    *Light
	// Receivers and Blockers are a light's light and shadow linking collections, nil for none.
	Receivers, Blockers *LightLink
	// Speaker and LightProbe are a speaker's or light probe's data.
	Speaker    *Speaker
	LightProbe *LightProbe
	// Volume is a volume object's data.
	Volume *Volume
	// PointCloud is a point cloud's points.
	PointCloud *PointCloud
	// Curves is a Curves object's curves.
	Curves *Curves
	// glyphs are a text object's outlines as laid out, for SplineCurves.
	glyphs []blendcurve.Spline
	// GreasePencil is a Grease Pencil object's layers and drawings.
	GreasePencil *GreasePencil
	// Instance is the collection an empty instances, nil for none.
	Instance *Collection
	// Duplis are the copies of its children a mesh object instances on its vertices or faces; InstancedBy is the object whose copies stand for this one, which Blender then hides where it is, and HideInstancer says the instancing object, or an object emitting particles, is itself hidden in renders.
	Duplis        []Dupli
	InstancedBy   *Object
	HideInstancer bool
	// Hidden says, with Options.Render, that Blender does not render the object: it is disabled in renders, unless its action keys that, or every collection of the scene it is in is, or is in one that is. It keeps its place and data, which its children, the meshes it deforms and the modifiers that read it need, but draws nothing.
	Hidden bool
	// Skeleton is the armature object an Armature modifier, or an armature parent of the old skeletal kind, deforms the object's mesh with.
	Skeleton *Object
	// Modifiers lists the object's modifiers in stack order, the Armature modifier included.
	Modifiers []Modifier
	// Outlines holds the curve objects a curve or text object's data makes its mesh with, by field: its bevel object (bevobj), its taper object (taperobj) and the curve a text follows (textoncurve), those with modifiers only, which may move their control points (SplineModifiers).
	Outlines map[string]*Object
	// text is a text object's text as it was read, along the saved curve it follows, for SplineModifiers to lay out again.
	text *blendtext.Text
	// VertexGroups names the mesh's vertex groups in index order.
	VertexGroups []string
	// Materials holds the material of each slot, the object's own where the slot links to the object, nil for an empty slot.
	Materials []*Material
	// Value views the object's struct, for what Read does not take out.
	Value Value
	// parentVerts are the parent's vertices a vertex parent names, one or three.
	parentVerts []int32
}

// Collection is a collection an empty instances: its objects, each after its parent, placed at the empty's world transform times a move by -Offset times their own world transform.
type Collection struct {
	Name    string
	Offset  [3]float64
	Objects []*Object
	// Hidden says, with Options.Render, that the collection is disabled in renders, so an empty instancing it shows nothing.
	Hidden bool
	// Value views the collection's struct.
	Value Value
}

// MaxFrame is the last frame a Blender scene can have, whose negative is the first: the limits of Scene.frame_current and of an action's frame range.
const MaxFrame = 1048574

// frame returns frame v of the scene, which what names, moved into the frames a Blender scene can have, and reports one it moves.
func (r *reader) frame(what string, v int64) int64 {
	f := min(max(v, -MaxFrame), MaxFrame)
	if f != v {
		r.warn("frame_range", r.sc.Name, "the scene's %s is frame %d, and a Blender scene goes from frame %d to %d; it is read as frame %d", what, v, -MaxFrame, MaxFrame, f)
	}
	return f
}

// Modifier is one modifier of an object.
type Modifier struct {
	Name string
	// Type is the modifier's SDNA struct, such as SubsurfModifierData; Kind the short name kiln reports it by, such as subsurf.
	Type string
	Kind string
	// Viewport and Render say whether the modifier is on in the viewport and in renders, Viewport whether it is on in renders when the scene is read as Blender renders it (Scene.Render); OnSpline that it is set to Apply on Spline, moving a curve's control points rather than its mesh (Object.SplineModifiers).
	Viewport, Render, OnSpline bool
	// Objects holds the objects the modifier names by field, such as a mirror's mirror_ob, with their world transforms; a Particle System modifier's hold the instance_object its particle settings render particles as.
	Objects map[string]*Object
	// Collections holds the objects of each collection the modifier names by field, such as a Boolean's collection, its own first and then its child collections', each once; a Particle System modifier's hold its particle settings' instance_collection.
	Collections map[string][]*Object
	Value       Value
	// Inputs, when the importer sets it, holds the values an action or driver gives the inputs of a Geometry Nodes modifier at a frame, by the identifier of the ID property of its settings the input is saved in (Socket_2) and its element, over the saved ones.
	Inputs map[Channel]float64
	// Scene is the scene the modifier is read in, whose current frame and frame rate a modifier that changes over time, such as Build or Mesh Cache, is evaluated at.
	Scene *Scene
	// Evaluate, when the importer sets it, returns another object's mesh in the shape its shape keys, modifiers and armature give it, without shape keys, as a Geometry Nodes tree that reads that object sees it; nil for the object's own mesh, as when the objects read each other.
	Evaluate func(o *Object) *Mesh
	// Points, when the importer sets it, runs a modifier of another curve object on its control points, as what follows that curve or is as long as it sees them (Object.DeformedCurve); nil for what the modifier does without it: an Array takes the saved points.
	Points PointEval
	// Geometry, when the importer sets it, returns all of another object's geometry with its modifiers, a mesh in the shape Evaluate gives it, as Object Info reads it: what Object.Geometry returns, with the instances, points and curves its Geometry Nodes modifiers make; nil for that alone, as when the objects read each other.
	Geometry func(o *Object) *Mesh
	// Open reads a file the modifier names, such as a mesh cache, by its path as Blender saved it, // standing for the directory of the .blend it is in; nil when Options.Open is.
	Open func(path string) ([]byte, error)
	// Memo, when the importer sets it, holds what modifiers keep from one evaluation of the import to the next, by keys of their own. Keep says that the scene stands at the modifier's frame as it plays, so a modifier that steps from frame to frame keeps its state there for the next frame.
	Memo map[any]any
	Keep bool
	// Warn, when the importer sets it, reports what the modifier reads as Blender does but without its data, such as an image file that cannot be read, which a texture samples as zero.
	Warn func(detail string)
	// Differs reports values of its result that may differ from Blender's.
	Differs func(detail string)
}

// ReadMesh returns the mesh of object c as the modifier reads it, and whether that is as c's shape keys, modifiers and armature make it (Evaluate) rather than, without Evaluate or when the objects read each other, the one its data has; nil when c is nil or has no mesh.
func (md Modifier) ReadMesh(c *Object) (*Mesh, bool) {
	if c == nil || c.Mesh == nil {
		return nil, false
	}
	if md.Evaluate != nil {
		if m := md.Evaluate(c); m != nil {
			return m, true
		}
	}
	return c.Mesh, false
}

// ForRender reports whether the modifier is evaluated as Blender renders it (Scene.Render), at its render levels, steps and resolutions.
func (m Modifier) ForRender() bool { return m.Scene != nil && m.Scene.Render }

// Mesh is a mesh's geometry as Blender keeps it: positions per vertex, faces as runs of corners, and attributes per vertex, edge, face or corner.
type Mesh struct {
	Name      string
	Positions [][3]float32
	// FaceOffsets holds the first corner of each face and, last, the corner count; face f's corners are CornerVerts[FaceOffsets[f]:FaceOffsets[f+1]].
	FaceOffsets []int32
	CornerVerts []int32
	// Edges are the vertex pairs of the edges, nil when the file stores none.
	Edges [][2]int32
	// SharpEdges marks the edges set sharp, and SharpFaces the faces shaded flat; nil when none are.
	SharpEdges []bool
	SharpFaces []bool
	// EdgeCrease and EdgeBevelWeight are each edge's subdivision crease and bevel weight in [0, 1], VertexCrease and VertexBevelWeight each vertex's, and Seams marks the edges that are UV seams; each nil when the mesh has no such attribute.
	EdgeCrease, EdgeBevelWeight     []float32
	VertexCrease, VertexBevelWeight []float32
	Seams                           []bool
	// Attributes holds every generic attribute the mesh stores but its positions and topology, in the file's order, Blender's own (such as sharp_face, the UV maps and .sculpt_face_set) among them.
	Attributes []Attribute
	// MaterialIndex is each face's material slot, nil for all in slot 0.
	MaterialIndex []int32
	// UVs are the UV maps, per corner, the active (rendered) one first.
	UVs []UVMap
	// Colors are the colour attributes, linear RGBA per vertex or per corner, the active render one first.
	Colors []ColorAttribute
	// CustomNormals holds a free custom normal per corner, nil when the mesh has none stored that way; CustomNormalData the custom normals Blender encodes in each corner's fan space, which CornerNormals decodes.
	CustomNormals    [][3]float32
	CustomNormalData [][2]int16
	// AutoSmooth and AutoSmoothAngle are the auto smooth setting of meshes from before Blender 4.1: edges between faces further apart than the angle (radians) are shaded sharp.
	AutoSmooth      bool
	AutoSmoothAngle float64
	// Weights holds each vertex's vertex group weights, nil for a mesh without any.
	Weights [][]Weight
	// VertexGroups names the vertex groups of a mesh from Blender 3.0 or later.
	VertexGroups []string
	// ShapeKeys are the mesh's shape keys, the reference (basis) key first, each a full set of positions.
	ShapeKeys []ShapeKey
	// AbsoluteKeys marks absolute shape keys, which the mesh blends by its evaluation time EvalTime (AbsoluteWeights) rather than by their values.
	AbsoluteKeys bool
	EvalTime     float64
	// KeyAnim is what animates the shape keys' values, or the evaluation time of absolute ones.
	KeyAnim *AnimData
	// Materials are the mesh's own material slots.
	Materials []*Material
	Value     Value
	// version is the Blender version that wrote the mesh, which its normals depend on.
	version int
	// faceStrength is each face's Weighted Normal face strength (-16384 weak, 0 medium, 16384 strong), nil when the mesh stores none.
	faceStrength []int32
	// Instances are the copies a Geometry Nodes modifier places beside the mesh, in the object's space, Points the point cloud it makes and Curves its curves; LeftOut says what else it made that the mesh does not carry, such as the curves of its instances. All are empty for a mesh no such modifier made. A Curves object's modifiers start from a mesh with no elements carrying its curves in Curves.
	Instances []MeshInstance
	Points    *PointCloud
	Curves    *Curves
	LeftOut   []string
}

// MeshInstance is one copy a Geometry Nodes modifier places: Mesh, or Object as the scene evaluates it, at Transform in the modified object's space.
type MeshInstance struct {
	Mesh      *Mesh
	Object    *Object
	Transform Mat4
}

// UVMap is one UV map, per corner, V up as Blender has it.
type UVMap struct {
	Name string
	Data [][2]float32
}

// ColorAttribute is one colour attribute; Corner says it is per corner rather than per vertex.
type ColorAttribute struct {
	Name   string
	Corner bool
	Data   [][4]float32
}

// Attribute is one generic mesh attribute: its name, domain (point, edge, face or corner), type (bool, int8, int16_2d, int32, int32_2d, float, float2, float3, float4x4, byte_color, float_color, quaternion or string) and its values, Components numbers per element of the domain: booleans as 0 or 1, integers as they are, byte colours as linear RGBA as Blender's Python API gives them, quaternions as w, x, y, z and matrices column by column. A string attribute holds no values.
type Attribute struct {
	Name       string
	Domain     string
	Type       string
	Components int
	Values     []float32
}

// Weight is one vertex group's weight on a vertex.
type Weight struct {
	Group  int
	Weight float32
}

// ShapeKey is one shape key: its positions per vertex, its value and the key it is relative to.
type ShapeKey struct {
	Name     string
	Value    float32
	Relative int
	Mute     bool
	// SliderMin and SliderMax bound the value an animation or driver gives the key, as Blender clamps it.
	SliderMin, SliderMax float32
	// VertexGroup, when set, names the vertex group whose weights scale the key's offset at each vertex.
	VertexGroup string
	// Frame and Interp place an absolute key along the evaluation time and say how the shape passes it.
	Frame     float64
	Interp    int
	Positions [][3]float32
}

// Faces is the mesh's face count.
func (m *Mesh) Faces() int { return max(0, len(m.FaceOffsets)-1) }

// Face returns face f's corners' range.
func (m *Mesh) Face(f int) (int, int) { return int(m.FaceOffsets[f]), int(m.FaceOffsets[f+1]) }

// Armature is an armature's bones in rest pose.
type Armature struct {
	Name  string
	Bones []*Bone
	// RestPosition is the armature's Pose Position or Rest Position switch (bpy pose_position, ARM_RESTPOS of bArmature.flag) as the file saved it: in Rest Position Blender poses none of its bones, each at its rest matrix whatever its pose channels, actions and constraints say. Object.RestPositionAt adds what the armature's actions key.
	RestPosition bool
}

// armRestPos is ARM_RESTPOS of bArmature.flag, and the value of pose_position's REST item.
const armRestPos = 1 << 0

// Bone is one bone: its rest transform in armature space (Blender's arm_mat, the bone's Y axis along it from head to tail) and its parent.
type Bone struct {
	Name   string
	Parent *Bone
	Rest   Mat4
	Head   [3]float64
	Tail   [3]float64
	Length float64
	// Deform is false for a bone set not to deform.
	Deform bool
	// NoInheritRotation is a bone whose Inherit Rotation is off, InheritScale how it takes on its parent's scale, and NoLocalLocation a bone whose Local Location is off, which reads its pose location in its parent's axes rather than its own; PoseMatrix poses a bone by them.
	NoInheritRotation bool
	InheritScale      InheritScale
	NoLocalLocation   bool
	// Relative is the bone's relative parenting: an object parented to it follows how the pose moves the bone from its rest, rather than the bone itself.
	Relative bool
	// Connected is a bone whose head stays on its parent's tail, so its pose location and anything constraints do to its location are ignored.
	Connected bool
	// Envelope is the bone's deform envelope, which an armature modifier with bone envelopes on weighs vertices by.
	Envelope Envelope
	// BBone is the bone's B-Bone settings; a bone of fewer than 2 segments is a plain bone.
	BBone BBone
}

// BBone is a bone's B-Bone settings: its number of segments, its own curve (Rest, which its pose adds to), its start and end handles, whether it adds its start handle's Roll Out to its Roll In (InheritEndRoll), whether its Scale In and Out Y scale its handles too (ScaleEasing), and whether it maps vertices along its curve rather than along the straight bone (Curved).
type BBone struct {
	Segments                    int
	Rest                        BBoneShape
	Start, End                  BBoneHandle
	InheritEndRoll, ScaleEasing bool
	Curved                      bool
}

// BBoneHandle is a B-Bone's start or end handle: how it points, the custom handle bone it reads (unused by an Automatic handle, which reads the connected parent or child), and whether the handle bone's X, Y and Z scale multiply the bone's Scale In or Out and its Y scale the ease.
type BBoneHandle struct {
	Type  BBoneHandleType
	Bone  *Bone
	Scale [3]bool
	Ease  bool
}

// BBoneHandleType is how a B-Bone handle points, numbered as Blender stores it.
type BBoneHandleType int

const (
	BBoneAuto BBoneHandleType = iota
	BBoneAbsolute
	BBoneRelative
	BBoneTangent
)

// Envelope is a bone's deform envelope: full weight within the radii about its head and tail (interpolated along it), falling off over Distance beyond them, scaled by Weight; Multiply makes the envelope scale the bone's vertex group weights.
type Envelope struct {
	HeadRadius, TailRadius, Distance, Weight float64
	Multiply                                 bool
}

// Read parses a .blend file and takes out its active scene.
func Read(data []byte) (*Scene, error) {
	return ReadOptions(data, Options{})
}

// Options are what reading a scene needs from outside the .blend file.
type Options struct {
	// Open reads a file the .blend names by its path as Blender saved it, // standing for the .blend's directory, such as a text object's font that is not packed; nil leaves such files unread, and Read reports what goes without them.
	Open func(path string) ([]byte, error)
	// FileName is the .blend's own file name, such as scene.blend, which the file does not record; Scene.FileName carries it to what reads files named after it, such as a simulation's disk cache.
	FileName string
	// Scene names the scene to take out, one of Scene.Scenes; empty takes the active scene.
	Scene string
	// Render reads the scene as Blender renders it rather than as its viewport shows it (Scene.Render).
	Render bool
}

// ReadOptions is Read with options.
func ReadOptions(data []byte, opts Options) (*Scene, error) {
	f, err := Parse(data)
	if err != nil {
		return nil, err
	}
	return f.SceneOptions(opts)
}

type reader struct {
	f       *File
	sc      *Scene
	objects map[*Block]*Object
	meshes  map[*Block]*Mesh
	mats    map[*Block]*Material
	images  map[*Block]*Image
	arms    map[*Block]*Armature
	actions map[*Block]*Action
	played  map[*Action]bool
	cols    map[*Block]*Collection
	// refs holds the objects modifiers name, whose world transforms Scene works out with the scene's.
	refs []*Object
	// skip holds the objects of the glTF_not_exported collection.
	skip map[*Block]bool
	// animated holds the data-blocks whose animation data animData has read, which unreadAnimation leaves alone.
	animated map[*Block]bool
	// instancers holds the empties that instance a collection, resolved once the scene's own objects are read.
	instancers []*Object
	seen       map[string]bool
	open       func(path string) ([]byte, error)
	// moved holds, by field of Object.Outlines, the splines of the curves the object being evaluated again is made with, where their modifiers move them; nil when it is read.
	moved map[string][]blendcurve.Spline
	// fonts caches each font data-block as text objects read it, nil for one that could not be read.
	fonts map[*Block]*blendtext.Font
	// goRegular is Go Regular, parsed once it replaces Blender's built-in font.
	goRegular *blendtext.Font
	// metaballs holds the metaball objects read, polygonized by family once every world transform is known.
	metaballs []*Object
	// libs holds the library files read, by their path as open takes it, nil for one that could not be read; libIDs each library's IDs by name; linking the placeholders being followed, so libraries that link each other in a cycle end.
	libs    map[string]*File
	libIDs  map[*File]map[string]*Block
	linking map[*Block]bool
	// worlds holds the objects world has placed, and done says that the scene is read (placeNew).
	worlds map[*Object]bool
	done   bool
}

func (r *reader) warn(kind, target, format string, args ...any) {
	w := Warning{Kind: kind, Target: target, Detail: fmt.Sprintf(format, args...)}
	key := w.Kind + "\x00" + w.Target + "\x00" + w.Detail
	if r.seen[key] {
		return
	}
	r.seen[key] = true
	r.sc.Warnings = append(r.sc.Warnings, w)
}

// keepGLTF ends each warning about data Read leaves out.
const keepGLTF = "; export glTF from Blender to keep it"

// Scene takes out the file's active scene: the one the file was saved showing, else its first, as Blender's glTF exporter makes it the glTF file's default scene.
func (f *File) Scene() (*Scene, error) { return f.SceneOptions(Options{}) }

// SceneOptions is Scene with options.
func (f *File) SceneOptions(opts Options) (*Scene, error) {
	r := &reader{f: f, sc: &Scene{Version: f.Version, FileName: opts.FileName, Render: opts.Render, open: opts.Open}, objects: map[*Block]*Object{}, meshes: map[*Block]*Mesh{}, mats: map[*Block]*Material{}, images: map[*Block]*Image{}, arms: map[*Block]*Armature{}, actions: map[*Block]*Action{}, played: map[*Action]bool{}, cols: map[*Block]*Collection{}, seen: map[string]bool{}, open: opts.Open, fonts: map[*Block]*blendtext.Font{}, libs: map[string]*File{}, libIDs: map[*File]map[string]*Block{}, linking: map[*Block]bool{}}
	r.sc.material = r.material
	r.sc.object = func(v Value) *Object {
		o := r.object(v.Block())
		r.placeNew(o)
		return o
	}
	r.sc.collection = r.collection
	r.sc.others = r.otherActions
	r.sc.font = func(v Value, user string) *blendtext.Font { return r.font(&Object{Name: user}, v.Block()) }
	r.sc.builtin = r.builtinFont
	r.link(f, "")
	var scene Value
	r.sc.WorkingSpace = "Linear Rec.709"
	for _, b := range f.BlocksByCode("GLOB") {
		g := f.View(b)
		if s := g.Get("curscene"); s.Valid() {
			scene = s
		}
		if ws := g.String("colorspace_scene_linear_name"); ws != "" {
			r.sc.WorkingSpace = ws
		}
	}
	if r.sc.WorkingSpace != "Linear Rec.709" {
		r.warn("color_space", r.sc.WorkingSpace, "the file's working colour space is %s; kiln reads its colours as Linear Rec.709, the space glTF takes them in", r.sc.WorkingSpace)
	}
	scs := f.BlocksByCode(IDCode("SC"))
	for _, b := range scs {
		r.sc.Scenes = append(r.sc.Scenes, f.View(b).IDName())
	}
	if opts.Scene != "" {
		i := slices.Index(r.sc.Scenes, opts.Scene)
		if i < 0 {
			return nil, fmt.Errorf("blend: the file has no scene %q", opts.Scene)
		}
		scene = f.View(scs[i])
	}
	if !scene.Valid() && len(scs) > 0 {
		scene = f.View(scs[0])
	}
	// bpy.data.scenes lists the scenes linked from libraries after the file's own, and Blender's glTF exporter writes them too.
	for _, b := range f.BlocksByCode(placeholderCode) {
		if name := f.View(b).String("name"); strings.HasPrefix(name, "SC") {
			r.warn("linked_library", name[2:], "the scene is linked from a library and is left out%s", keepGLTF)
		}
	}
	var obs []*Block
	if scene.Valid() {
		r.sc.Name, r.sc.Value = scene.IDName(), scene
		r.sc.viewLayer = contextViewLayer(f, scene)
		rd := scene.Sub("r")
		r.sc.FPS = 24
		if fps, base := rd.Float("frs_sec"), rd.Float("frs_sec_base"); fps > 0 && base > 0 {
			r.sc.FPS = fps / base
		}
		r.sc.FrameStart, r.sc.FrameEnd = int(r.frame("start", rd.Int("sfra"))), int(r.frame("end", rd.Int("efra")))
		r.sc.Frame = float64(r.frame("current frame", rd.Int("cfra"))) + rd.Float("subframe")
		r.sc.Width, r.sc.Height = float64(rd.Int("xsch"))*rd.Float("xasp"), float64(rd.Int("ysch"))*rd.Float("yasp")
		if r.sc.Width <= 0 || r.sc.Height <= 0 {
			r.sc.Width, r.sc.Height = 1920, 1080
		}
		obs = r.sceneObjects(scene)
		seenOb := map[*Block]bool{}
		for _, b := range obs {
			seenOb[b] = true
		}
		// A file from before 2.80 keeps its objects in the scene's bases.
		for _, base := range scene.List("base") {
			if b := base.Deref("object"); b != nil && !seenOb[b] {
				seenOb[b] = true
				obs = append(obs, b)
			}
		}
	} else {
		obs = f.BlocksByCode(IDCode("OB"))
	}
	for _, b := range obs {
		r.object(b)
	}
	// Order parents before children, keeping file order otherwise.
	var ordered []*Object
	placed := map[*Object]bool{}
	var place func(o *Object)
	place = func(o *Object) {
		if placed[o] {
			return
		}
		placed[o] = true
		if o.Parent != nil {
			place(o.Parent)
		}
		ordered = append(ordered, o)
	}
	for _, b := range obs {
		place(r.objects[b])
	}
	r.sc.Objects = ordered
	r.focusObjects()
	for _, o := range ordered {
		r.world(o, map[*Object]bool{})
	}
	for _, o := range r.refs {
		r.world(o, map[*Object]bool{})
	}
	r.duplis(ordered)
	// Reading an instanced collection's objects may find more instancers, which the loop takes in turn.
	for i := 0; i < len(r.instancers); i++ {
		r.instance(r.instancers[i])
	}
	r.polygonizeMetaballs()
	r.lightLinks()
	// Read as Blender renders it, what is hidden in renders draws nothing, so there is nothing to report.
	if !r.render() {
		r.renderHidden()
	}
	if scene.Valid() {
		if b := scene.Deref("camera"); b != nil {
			r.sc.Camera = r.objects[b]
		}
		if w := scene.Get("world"); w.Valid() {
			r.sc.World = ReadWorld(w, r.f.Version)
		}
	}
	r.unreadAnimation(scene)
	r.done = true
	return r.sc, nil
}

// otherActions reads every action of the file the scene does not play, in file order.
func (r *reader) otherActions() []*Action {
	var out []*Action
	for _, b := range r.f.BlocksByCode(IDCode("AC")) {
		if a := r.actionData(r.f.View(b)); a != nil && !r.played[a] {
			out = append(out, a)
		}
	}
	return out
}

// Render visibility flags: Object.restrictflag's and Collection.flag's hide_render.
const (
	obHideRender  = 1 << 2
	colHideRender = 1 << 3
)

// renderHidden reports each object of the scene Blender's glTF exporter would leave out with its Renderable Objects option on, which is off by default, so it is exported (io_scene_gltf2/blender/exp/tree.py, VExportTree.node_filter_inheritable_is_kept): an object hidden in renders itself, or one whose every collection is, of the collections that hold it directly, the file's and the scenes' own (bpy.types.Object.users_collection), such as boolean cutters and Rigify's widgets. An object hidden by its collections is reported once, under the first of them.
func (r *reader) renderHidden() {
	hiders := map[*Block][]Value{}
	shown := map[*Block]bool{}
	for _, cb := range r.f.BlocksByCode(IDCode("GR")) {
		col := r.f.View(cb)
		for _, co := range col.List("gobject") {
			if ob := co.Deref("ob"); ob != nil {
				if col.Int("flag")&colHideRender != 0 {
					hiders[ob] = append(hiders[ob], col)
				} else {
					shown[ob] = true
				}
			}
		}
	}
	for _, sb := range r.f.BlocksByCode(IDCode("SC")) {
		for _, co := range r.f.View(sb).Get("master_collection").List("gobject") {
			if ob := co.Deref("ob"); ob != nil {
				shown[ob] = true
			}
		}
	}
	var cols []Value
	hidden := map[*Block][]string{}
	for _, o := range r.sc.Objects {
		if o.InstancedBy != nil {
			// An object its parent instances is not exported where it is; its copies are.
			continue
		}
		b := o.Value.Block()
		if hs := hiders[b]; len(hs) > 0 && !shown[b] {
			if hidden[hs[0].Block()] == nil {
				cols = append(cols, hs[0])
			}
			hidden[hs[0].Block()] = append(hidden[hs[0].Block()], o.Name)
			continue
		}
		if o.Value.Int("restrictflag")&obHideRender != 0 {
			r.warn("render_hidden", o.Name, "the object is hidden in renders and is exported, as Blender's glTF exporter exports it with its Renderable Objects option off, the default; put it in the %s collection to leave it out", notExported)
		}
	}
	for _, c := range cols {
		r.warn("render_hidden", c.IDName(), "the collection is hidden in renders, and the objects only it and other collections hidden in renders hold are exported, as Blender's glTF exporter exports them with its Renderable Objects option off, the default: %s; put them in the %s collection to leave them out", nameList(hidden[c.Block()], 8), notExported)
	}
}

// nameList joins up to n names with commas, saying how many more there are.
func nameList(names []string, n int) string {
	if len(names) <= n {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(names[:n], ", "), len(names)-n)
}

// notExported names the collection whose objects Blender's glTF exporter leaves out wherever they are.
const notExported = "glTF_not_exported"

// unlinked reports whether object block b is the placeholder of an object linked from a library that was not followed, as linked reports, warning the first time.
func (r *reader) unlinked(b *Block) bool {
	if b.Code != placeholderCode {
		return false
	}
	name := r.f.View(b).String("name")
	r.warn("linked_library", name[min(2, len(name)):], "the object is linked from a library that is not read and is left out%s", keepGLTF)
	return true
}

// sceneObjects lists the objects of scene's collections, as Blender's glTF exporter takes them by default: hidden, disabled and excluded ones included, but none of the collection named glTF_not_exported, which are reported. With Options.Render it marks Hidden the objects no collection of the scene shows in renders (renderShown).
func (r *reader) sceneObjects(scene Value) []*Block {
	var obs []*Block
	for _, b := range collectionObjects(scene.Get("master_collection")) {
		if !r.unlinked(b) && !r.notExported(b) {
			obs = append(obs, b)
		}
	}
	if r.render() {
		shown := renderShown(scene.Get("master_collection"))
		for _, b := range obs {
			if !shown[b] {
				r.object(b).Hidden = true
			}
		}
	}
	return obs
}

// render reports whether the scene is read as Blender renders it (Options.Render).
func (r *reader) render() bool { return r.sc != nil && r.sc.Render }

// keysHideRender reports whether an action or NLA strip of d keys hide_render.
func keysHideRender(d *AnimData) bool {
	for _, s := range d.Actions() {
		for _, sl := range s.Action.Slots {
			if slices.ContainsFunc(sl.Curves, func(c *FCurve) bool { return c.Path == "hide_render" }) {
				return true
			}
		}
	}
	return false
}

// renderShown returns the objects of collection col and its child collections that a path of collections none of which is disabled in renders reaches, the objects Blender's render depsgraph holds.
func renderShown(col Value) map[*Block]bool {
	shown, seen := map[*Block]bool{}, map[*Block]bool{}
	var walk func(col Value)
	walk = func(col Value) {
		if !col.Valid() || seen[col.Block()] || col.Int("flag")&colHideRender != 0 {
			return
		}
		seen[col.Block()] = true
		for _, co := range col.List("gobject") {
			if b := co.Deref("ob"); b != nil {
				shown[b] = true
			}
		}
		for _, cc := range col.List("children") {
			walk(cc.Get("collection"))
		}
	}
	walk(col)
	return shown
}

// notExported reports whether object block b is in the glTF_not_exported collection, warning the first time.
func (r *reader) notExported(b *Block) bool {
	if r.skip == nil {
		r.skip = map[*Block]bool{}
		for _, cb := range r.f.BlocksByCode(IDCode("GR")) {
			if col := r.f.View(cb); col.IDName() == notExported {
				for _, co := range col.List("gobject") {
					if ob := co.Deref("ob"); ob != nil {
						r.skip[ob] = true
					}
				}
			}
		}
	}
	if r.skip[b] {
		r.warn("not_exported", r.f.View(b).IDName(), "the object is in the %s collection and left out, as Blender's glTF exporter leaves it out", notExported)
		return true
	}
	return false
}

// CollectionObjects lists the blocks of the objects of collection col and its child collections, each once, in file order.
func CollectionObjects(col Value) []*Block {
	return collectionObjects(col)
}

// collectionObjects lists the objects of collection col and its child collections, each once, in file order.
func collectionObjects(col Value) []*Block {
	var obs []*Block
	seenOb := map[*Block]bool{}
	seenCol := map[*Block]bool{}
	var walk func(col Value)
	walk = func(col Value) {
		if !col.Valid() || seenCol[col.Block()] {
			return
		}
		seenCol[col.Block()] = true
		for _, co := range col.List("gobject") {
			if b := co.Deref("ob"); b != nil && !seenOb[b] {
				seenOb[b] = true
				obs = append(obs, b)
			}
		}
		for _, cc := range col.List("children") {
			walk(cc.Get("collection"))
		}
	}
	walk(col)
	return obs
}

// instance reads the collection empty o instances, each collection once however many empties instance it.
func (r *reader) instance(o *Object) {
	o.Instance = r.collection(o.Value.Get("instance_collection", "dup_group"))
}

// collection reads collection col with its objects, once.
func (r *reader) collection(col Value) *Collection {
	if c := r.cols[col.Block()]; c != nil {
		return c
	}
	c := &Collection{Name: col.IDName(), Value: col, Hidden: r.render() && col.Int("flag")&colHideRender != 0}
	if off := col.Floats("instance_offset", "dupli_ofs"); len(off) == 3 {
		c.Offset = [3]float64{off[0], off[1], off[2]}
	}
	r.cols[col.Block()] = c
	var obs []*Block
	for _, b := range collectionObjects(col) {
		if !r.unlinked(b) && !r.notExported(b) {
			obs = append(obs, b)
		}
	}
	members := map[*Object]bool{}
	for _, b := range obs {
		members[r.object(b)] = true
	}
	// Order parents in the collection before their children, keeping file order otherwise.
	placed := map[*Object]bool{}
	var place func(io *Object)
	place = func(io *Object) {
		if placed[io] {
			return
		}
		placed[io] = true
		if members[io.Parent] {
			place(io.Parent)
		}
		c.Objects = append(c.Objects, io)
	}
	for _, b := range obs {
		io := r.objects[b]
		place(io)
		r.placeNew(io)
	}
	return c
}

// objectTypes names Blender's object types by their number.
var objectTypes = map[int64]string{0: "empty", 1: "mesh", 2: "curve", 3: "surface", 4: "text", 5: "metaball", 10: "light", 11: "camera", 12: "speaker", 13: "light_probe", 22: "lattice", 25: "armature", 26: "grease_pencil", 27: "curves", 28: "point_cloud", 29: "volume", 30: "grease_pencil"}

func (r *reader) object(b *Block) *Object {
	if o := r.objects[b]; o != nil {
		return o
	}
	defer r.within(b)()
	v := r.f.View(b)
	o := &Object{Name: v.IDName(), Value: v, Local: Identity(), World: Identity()}
	r.objects[b] = o
	if v.Sub("id").Ptr("lib") != 0 {
		r.warn("linked_library", o.Name, "the object is linked from another file and is left out%s", keepGLTF)
	}
	t, ok := objectTypes[v.Int("type")]
	if !ok {
		t = fmt.Sprintf("type_%d", v.Int("type"))
	}
	o.Type = t
	data := v.Get("data")
	o.DataName = data.IDName()
	if p := v.Deref("parent"); p != nil && r.f.View(p).Valid() {
		o.Parent = r.object(p)
	}
	r.local(o, v)
	o.Anim = r.animData(v)
	// An object whose action keys its render visibility is drawn, its clip hiding it at the frames it is hidden.
	o.Hidden = r.render() && v.Int("restrictflag")&obHideRender != 0 && !keysHideRender(o.Anim)
	if (o.Type == "curve" || o.Type == "mesh" || o.Type == "armature") && data.Valid() {
		o.DataAnim = r.animData(data)
	}
	r.constraintActions(v.List("constraints"))
	if pose := v.Get("pose"); pose.Valid() {
		for _, pc := range pose.List("chanbase") {
			r.constraintActions(pc.List("constraints"))
		}
	}
	for _, md := range v.List("modifiers") {
		o.Modifiers = append(o.Modifiers, r.modifier(md))
	}
	if o.Parent != nil && o.Parent.Type == "lattice" && v.Int("partype")&15 == parSkel {
		o.Modifiers = append([]Modifier{r.latticeParentModifier(o.Parent)}, o.Modifiers...)
	}
	for _, g := range v.List("defbase") {
		o.VertexGroups = append(o.VertexGroups, g.String("name"))
	}
	if (o.Type == "curve" || o.Type == "text") && data.Valid() {
		r.readOutlines(o, data)
	}
	if read := objectReaders[o.Type]; read != nil {
		read(r, o, data)
	} else {
		r.warn("object_type", o.Name, "a %s object is not imported%s", strings.ReplaceAll(o.Type, "_", " "), keepGLTF)
	}
	for _, md := range o.Modifiers {
		if md.Kind == "armature" && (md.Viewport || md.Render) {
			if sk := md.Value.Deref("object"); sk != nil {
				o.Skeleton = r.object(sk)
			}
		}
	}
	if o.Skeleton == nil && o.Parent != nil && o.Parent.Type == "armature" && v.Int("partype")&15 == parSkel {
		o.Skeleton = o.Parent
	}
	return o
}

// objectReaders read each object type's data into its Object, by Object.Type: a mesh's geometry and material slots, an armature's bones; curve.go, text.go and meta.go add the types they turn into meshes. An object type without an entry is reported once, named, and imported as an empty node; a follow-up that converts another type to a mesh adds an entry that sets Object.Mesh.
var objectReaders = map[string]func(r *reader, o *Object, data Value){
	"mesh": func(r *reader, o *Object, data Value) {
		if !data.Valid() {
			return
		}
		o.Mesh = r.mesh(data)
		if len(o.Mesh.VertexGroups) > 0 {
			o.VertexGroups = o.Mesh.VertexGroups
		}
		o.Materials = r.slots(o.Value, o.Mesh.Materials)
	},
	"camera": func(r *reader, o *Object, data Value) {
		if data.Valid() {
			o.Camera = r.camera(data)
		}
	},
	"light": func(r *reader, o *Object, data Value) {
		if data.Valid() {
			o.Light = r.light(data)
		}
	},
	"armature": func(r *reader, o *Object, data Value) {
		if data.Valid() {
			o.Armature = r.armature(data)
		}
		o.Pose = map[string]Transform{}
		for _, pc := range o.Value.Get("pose").List("chanbase") {
			o.Pose[pc.String("name")] = readTransform(pc)
		}
	},
	"empty": func(r *reader, o *Object, data Value) {
		// OB_DUPLICOLLECTION: the empty instances its collection.
		if o.Value.Ptr("instance_collection", "dup_group") != 0 && o.Value.Int("transflag")&0x100 != 0 {
			r.instancers = append(r.instancers, o)
		}
	},
}

const (
	parObject = 0
	parSkel   = 4
	parVert1  = 5
	parVert3  = 6
	parBone   = 7
)

// local sets o.Local from the object's location, rotation (in its rotation mode, with the delta transforms) and scale, after its parent inverse.
func (r *reader) local(o *Object, v Value) {
	o.Transform = readTransform(v)
	o.Local = o.Transform.Matrix()
	o.ParentInverse = Identity()
	if o.Parent != nil {
		o.ParentInverse = mat4From(v.Floats("parentinv"))
		o.Local = o.ParentInverse.Mul(o.Local)
		switch pt := v.Int("partype") & 15; pt {
		case parObject:
			// A curve with Path Animation on (Curve.use_path, bit 3 of its flag) moves its children along its path by its evaluation time, which package blendconstraint places them by (Stacks.FollowPaths).
		case parSkel:
			// A lattice parent deforms the object through the modifier it adds (latticeParentModifier).
		case parBone:
			o.ParentBone = v.String("parsubstr")
		case parVert1, parVert3:
			o.parentVerts = []int32{int32(v.Int("par1"))}
			if pt == parVert3 {
				o.parentVerts = append(o.parentVerts, int32(v.Int("par2")), int32(v.Int("par3")))
			}
			r.beforeModifiers(o.Parent, "objects parented to its vertices are placed on its mesh")
		default:
			r.warn("parent", o.Name, "parent type %d is read as an object parent", pt)
		}
	}
}

// placeNew sets o.World as world does. Once the scene is read it leaves the world transform of an object that has one, and those of o's parents, as they are, since the importer may have moved them to where they are at another frame.
func (r *reader) placeNew(o *Object) {
	if !r.done {
		r.world(o, map[*Object]bool{})
		return
	}
	if r.worlds[o] {
		return
	}
	parents := map[*Object]Mat4{}
	for p := o.Parent; p != nil && r.worlds[p]; p = p.Parent {
		if _, ok := parents[p]; ok {
			break
		}
		parents[p] = p.World
	}
	r.world(o, map[*Object]bool{})
	for p, w := range parents {
		p.World = w
	}
}

// world sets o.World: the parent's world transform (for a bone parent, the bone's at its tail) times o.Local.
func (r *reader) world(o *Object, busy map[*Object]bool) Mat4 {
	if r.worlds == nil {
		r.worlds = map[*Object]bool{}
	}
	r.worlds[o] = true
	if o.Parent == nil || busy[o] {
		o.World = o.Local
		return o.World
	}
	busy[o] = true
	pw := r.world(o.Parent, busy)
	if o.parentVerts != nil {
		vp, ok := vertexParent(o.Parent, o.parentVerts)
		inv, invertible := pw.Inverse()
		switch {
		case !ok:
			r.warn("parent", o.Name, "the parent vertices %v are not in %s's mesh; the object follows the parent object", o.parentVerts, o.Parent.Name)
		case !invertible:
			r.warn("parent", o.Name, "the parent %s's transform has no inverse; the object follows the parent object instead of its vertices", o.Parent.Name)
		default:
			// The vertices' frame relative to the parent joins the parent inverse, so Local stays relative to the parent.
			rel := inv.Mul(vp)
			o.ParentInverse = rel.Mul(o.ParentInverse)
			o.Local = rel.Mul(o.Local)
		}
		o.parentVerts = nil
	}
	if o.ParentBone != "" && o.Parent.Armature != nil {
		found := false
		for _, b := range o.Parent.Armature.Bones {
			if b.Name != o.ParentBone {
				continue
			}
			found = true
			if b.Relative {
				// In rest pose the bone has not moved, so a relatively parented object follows the armature alone.
				break
			}
			bm := b.Rest
			bm[12] += bm[4] * b.Length
			bm[13] += bm[5] * b.Length
			bm[14] += bm[6] * b.Length
			pw = pw.Mul(bm)
			break
		}
		if !found {
			r.warn("parent", o.Name, "the parent bone %s is not in %s; the object follows the armature", o.ParentBone, o.Parent.Name)
		}
	}
	o.World = pw.Mul(o.Local)
	return o.World
}

// slots resolves each material slot: the object's material where the slot links to the object, none where it holds none there, the mesh's otherwise and where the object's material is not in the file.
func (r *reader) slots(ob Value, meshMats []*Material) []*Material {
	obMats := r.f.Pointers(ob.Deref("mat"))
	n := min(int(ob.Int("totcol")), len(obMats))
	bits := ob.Deref("matbits")
	out := make([]*Material, max(n, len(meshMats)))
	for i := range out {
		if i < len(meshMats) {
			out[i] = meshMats[i]
		}
		if bits != nil && i < len(bits.Data) && bits.Data[i] != 0 && i < len(obMats) {
			if obMats[i] == 0 {
				out[i] = nil
			} else if b := r.f.ResolveID(obMats[i]); b != nil {
				out[i] = r.material(r.f.View(b))
			}
		}
	}
	return out
}

// SlotMaterials resolves the object's material slots for its data's materials mats, as modifiers that change those leave them: the object's material where the slot links to the object, as Materials holds it, and mats' otherwise.
func (o *Object) SlotMaterials(mats []*Material) []*Material {
	bits := o.Value.Deref("matbits")
	out := make([]*Material, max(len(o.Materials), len(mats)))
	for i := range out {
		if i < len(mats) {
			out[i] = mats[i]
		}
		if bits != nil && i < len(bits.Data) && bits.Data[i] != 0 && i < len(o.Materials) {
			out[i] = o.Materials[i]
		}
	}
	return out
}

// LatticeParentModifier is the name of the modifier an object parented to a lattice with the Lattice parent type gets ahead of its own, as Blender deforms such an object: a Lattice modifier on the parent at full strength, with no settings of its own (an invalid Value).
const LatticeParentModifier = "Lattice parent"

// FromLatticeParent reports whether m is the modifier a lattice parent adds (LatticeParentModifier) rather than one of the object's own.
func (m Modifier) FromLatticeParent() bool {
	return m.Name == LatticeParentModifier && !m.Value.Valid()
}

func (r *reader) latticeParentModifier(lat *Object) Modifier {
	return Modifier{Name: LatticeParentModifier, Type: "LatticeModifierData", Kind: "lattice", Viewport: true, Render: true, Scene: r.sc, Objects: map[string]*Object{"object": lat}}
}

func (r *reader) modifier(md Value) Modifier {
	head := md.Sub("modifier")
	if !head.Valid() {
		head = md
	}
	mode := head.Int("mode")
	m := Modifier{Name: head.String("name"), Type: md.Type(), Viewport: mode&1 != 0, Render: mode&2 != 0, OnSpline: mode&modifierOnSpline != 0, Value: md}
	if r.render() {
		m.Viewport = m.Render
	}
	m.Kind = strings.ToLower(strings.TrimSuffix(m.Type, "ModifierData"))
	m.Scene = r.sc
	if open, f := r.open, md.f; open != nil {
		m.Open = func(p string) ([]byte, error) { return open(f.mainPath(p)) }
	}
	if st := r.f.SDNA.Lookup(m.Type); st != nil {
		for _, fd := range st.Fields {
			if fd.Type == "Collection" && fd.Pointer && fd.Dims == nil {
				col := r.f.ResolveID(r.f.ptr(md.data[fd.Offset:]))
				if col == nil || !r.f.View(col).Valid() {
					continue
				}
				if m.Collections == nil {
					m.Collections = map[string][]*Object{}
				}
				obs := []*Object{}
				for _, b := range collectionObjects(r.f.View(col)) {
					o := r.object(b)
					obs = append(obs, o)
					r.refs = append(r.refs, o)
				}
				m.Collections[fd.Name] = obs
				continue
			}
			if fd.Type != "Object" || !fd.Pointer {
				continue
			}
			// An array of objects, such as a UV Project modifier's projectors, is keyed by element: projectors[0], projectors[1] and so on.
			for i := range fd.Count() {
				name := fd.Name
				if fd.Dims != nil {
					name = fmt.Sprintf("%s[%d]", fd.Name, i)
				}
				b := r.f.ResolveID(r.f.ptr(md.data[fd.Offset+i*fd.Elem:]))
				if b == nil || !r.f.View(b).Valid() {
					continue
				}
				if m.Objects == nil {
					m.Objects = map[string]*Object{}
				}
				m.Objects[name] = r.object(b)
				r.refs = append(r.refs, m.Objects[name])
			}
		}
	}
	if m.Type == "ParticleSystemModifierData" {
		r.particleRefs(&m, md.Get("psys").Get("part"))
	}
	return m
}

// particleRefs adds to Particle System modifier m the object and collection its particle settings part render particles as, which part names rather than the modifier, under the settings' field names instance_object and instance_collection.
func (r *reader) particleRefs(m *Modifier, part Value) {
	if !part.Valid() {
		return
	}
	if b := part.Deref("instance_object", "dup_ob"); b != nil && r.f.View(b).Valid() {
		if m.Objects == nil {
			m.Objects = map[string]*Object{}
		}
		m.Objects["instance_object"] = r.object(b)
		r.refs = append(r.refs, m.Objects["instance_object"])
	}
	if col := part.Get("instance_collection", "dup_group"); col.Valid() {
		if m.Collections == nil {
			m.Collections = map[string][]*Object{}
		}
		obs := []*Object{}
		for _, b := range collectionObjects(col) {
			o := r.object(b)
			obs = append(obs, o)
			r.refs = append(r.refs, o)
		}
		m.Collections["instance_collection"] = obs
	}
}

func (r *reader) armature(v Value) *Armature {
	if a := r.arms[v.Block()]; a != nil {
		return a
	}
	defer r.within(v.Block())()
	a := &Armature{Name: v.IDName(), RestPosition: v.Int("flag")&armRestPos != 0}
	r.arms[v.Block()] = a
	byBlock := map[*Block]*Bone{}
	var handles []func()
	var walk func(list []Value, parent *Bone)
	walk = func(list []Value, parent *Bone) {
		for _, bv := range list {
			if byBlock[bv.Block()] != nil {
				r.warn("armature", a.Name, "the bone %s is listed twice, as only a damaged file does, and is read once", bv.String("name"))
				continue
			}
			flag := bv.Int("flag")
			b := &Bone{Name: bv.String("name"), Parent: parent, Rest: mat4From(bv.Floats("arm_mat")), Length: bv.Float("length"), Deform: flag&(1<<12) == 0, Relative: flag&(1<<23) != 0, Connected: flag&(1<<4) != 0, NoInheritRotation: flag&(1<<9) != 0, InheritScale: InheritScale(bv.Int("inherit_scale_mode")), NoLocalLocation: flag&(1<<22) != 0}
			h, t := bv.Floats("arm_head"), bv.Floats("arm_tail")
			b.Head = [3]float64{at(h, 0), at(h, 1), at(h, 2)}
			b.Tail = [3]float64{at(t, 0), at(t, 1), at(t, 2)}
			b.Envelope = Envelope{HeadRadius: bv.Float("rad_head"), TailRadius: bv.Float("rad_tail"), Distance: bv.Float("dist"), Weight: bv.Float("weight"), Multiply: flag&(1<<11) != 0}
			b.BBone = readBBoneSettings(bv)
			byBlock[bv.Block()] = b
			handles = append(handles, func() {
				b.BBone.Start.Bone, b.BBone.End.Bone = byBlock[bv.Deref("bbone_prev")], byBlock[bv.Deref("bbone_next")]
			})
			a.Bones = append(a.Bones, b)
			walk(bv.List("childbase"), b)
		}
	}
	walk(v.List("bonebase"), nil)
	for _, h := range handles {
		h()
	}
	return a
}

// readBBoneSettings reads a Bone struct's B-Bone settings, its custom handle bones aside.
func readBBoneSettings(bv Value) BBone {
	handle := func(kind, flag string) BBoneHandle {
		f := bv.Int(flag)
		return BBoneHandle{Type: BBoneHandleType(bv.Int(kind)), Scale: [3]bool{f&1 != 0, f&2 != 0, f&4 != 0}, Ease: f&8 != 0}
	}
	flag := bv.Int("bbone_flag")
	rest := BBoneShape{Ease: [2]float64{1, 1}, ScaleIn: [3]float64{1, 1, 1}, ScaleOut: [3]float64{1, 1, 1}}
	return BBone{
		Segments:       int(bv.Int("segments")),
		Rest:           readBBone(bv, rest),
		Start:          handle("bbone_prev_type", "bbone_prev_flag"),
		End:            handle("bbone_next_type", "bbone_next_flag"),
		InheritEndRoll: flag&1 != 0,
		ScaleEasing:    flag&2 != 0,
		Curved:         bv.Int("bbone_mapping_mode") == 1,
	}
}

// boneIndex returns the index of the bone named name, -1 if there is none.
func (a *Armature) boneIndex(name string) int {
	return slices.IndexFunc(a.Bones, func(b *Bone) bool { return b.Name == name })
}

// Staging holds what a scene sets up around its objects for a render: its picture, colour management, unit and sound settings.
type Staging struct {
	// ResolutionX and ResolutionY are the render picture's size in pixels, the resolution percentage applied; PixelAspectX and PixelAspectY its pixels' aspect.
	ResolutionX, ResolutionY   int
	PixelAspectX, PixelAspectY float64
	// ViewTransform, Look, Exposure (stops) and Gamma are the colour management's view; Display its display device; Curves says it applies RGB curves and WhiteBalance that it balances white.
	ViewTransform, Look string
	Exposure, Gamma     float64
	Display             string
	Curves              bool
	WhiteBalance        bool
	// UnitScale is metres per Blender unit.
	UnitScale float64
	// DistanceModel is how the scene's speakers fade with distance: none, inverse, inverse_clamped, linear, linear_clamped, exponent or exponent_clamped.
	DistanceModel string
	// MistPass says a view layer renders the mist pass, which is where the world's mist settings show.
	MistPass bool
	// MotionBlur says the scene renders with motion blur, its shutter open for Shutter frames; Freestyle that a view layer it renders draws Freestyle lines.
	MotionBlur bool
	Shutter    float64
	Freestyle  bool
	// Compositor names the compositor node group the scene's renders go through, empty when it composites nothing or is off; Strips counts the strips of its video sequencer, which make its renders in place of the 3D scene when it has any and is on.
	Compositor string
	Strips     int
}

// Mist is a world's mist pass settings: where it starts and how deep it reaches, in Blender units, its falloff (quadratic, linear or inverse_quadratic) and its minimum intensity.
type Mist struct {
	Start, Depth float64
	Falloff      string
	Intensity    float64
}

// Speaker is a speaker object's sound and how it plays: its volume and pitch, the distances it fades between, its attenuation and its cone in degrees.
type Speaker struct {
	Name  string
	Muted bool
	// Sound is the sound the speaker plays, nil for none.
	Sound                          *Sound
	Volume, Pitch                  float64
	VolumeMin, VolumeMax           float64
	DistanceReference              float64
	DistanceMax                    float64
	Attenuation                    float64
	ConeAngleOuter, ConeAngleInner float64
	ConeVolumeOuter                float64
}

// Sound is a sound data-block: the file it names, // standing for the .blend's directory, and its bytes when they are packed into the .blend.
type Sound struct {
	Name   string
	Path   string
	Packed []byte
}

// LightProbe is a light probe object's probe: a sphere (a reflection cubemap), plane (a planar reflection) or volume (an irradiance grid); a sphere's influence is an ellipsoid or, with Box, a box Distance across from its centre, fading over Falloff of it, and it captures between ClipStart and ClipEnd; a volume's grid spans its object's unit cube with Resolution probes along X, Y and Z.
type LightProbe struct {
	Name               string
	Type               string
	Box                bool
	Distance, Falloff  float64
	ClipStart, ClipEnd float64
	Intensity          float64
	Resolution         [3]int
	// Parallax says a sphere's parallax volume is set apart from its influence.
	Parallax bool
}

// LightLink is the collection a light's receivers or blockers are linked by: each object of it, and of its child collections, included or excluded.
type LightLink struct {
	Collection string
	Include    map[*Object]bool
}

// Affects reports whether the link lets the light reach (or, for blockers, be blocked by) object o: an excluded object never; when any object is included, only the included ones; otherwise every object.
func (l *LightLink) Affects(o *Object) bool {
	if l == nil {
		return true
	}
	inc, ok := l.Include[o]
	if ok {
		return inc
	}
	for _, v := range l.Include {
		if v {
			return false
		}
	}
	return true
}

var distanceModels = []string{"none", "inverse", "inverse_clamped", "linear", "linear_clamped", "exponent", "exponent_clamped"}

var mistFalloffs = []string{"quadratic", "linear", "inverse_quadratic"}

var probeTypes = map[int64]string{0: "sphere", 1: "plane", 2: "volume"}

// The bits of colour management view settings this reader takes (ColorManagedViewSettings.flag), of a view layer's passes (passflag) and of a speaker's flag.
const (
	viewCurves       = 1 << 0
	viewWhiteBalance = 1 << 2
	passMist         = 1 << 14
	speakerMuted     = 1 << 1
)

// The render settings bits this reader takes, found by toggling each bpy property and comparing the saved files' bytes rather than from Blender's source: motion blur and Freestyle in RenderData.mode, the compositor and the video sequencer in its scemode, and a view layer's own render and Freestyle switches in ViewLayer.flag.
const (
	renderMotionBlur = 1 << 14
	renderFreestyle  = 1 << 25
	renderCompositor = 1 << 6
	renderSequencer  = 1 << 0
	layerRenders     = 1 << 0
	layerFreestyle   = 1 << 2
)

// passThrough are the compositor nodes that leave a render as it is when nothing else is in their node group: they read it, write it out or only arrange the others.
var passThrough = map[string]bool{"CompositorNodeRLayers": true, "NodeGroupOutput": true, "CompositorNodeComposite": true, "CompositorNodeViewer": true, "NodeFrame": true, "NodeReroute": true}

// Staging returns what the scene sets up around its objects, with Blender's defaults for a file without a scene.
func (s *Scene) Staging() Staging {
	st := Staging{ResolutionX: 1920, ResolutionY: 1080, PixelAspectX: 1, PixelAspectY: 1, ViewTransform: "Standard", Look: "None", Gamma: 1, Display: "sRGB", UnitScale: 1, DistanceModel: "inverse_clamped"}
	v := s.Value
	if !v.Valid() {
		return st
	}
	rd := v.Sub("r")
	if x, y := rd.Int("xsch"), rd.Int("ysch"); x > 0 && y > 0 {
		pct := rd.Int("size")
		if pct <= 0 {
			pct = 100
		}
		st.ResolutionX, st.ResolutionY = int(x*pct/100), int(y*pct/100)
	}
	if x, y := rd.Float("xasp"), rd.Float("yasp"); x > 0 && y > 0 {
		st.PixelAspectX, st.PixelAspectY = x, y
	}
	if vs := v.Sub("view_settings"); vs.Valid() {
		st.ViewTransform, st.Look = vs.String("view_transform"), vs.String("look")
		st.Exposure, st.Gamma = vs.Float("exposure"), vs.Float("gamma")
		st.Curves, st.WhiteBalance = vs.Int("flag")&viewCurves != 0, vs.Int("flag")&viewWhiteBalance != 0
	}
	if d := v.Sub("display_settings").String("display_device"); d != "" {
		st.Display = d
	}
	if u := v.Sub("unit").Float("scale_length"); u > 0 {
		st.UnitScale = u
	}
	if m := v.Sub("audio").Int("distance_model"); m >= 0 && int(m) < len(distanceModels) {
		st.DistanceModel = distanceModels[m]
	}
	for _, vl := range v.List("view_layers") {
		if vl.Int("passflag")&passMist != 0 {
			st.MistPass = true
		}
		if rd.Int("mode")&renderFreestyle != 0 && vl.Int("flag")&(layerRenders|layerFreestyle) == layerRenders|layerFreestyle {
			st.Freestyle = true
		}
	}
	if rd.Int("mode")&renderMotionBlur != 0 {
		st.MotionBlur, st.Shutter = true, rd.Float("blurfac")
	}
	if rd.Int("scemode")&renderCompositor != 0 {
		// Blender 5.0 composites through a node group of its own; earlier files keep their tree in the scene and switch it on with use_nodes.
		tree := v.Get("compositing_node_group")
		if !v.Has("compositing_node_group") && v.Int("use_nodes") != 0 {
			tree = v.Get("nodetree")
		}
		for _, n := range tree.List("nodes") {
			if !passThrough[n.String("idname")] {
				st.Compositor = tree.IDName()
				if st.Compositor == "" {
					st.Compositor = "Compositing"
				}
				break
			}
		}
	}
	if rd.Int("scemode")&renderSequencer != 0 {
		st.Strips = len(v.Get("ed").List("seqbase"))
	}
	return st
}

// The bits of an object's Cycles visibility (Object.restrictflag) and of a view layer's collection settings (LayerCollection.flag) this reader takes, found by toggling each bpy property (Object.visible_camera and the like, is_holdout, is_shadow_catcher; LayerCollection.holdout and indirect_only) and comparing the saved files' bytes rather than from Blender's source.
const (
	obHideCamera        = 1 << 3
	obHideDiffuse       = 1 << 4
	obHideGlossy        = 1 << 5
	obHideTransmission  = 1 << 6
	obHideVolumeScatter = 1 << 7
	obHideShadow        = 1 << 8
	obHoldout           = 1 << 9
	obShadowCatcher     = 1 << 10
	layerExclude        = 1 << 4
	layerHoldout        = 1 << 5
	layerIndirectOnly   = 1 << 6
)

// RayVisibility is how an object shows in Cycles' renders: whether camera, diffuse, glossy, transmission, volume scatter and shadow rays see it, and whether it is a holdout, cut out of the picture, or a shadow catcher, which keeps only the shadows on it.
type RayVisibility struct {
	Camera, Diffuse, Glossy, Transmission, VolumeScatter, Shadow bool
	Holdout, ShadowCatcher                                       bool
}

// RayVisibility returns how the object's own settings show it in Cycles' renders; Scene.LayerCollections gives the holdouts its collections add.
func (o *Object) RayVisibility() RayVisibility {
	f := o.Value.Int("restrictflag")
	return RayVisibility{
		Camera: f&obHideCamera == 0, Diffuse: f&obHideDiffuse == 0, Glossy: f&obHideGlossy == 0,
		Transmission: f&obHideTransmission == 0, VolumeScatter: f&obHideVolumeScatter == 0, Shadow: f&obHideShadow == 0,
		Holdout: f&obHoldout != 0, ShadowCatcher: f&obShadowCatcher != 0,
	}
}

// LayerCollections returns what the scene's active view layer sets on its collections for renders: the objects that collections set to Holdout hold directly, which Cycles cuts out of the picture as it does a holdout object (as rendering a child collection of a holdout one shows, it does not cut out theirs), the names of the collections set to Indirect Only, and those of the ones listed twice, such as within themselves, as only a damaged file does, which are read once. Collections the view layer excludes are skipped.
func (s *Scene) LayerCollections() (holdout map[*Object]bool, indirect, repeated []string) {
	seen := map[*Block]bool{}
	var walk func(lcs []Value)
	walk = func(lcs []Value) {
		for _, lc := range lcs {
			flag := lc.Int("flag")
			if seen[lc.Block()] {
				repeated = append(repeated, lc.Get("collection").IDName())
				continue
			}
			seen[lc.Block()] = true
			if flag&layerExclude != 0 {
				continue
			}
			col := lc.Get("collection")
			if flag&layerHoldout != 0 && s.object != nil {
				for _, co := range col.List("gobject") {
					if o := s.Object(co.Get("ob")); o != nil {
						if holdout == nil {
							holdout = map[*Object]bool{}
						}
						holdout[o] = true
					}
				}
			}
			if flag&layerIndirectOnly != 0 {
				indirect = append(indirect, col.IDName())
			}
			walk(lc.List("layer_collections"))
		}
	}
	if s.viewLayer.Valid() {
		walk(s.viewLayer.List("layer_collections"))
	}
	return holdout, indirect, repeated
}

// contextViewLayer is the view layer Blender makes active when it loads f: the one the first window showing scene shows, or, in a file saved without windows, scene's first, whether or not it renders.
func contextViewLayer(f *File, scene Value) Value {
	layers := scene.List("view_layers")
	if len(layers) == 0 {
		return Value{}
	}
	for _, b := range f.BlocksByCode(IDCode("WM")) {
		for _, w := range f.View(b).List("windows") {
			if w.Deref("scene") != scene.Block() {
				continue
			}
			name := w.String("view_layer_name")
			for _, l := range layers {
				if l.String("name") == name {
					return l
				}
			}
		}
	}
	return layers[0]
}

// Mist returns the world's mist pass settings.
func (w *World) Mist() Mist {
	m := Mist{Start: w.Value.Float("miststa"), Depth: w.Value.Float("mistdist"), Intensity: w.Value.Float("misi"), Falloff: "quadratic"}
	if t := w.Value.Int("mistype"); t >= 0 && int(t) < len(mistFalloffs) {
		m.Falloff = mistFalloffs[t]
	}
	return m
}

func init() {
	objectReaders["speaker"] = func(r *reader, o *Object, data Value) {
		if data.Valid() {
			o.Speaker = r.speaker(data)
		}
	}
	objectReaders["light_probe"] = func(r *reader, o *Object, data Value) {
		if data.Valid() {
			o.LightProbe = readLightProbe(data)
		}
	}
	objectReaders["volume"] = func(r *reader, o *Object, data Value) {
		if !data.Valid() {
			return
		}
		o.Volume = &Volume{Name: data.IDName(), File: data.f.mainPath(data.String("filepath")), Packed: packedData(data, -1), Sequence: data.Int("is_sequence") != 0, FrameStart: int(data.Int("frame_start")), FrameDuration: int(data.Int("frame_duration")), FrameOffset: int(data.Int("frame_offset")), SequenceMode: sequenceModes[data.Int("sequence_mode")], Value: data}
		for _, p := range r.f.Pointers(data.Deref("mat")) {
			var mat *Material
			if b := r.f.ResolveID(p); b != nil {
				mat = r.material(r.f.View(b))
			}
			o.Volume.Materials = append(o.Volume.Materials, mat)
		}
		o.Volume.Materials = upTo(o.Volume.Materials, int(data.Int("totcol")))
		o.Materials = r.slots(o.Value, o.Volume.Materials)
	}
}

// Volume is a volume object's data: the OpenVDB file its grids are read from, by its path as Blender saved it (// standing for the .blend's directory), the file's bytes when it is packed in the .blend, and its material slots. Read does not read the grids. A volume that reads a numbered sequence of files reads one of them at each frame (FileAt).
type Volume struct {
	Name     string
	File     string
	Packed   []byte
	Sequence bool
	// FrameStart is the scene frame the sequence starts at, FrameDuration how many of its files it plays and FrameOffset how many it skips; SequenceMode is what it shows before and after them: clip (nothing), extend (the first or last), repeat or ping_pong.
	FrameStart, FrameDuration, FrameOffset int
	SequenceMode                           string
	Materials                              []*Material
	Value                                  Value
}

// The volume sequence modes, by their DNA values (Volume.sequence_mode).
var sequenceModes = map[int64]string{0: "clip", 1: "extend", 2: "repeat", 3: "ping_pong"}

// FileAt returns the path of the file the volume reads at scene frame f, false when it shows none. A volume that is not a sequence, or plays no frames of one, reads File. A sequence plays its files from FrameStart for FrameDuration frames, the n-th frame of it the file numbered n + FrameOffset: File with the last run of digits in its name replaced by that number, padded with zeros to as many digits. Before and after them, clip shows nothing, extend holds the first or last file, repeat plays them again and ping_pong back and forth, as Blender 5.2 reads a sequence's files (observed through its Python API's VolumeGrids.frame).
func (v *Volume) FileAt(f int) (string, bool) {
	n := v.FrameDuration
	if !v.Sequence || n <= 0 {
		return v.File, true
	}
	i := f - v.FrameStart
	switch v.SequenceMode {
	case "extend":
		i = min(max(i, 0), n-1)
	case "repeat":
		i = ((i % n) + n) % n
	case "ping_pong":
		if n > 1 {
			p := 2 * (n - 1)
			i = ((i % p) + p) % p
			if i >= n {
				i = p - i
			}
		} else {
			i = 0
		}
	default:
		if i < 0 || i >= n {
			return "", false
		}
	}
	dir, name := path.Split(v.File)
	end := strings.LastIndexFunc(name, unicode.IsDigit) + 1
	if end == 0 {
		return v.File, true
	}
	start := strings.LastIndexFunc(name[:end], func(r rune) bool { return !unicode.IsDigit(r) }) + 1
	return dir + name[:start] + fmt.Sprintf("%0*d", end-start, i+1+v.FrameOffset) + name[end:], true
}

func (r *reader) speaker(v Value) *Speaker {
	sp := &Speaker{
		Name: v.IDName(), Muted: v.Int("flag")&speakerMuted != 0,
		Volume: v.Float("volume"), Pitch: v.Float("pitch"), VolumeMin: v.Float("volume_min"), VolumeMax: v.Float("volume_max"),
		DistanceReference: v.Float("distance_reference"), DistanceMax: v.Float("distance_max"), Attenuation: v.Float("attenuation"),
		ConeAngleOuter: v.Float("cone_angle_outer"), ConeAngleInner: v.Float("cone_angle_inner"), ConeVolumeOuter: v.Float("cone_volume_outer"),
	}
	if sv := v.Get("sound"); sv.Valid() {
		// A sound of a library is named by a path relative to the library.
		snd := &Sound{Name: sv.IDName(), Path: sv.f.mainPath(sv.String("filepath", "name"))}
		if pf := sv.Get("packedfile"); pf.Valid() {
			if d := pf.Deref("data"); d != nil {
				n := min(len(d.Data), max(0, int(pf.Int("size"))))
				snd.Packed = d.Data[:n]
			}
		}
		sp.Sound = snd
	}
	return sp
}

func readLightProbe(v Value) *LightProbe {
	p := &LightProbe{
		Name: v.IDName(), Type: probeTypes[v.Int("type")], Box: v.Int("attenuation_type") == 1,
		Distance: v.Float("distinf"), Falloff: v.Float("falloff"), ClipStart: v.Float("clipsta"), ClipEnd: v.Float("clipend"), Intensity: v.Float("intensity"),
		Resolution: [3]int{int(v.Int("grid_resolution_x")), int(v.Int("grid_resolution_y")), int(v.Int("grid_resolution_z"))},
		// LIGHTPROBE_FLAG_CUSTOM_PARALLAX
		Parallax: v.Int("flag")&1 != 0,
	}
	if p.Type == "" {
		p.Type = "sphere"
	}
	return p
}

// focusObjects reads the object each camera of the scene focuses on, whose world transform Scene works out with the modifiers' objects.
func (r *reader) focusObjects() {
	for _, o := range r.sc.Objects {
		if c := o.Camera; c != nil && c.DOF != nil && c.DOF.focus != nil && r.f.View(c.DOF.focus).Valid() {
			c.DOF.FocusObject = r.object(c.DOF.focus)
			r.refs = append(r.refs, c.DOF.FocusObject)
		}
	}
}

// lightLinks reads each light object's receiver and blocker collections once every object of the scene is read: an object of a collection that is not in the scene is left out.
func (r *reader) lightLinks() {
	for _, o := range r.sc.Objects {
		if o.Light == nil {
			continue
		}
		ll := o.Value.Get("light_linking")
		if !ll.Valid() {
			continue
		}
		o.Receivers = r.lightLink(ll.Get("receiver_collection"))
		o.Blockers = r.lightLink(ll.Get("blocker_collection"))
	}
}

// lightLink reads a light linking collection: its objects with their own link states, and those of its child collections with the child's, each object once, the first state found.
func (r *reader) lightLink(col Value) *LightLink {
	if !col.Valid() {
		return nil
	}
	l := &LightLink{Collection: col.IDName(), Include: map[*Object]bool{}}
	add := func(b *Block, include bool) {
		if o := r.objects[b]; o != nil {
			if _, ok := l.Include[o]; !ok {
				l.Include[o] = include
			}
		}
	}
	for _, co := range col.List("gobject") {
		if b := co.Deref("ob"); b != nil {
			add(b, co.Sub("light_linking").Int("link_state") == 0)
		}
	}
	for _, cc := range col.List("children") {
		include := cc.Sub("light_linking").Int("link_state") == 0
		for _, b := range collectionObjects(cc.Get("collection")) {
			add(b, include)
		}
	}
	return l
}

// unreadAnimation reports the animation kiln does not read: actions, NLA tracks and drivers on the data of the scene's objects (a mesh's or armature's own properties), on their materials and material node trees, and on the scene's world. Data-blocks whose animation data animData read, such as objects, shape keys, curves, Grease Pencil data, cameras, lights and materials, are left alone; the importer reports what of theirs it leaves out.
func (r *reader) unreadAnimation(scene Value) {
	seen := map[*Block]bool{}
	check := func(v Value, what, name string) {
		if !v.Valid() || seen[v.Block()] {
			return
		}
		seen[v.Block()] = true
		if r.animated[v.Block()] {
			return
		}
		adt := v.Get("adt")
		if !adt.Valid() {
			return
		}
		var kinds []string
		if adt.Deref("action") != nil {
			kinds = append(kinds, "an action")
		}
		if len(adt.List("nla_tracks")) > 0 {
			kinds = append(kinds, "NLA tracks")
		}
		if len(adt.List("drivers")) > 0 {
			kinds = append(kinds, "drivers")
		}
		if len(kinds) > 0 {
			r.warn("animation", name, "the %s %s has %s, which kiln does not import; it keeps its saved values", what, name, strings.Join(kinds, " and "))
		}
	}
	material := func(v Value) {
		check(v, "material", v.IDName())
		check(v.Get("nodetree"), "node tree of material", v.IDName())
	}
	// Blocks in file order, so the reports come out the same every time.
	byPtr := func(bs []*Block) []*Block {
		slices.SortFunc(bs, func(a, b *Block) int { return cmp.Compare(a.OldPtr, b.OldPtr) })
		return bs
	}
	for _, b := range byPtr(slices.Collect(maps.Keys(r.objects))) {
		ov := r.f.View(b)
		if d := ov.Deref("data"); d != nil {
			dv := r.f.View(d)
			check(dv, r.objects[b].Type+" data", dv.IDName())
		}
		for _, mb := range r.f.Pointers(ov.Deref("mat")) {
			if m := r.f.ResolveID(mb); m != nil {
				material(r.f.View(m))
			}
		}
	}
	for _, b := range byPtr(slices.Collect(maps.Keys(r.mats))) {
		material(r.f.View(b))
	}
	if scene.Valid() {
		w := scene.Get("world")
		check(w, "world", w.IDName())
		check(w.Get("nodetree"), "node tree of world", w.IDName())
	}
}

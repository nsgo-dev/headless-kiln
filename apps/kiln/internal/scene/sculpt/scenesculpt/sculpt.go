package scenesculpt

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenemotif"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneplume"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texsample"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"go.yaml.in/yaml/v3"
)

// SculptVersion is the only *.sculpt.yaml format version kiln reads.
const SculptVersion = 1

// SculptMinResolution and SculptMaxResolution bound a sculpt's resolution, the voxels along the longest side of its sampled box.
const (
	SculptMinResolution = 12
	SculptMaxResolution = 1024
)

// SculptMaxSampledTriangles is the most triangles Polygonize extracts. The triangles budget decimates only after extraction, so the peak memory of kiln sculpt follows the sampled triangles, about 1 GB per million: 6.2 million sampled triangles at resolution 512 peaked at 5.6 GB. A sphere filling its box samples about 7.3 million at resolution 1024.
const SculptMaxSampledTriangles = 8_000_000

// SculptDoc describes a declarative SDF / Metaball smooth-blend organic sculpt, the kiln-only *.sculpt.yaml format documented in docs/public/en/authoring.md.
type SculptDoc struct {
	Version int    `yaml:"version"`
	Name    string `yaml:"name"`
	// Params are named numbers any number of the file may use in an expression, each a number or an expression over the seed and earlier params; ParseSculpt leaves them holding the values the document was built with.
	Params map[string]float64 `yaml:"params"`
	// Seed keys the rand, randint and jitter calls of the file's expressions; kiln sculpt -seed replaces it.
	Seed int64 `yaml:"seed"`
	// Palette is a .hex palette file, relative to this file, holding every colour the file may write; kiln check, kiln sculpt and pkg/kiln builds enforce it (LintPalette).
	Palette            string           `yaml:"palette"`
	Resolution         int              `yaml:"resolution"` // voxel resolution along longest axis (default 48, SculptMinResolution..SculptMaxResolution)
	Triangles          int              `yaml:"triangles"`  // optional QEM decimation target for the extracted mesh; 0 keeps every triangle
	Smoothness         float64          `yaml:"smoothness"` // default polynomial smooth-blend radius k (metres)
	Mirror             string           `yaml:"mirror"`     // optional "", "x", "y", or "z"
	Color              string           `yaml:"color"`      // optional hex #rrggbb base color
	Roughness          *float64         `yaml:"roughness"`  // optional 0..1
	Metallic           *float64         `yaml:"metallic"`   // optional 0..1
	Surface            string           `yaml:"surface"`    // optional named surface (scenelook.Names) of the document's own material, with the keys a material has for it
	SurfaceScale       *float64         `yaml:"surfaceScale"`
	SurfaceRelief      *float64         `yaml:"surfaceRelief"`
	Variation          *float64         `yaml:"variation"`
	Coats              []SculptCoat     `yaml:"coats"`
	Fur                *SculptFur       `yaml:"fur"`                // optional fur over the fused solid, except where it wears a material that looks bare, such as an eye's (sculpt_surface.go)
	AORadius           *float64         `yaml:"aoRadius"`           // optional > 0 (metres); nil uses auto radius from sculpt span and voxel
	AOStrength         *float64         `yaml:"aoStrength"`         // optional 0..1 (glTF occlusionTexture strength); nil uses 1
	AODarken           *float64         `yaml:"aoDarken"`           // optional 0..1; darkens BaseColor in occluded crevices when baking AO
	CurvatureRoughness *float64         `yaml:"curvatureRoughness"` // optional -1..1; shifts Roughness by SDF curvature when baking ORM (positive: smoother convex edges, rougher crevices)
	Materials          []SculptMaterial `yaml:"materials"`          // optional named materials primitives refer to, in list order
	SkinBlend          *float64         `yaml:"skinBlend"`          // optional weight blend radius (metres) independent of each primitive's k; nil uses max(smoothness, 2 voxels)
	ColorBlend         *float64         `yaml:"colorBlend"`         // optional colour and material blend radius (metres) every primitive uses instead of its k; nil keeps each primitive's k
	Bones              []SculptBone     `yaml:"bones"`              // optional skeleton, parents before children
	Groups             []SculptGroup    `yaml:"groups"`             // optional blend groups primitives join with their group key, at most SculptMaxGroups
	// Frames are optional local coordinate systems, parents first, at most SculptMaxFrames (sculpt_frame.go); a primitive, group or bone binds one with its frame key and is written in its coordinates.
	Frames []SculptFrame `yaml:"frames"`
	// Poses maps a pose name to the frames it changes, each entry replacing the pos or rot it sets.
	Poses      map[string]map[string]SculptFramePose `yaml:"poses"`
	Primitives []SculptPrimitive                     `yaml:"primitives"`
	// Animal is a whole animal, which ParseSculpt lays out into primitives after those of the file (sceneanimal).
	Animal *SculptAnimal `yaml:"animal"`
	// Profiles are named radius, width and twist curves with a section and edge that a tube written with from takes with its profile key, replacing the built-in profile of the same name (sculpt_tube_profile.go).
	Profiles []SculptTubeProfile `yaml:"profiles"`
	// Detail moves the whole sculpt's folded surface by noise, cellular patterns or stripes evaluated in sculpt space (sculpt_detail.go).
	Detail []SculptDetail `yaml:"detail"`
	// Deform warps the whole sculpt's domain by twist, bend, taper or wave (sculpt_deform.go).
	Deform []SculptDeform `yaml:"deform"`
	// Shapes are named shape keys, each a change to frames and primitives that kiln sculpt writes as a morph target of the mesh (sculpt_shape.go).
	Shapes []SculptShape `yaml:"shapes"`
	// Pose names the entry of Poses CompileSculpt applies ("" for none), set by kiln sculpt -pose rather than by the file.
	Pose string `yaml:"-"`
	// shapeFrames are the frame changes of the shape this document is a copy for, applied over Pose, and shapePath that shape's field path; both empty outside CompileSculptShapes.
	ShapeFrames map[string]SculptFramePose `json:"-" yaml:"-" xml:"-"`
	ShapePath   string                     `json:"-" yaml:"-" xml:"-"`
	// CoverPlans are, by primitive, how the covers of the sculpt a shape changes laid their plates, set with ShapeFrames so that the shape's copy lays the same ones.
	CoverPlans map[int][]CoverPlan `json:"-" yaml:"-" xml:"-"`
	// draft enables fast draft compilation (set by CompileSculptDraftCtx on a shallow copy).
	Draft bool `json:"-" yaml:"-" xml:"-"`
}

// SculptAnimal is a whole animal standing on the ground at the origin and looking along +z: its kind, its height at the withers in metres, the kind's own when nil, and the names of the parts to leave out.
type SculptAnimal struct {
	Kind    string   `yaml:"kind"`
	Height  *float64 `yaml:"height"`
	Without []string `yaml:"without"`
}

// Written is how many of doc's primitives its file writes, which stand before those of its animal.
func (doc *SculptDoc) Written() int {
	n := len(doc.Primitives)
	for n > 0 && doc.Primitives[n-1].OfAnimal {
		n--
	}
	return n
}

// SculptMaxGroups is the most blend groups a sculpt declares.
const SculptMaxGroups = 256

// SculptGroup is one blend group of a SculptDoc: its members fold in file order into a field of their own, each with its own op and k, and that field then enters the document's fold once, at the position of the group's first member, combined by Op over K. Blend groups do not nest. Frame is the frame of the members that set none.
type SculptGroup struct {
	Name       string   `yaml:"name"`
	Op         string   `yaml:"op"`         // union (default), subtract, intersect
	K          *float64 `yaml:"k"`          // blend radius (metres) of the whole group into the sculpt; nil uses doc Smoothness
	ColorBlend *float64 `yaml:"colorBlend"` // colour and material blend radius (metres) of the group into the sculpt; nil uses doc ColorBlend, then K
	Frame      string   `yaml:"frame"`      // optional frame of the members that set no frame of their own
	// Surface is fused (the default), folding the group into the sculpt's one surface, or separate, polygonizing it as its own shells (sculpt_shell.go), which Shells makes one of the whole group ("group", the default) or one of each member ("member"), sampled at Resolution (the document's when nil) and smoothed by Smooth Taubin iterations (0 when nil). Blend gives each shell the fillet the fused group makes with the sculpt over K, so it meets the main solid without a crease.
	Surface    string `yaml:"surface"`
	Shells     string `yaml:"shells"`
	Resolution *int   `yaml:"resolution"`
	Smooth     *int   `yaml:"smooth"`
	Blend      bool   `yaml:"blend"`
	// Detail moves the group's whole surface by noise or stripes evaluated in sculpt space (sculpt_detail.go).
	Detail []SculptDetail `yaml:"detail"`
	// Deform warps the group's domain before it joins the sculpt (sculpt_deform.go).
	Deform []SculptDeform `yaml:"deform"`
	// Fur is the fur of the group's surface, or false for none, in place of the document's; a member whose material has fur of its own wears that.
	Fur *SculptFur `yaml:"fur"`
	// Hand is set on the group kiln makes for a hand (scenehand): the fillet in metres it joins an arm of its own colour with, 0 to end at the wrist whatever the arm is.
	Hand *float64 `yaml:"-"`
	// Foot is set beside Hand on the group kiln makes for an animal's foot (sceneleg), which the document's fur covers as it does the leg.
	Foot bool `yaml:"-"`
}

// SculptBone is one bone of a SculptDoc's skeleton: a joint at Head, pointing at Tail, under the bone Parent names (a root when empty), both in the coordinates of Frame when set. Orient "bone" turns the joint's rest axes to the bone (see boneRestRotation); the default, "world", leaves them on the sculpt's axes.
type SculptBone struct {
	Name   string     `yaml:"name"`
	Parent string     `yaml:"parent"`
	Head   [3]float64 `yaml:"head"`
	Tail   [3]float64 `yaml:"tail"`
	Frame  string     `yaml:"frame"`
	Orient string     `yaml:"orient"`
	// Mirror adds the bone's reflection across the document's mirror plane, named by swapping the bone's side marker (scenecore3.MirrorBoneName) and parented to its parent's reflection where the parent has one. The reflections of mirrored primitives bound to the bone follow it.
	Mirror bool `yaml:"mirror"`
	// Along names a tube that Count bones of equal length run along, in place of Head and Tail: each but the first is the child of the one before, they are named Name with their number, from 1, before its side marker, and the tube follows them unless it names bones itself.
	Along string `yaml:"along"`
	Count int    `yaml:"count"`
}

// SculptMaterial is one named material of a SculptDoc; a key it leaves out falls back to the document's color, roughness, metallic, aoDarken or curvatureRoughness.
type SculptMaterial struct {
	Name               string   `yaml:"name"`
	Color              string   `yaml:"color"`              // optional hex #rrggbb
	Roughness          *float64 `yaml:"roughness"`          // optional 0..1
	Metallic           *float64 `yaml:"metallic"`           // optional 0..1
	AODarken           *float64 `yaml:"aoDarken"`           // optional 0..1
	CurvatureRoughness *float64 `yaml:"curvatureRoughness"` // optional -1..1
	// Surface names what the material is made of, such as cracked-stone or bark (scenelook.Names): colour, roughness and relief drawn from one pattern into the baked maps, with the values of the keys above that the material leaves out. SurfaceScale and SurfaceRelief multiply the size kiln picks for the pattern and its depth, Variation is how far the tint strays from one primitive to the next, 0 to 1, and Coats lie over it in order (sculpt_surface.go).
	Surface       string       `yaml:"surface"`
	SurfaceScale  *float64     `yaml:"surfaceScale"`
	SurfaceRelief *float64     `yaml:"surfaceRelief"`
	Variation     *float64     `yaml:"variation"`
	Coats         []SculptCoat `yaml:"coats"`
	// Fur is the fur that grows where the material is worn, or false for none; without it the document's fur does, unless the material looks bare.
	Fur *SculptFur `yaml:"fur"`
	// Alpha is the material's opacity from 0 to 1; below 1 the material blends over what is behind it. DoubleSided draws back faces too, for open-looking thin parts seen from inside such as a skirt's lining. Unlit draws the base colour plus emissive without lighting, for eye highlights and flat anime fills. Emissive is the sRGB colour the surface gives off, times EmissiveStrength (1 when nil). Clearcoat, Sheen and Subsurface are a material file's keys of the same names. The pinned NSGo Game writes each of these to the .glb. Toon, outline, rim and anisotropy settings remain on the scene.
	Alpha            *float64 `yaml:"alpha"`
	DoubleSided      bool     `yaml:"doubleSided"`
	Unlit            bool     `yaml:"unlit"`
	Emissive         string   `yaml:"emissive"`
	EmissiveStrength *float64 `yaml:"emissiveStrength"`
	// Transmission is the share of the light that goes through the material, 1 for glass; IOR is its index of refraction, and ColorDepth how far light goes through it before it has the color, in metres, by default as far as it goes through the parts made of it (glassvolume).
	Transmission       *float64          `yaml:"transmission"`
	IOR                *float64          `yaml:"ior"`
	ColorDepth         *float64          `yaml:"colorDepth"`
	Clearcoat          *float64          `yaml:"clearcoat"`          // optional 0..1
	ClearcoatRoughness *float64          `yaml:"clearcoatRoughness"` // optional 0..1
	Sheen              *SculptSheen      `yaml:"sheen"`
	Subsurface         *SculptSubsurface `yaml:"subsurface"`
	// Gradient runs the material's colour, its light or both over everything that wears it, and Glow lights that from a lamp inside it, added to Emissive (sculpt_tube_ramp.go). Both are written in the sculpt's own coordinates, before any deform.
	Gradient *SculptGradient `yaml:"gradient"`
	Glow     *SculptGlow     `yaml:"glow"`
}

// SculptSheen is a material's sheen, the soft grazing-angle glow of cloth, felt and feathers: Color (sRGB #rrggbb, white when empty) times Strength (1 when nil), at Roughness (resource.DefaultSheenRoughness when nil).
type SculptSheen struct {
	Color     string   `yaml:"color"`
	Strength  *float64 `yaml:"strength"`
	Roughness *float64 `yaml:"roughness"`
}

// SculptSubsurface is a material's subsurface scattering, for skin, wax and leaves: Amount of the diffuse light comes back tinted by Color (sRGB #rrggbb, white when empty), through a thin surface when Radius is 0 and around a solid's lit side above 0.
type SculptSubsurface struct {
	Amount float64 `yaml:"amount"`
	Color  string  `yaml:"color"`
	Radius float64 `yaml:"radius"`
}

// SculptPrimitive is one signed-distance primitive combined into a SculptDoc.
type SculptPrimitive struct {
	// Name is an optional identifier, unique among the primitives and made of A-Z, a-z, 0-9, _, . and -, that diagnostics and the -json reports print after the primitive's path, "primitives[i](name)", so a finding can be traced back to the part it is about; copy j of a repeated primitive is "name#j".
	Name       string     `yaml:"name"`
	Shape      string     `yaml:"shape"`      // sphere, ellipsoid, capsule, box, torus, tube, panel, band, beard, eye, garment or hand
	Op         string     `yaml:"op"`         // union (default), subtract, intersect, paint
	K          *float64   `yaml:"k"`          // smooth blend radius (metres); nil uses doc Smoothness
	ColorBlend *float64   `yaml:"colorBlend"` // colour and material blend radius (metres); nil uses doc ColorBlend, then K
	Pos        [3]float64 `yaml:"pos"`        // center for sphere/ellipsoid/box/torus
	Radius     float64    `yaml:"-"`          // sphere/capsule/torus major radius, a tube's constant radius; ParseSculpt sets it from the file's radius when that is a number
	// RadiusIn is the file's radius, a number or, on a tube written with from, [t, value] keys.
	RadiusIn   SculptCurve `yaml:"radius"`
	RadiusB    float64     `yaml:"radiusB"`    // optional end radius for tapered capsule (0 uses Radius)
	TubeRadius float64     `yaml:"tubeRadius"` // torus minor radius
	Radii      [3]float64  `yaml:"radii"`      // ellipsoid half-axes
	Size       [3]float64  `yaml:"size"`       // box full dimensions
	Round      float64     `yaml:"round"`      // optional box rounding bevel radius
	A          [3]float64  `yaml:"a"`          // capsule start point
	B          [3]float64  `yaml:"b"`          // capsule end point
	Mirror     *bool       `yaml:"mirror"`     // override doc mirror for this primitive
	Material   string      `yaml:"material"`   // optional name from SculptDoc.Materials; "" uses the document's material
	Color      string      `yaml:"color"`      // optional hex #rrggbb overriding the material colour for this primitive only
	Bone       string      `yaml:"bone"`       // optional bone from SculptDoc.Bones the primitive's surface follows
	MirrorBone string      `yaml:"mirrorBone"` // optional bone the mirrored reflection follows instead of Bone
	Group      string      `yaml:"group"`      // optional name from SculptDoc.Groups the primitive folds into; its k and op then blend it within the group
	Frame      string      `yaml:"frame"`      // optional name from SculptDoc.Frames whose coordinates the primitive is written in; "" uses its group's frame, then sculpt space
	// Sharp keeps the primitive's creases and corners crisp: the mesher places the vertices of the cells within 1.5 voxels of its own surface on its creases and corners (dual contouring) and splits the normals along creases sharper than 30 degrees. It does not change k, so a crisp join needs k 0 on the primitive. A paint refuses it.
	Sharp bool `yaml:"sharp"`
	// SharpWith names primitives folded before this one, in the same group or both outside groups, that it joins with a hard, crisp seam: its k fades to 0 where the solid it joins is one of theirs, and the mesher creases the cells near both surfaces, while its other joins keep its k and its own edges stay as they are unless Sharp is also set.
	SharpWith []string `yaml:"sharpWith"`
	// Rot rotates the primitive by these angles in radians about the X, Y and Z axes, applied in that order about fixed axes (Rz * Ry * Rx), the convention of a scene object's rotX, rotY and rotZ. A sphere, ellipsoid, box or torus turns about its pos, a capsule about the midpoint of a and b and a tube about the centroid of its points; a sphere is unchanged by it.
	Rot [3]float64 `yaml:"rot"`
	// Points, Up and Closed are a tube's: the control points its centre line passes through, the reference for its cross-section's orientation at the first point, and whether the last point joins back to the first. Every other shape refuses them.
	Points []SculptTubePoint `yaml:"points"`
	Up     *[3]float64       `yaml:"up"`
	Closed bool              `yaml:"closed"`
	// From, To or Dir and Length, Bend and Segments write a tube without points: kiln places Segments control points (8 when 0) evenly along the curve from From to To (or along Dir for Length metres), its tip moved by Bend's part across that line, and takes their radius, width and twist from the curves RadiusIn, Width and Twist over the fraction t of the length, and from Profile, the name of a profile, for the keys the tube leaves out (sculpt_tube_profile.go).
	From     *[3]float64 `yaml:"from"`
	To       *[3]float64 `yaml:"to"`
	Dir      *[3]float64 `yaml:"dir"`
	Length   float64     `yaml:"length"`
	Bend     [3]float64  `yaml:"bend"`
	Segments int         `yaml:"segments"`
	Width    SculptCurve `yaml:"width"`
	Twist    SculptCurve `yaml:"twist"`
	Profile  string      `yaml:"profile"`
	// Section is a tube's cross-section, stadium (the default), ellipse or lens, and Edge the half-thickness of a lens's rim, and the rounding of an ellipse's outline and of both one's ends, as a fraction of the radius (sculptDefaultEdge when nil).
	Section string   `yaml:"section"`
	Edge    *float64 `yaml:"edge"`
	// Snap moves the primitive to a set distance from the solid the primitives before it built: its pos, a capsule's a (b following by the same offset), or every point of a tube.
	Snap *SculptSnap `yaml:"snap"`
	// Gradient runs the primitive's colour, its light or both along an axis, between two points or out from one, or colours a tube along its length with [t, color] keys, and Glow lights it from a lamp inside it, both in its own coordinates and over its material's (sculpt_tube_ramp.go).
	Gradient *SculptGradient `yaml:"gradient"`
	Glow     *SculptGlow     `yaml:"glow"`
	// Bones binds a tube to a chain of bones along it, [t, bone] keys over the fraction of its length. Gather folds a tube's ribbon into a frill (sculpt_tube_gather.go).
	Bones  SculptKeys        `yaml:"bones"`
	Gather *SculptTubeGather `yaml:"gather"`
	// MirrorBones are the bones a mirrored tube's reflection follows, one for each key of Bones, or each point with a bone, in order; without it the reflection follows their namesakes on the other side.
	MirrorBones []string `yaml:"mirrorBones"`
	// Outline, Thickness, Wrap and Aspect are a panel's: a thin sheet cut from a 2D outline, flat or wrapped about its Y axis (sculpt_panel.go).
	Outline   [][]float64  `yaml:"outline"`
	Thickness float64      `yaml:"thickness"`
	Wrap      [][2]float64 `yaml:"wrap"`
	Aspect    *float64     `yaml:"aspect"`
	// Conform lays a panel's sheet that many metres off the solid built before it (sculpt_conform.go), and Roll rolls its rim into a bead of that radius.
	Conform *float64 `yaml:"conform"`
	Roll    float64  `yaml:"roll"`
	// Trim colours a band along the edge of a tube's ribbon, a panel or a band, and stitches it (sculpt_trim.go).
	Trim *SculptTrim `yaml:"trim"`
	// On names the primitive or group before it that a band goes round or a beard grows on (scenelay), or the ones a layer covers, Around the angles an open band runs between, and Line, Tips, Tufts and Fullness shape a beard.
	On       string       `yaml:"on"`
	Around   *[2]float64  `yaml:"around"`
	Line     [][3]float64 `yaml:"line"`
	Tips     [][3]float64 `yaml:"tips"`
	Tufts    *int         `yaml:"tufts"`
	Fullness *float64     `yaml:"fullness"`
	// Ragged is how frayed a layer's edge is and how tufted its top, 0 to 1 (scenelay.Coat).
	Ragged *float64 `yaml:"ragged"`
	// Lobes divides an ellipsoid, a sphere or a tube into panels that meet in grooves, Ribs makes a tube the ribs along them, and Joints swells a tube at evenly spaced knots (sculpt_lobes.go).
	Lobes  *SculptLobes  `yaml:"lobes"`
	Ribs   *SculptRibs   `yaml:"ribs"`
	Joints *SculptJoints `yaml:"joints"`
	// Ornament runs a motif round a band (sculpt_ornament.go).
	Ornament *SculptOrnament `yaml:"ornament"`
	// Style names the drawing an eye starts from or the cut of a garment, and Eye what the eye changes of it (scenelay.EyeStyles).
	Style string            `yaml:"style"`
	Eye   *scenelay.EyeSpec `yaml:"eye"`
	// Cut is what a garment changes of its Style (scenelay.CutSpec); On then lists the parts it is worn on.
	Cut *scenelay.CutSpec `yaml:"cut"`
	// Feathers says what the feathers of a wing, a fan, a plume or a plumage are like (sceneplume).
	Feathers *sceneplume.Spec `yaml:"feathers"`
	// Hand is what a hand, which runs from its wrist A to its fingertips B, changes of its Style (scenelay.HandSpec).
	Hand *scenelay.HandSpec `yaml:"hand"`
	// Leg is what an animal's leg, which runs from its shoulder or hip A to the ground B, changes of its Style (scenelay.LegSpec), and FootGroup the group its foot goes in, which kiln sets.
	Leg       *scenelay.LegSpec `yaml:"leg"`
	FootGroup string            `yaml:"-"`
	// OfAnimal marks a part kiln laid for the document's animal.
	OfAnimal bool `json:"-" yaml:"-" xml:"-"`
	// Strands makes a tube a set of strands filling the sheet between guide curves (sculpt_strands.go), and Locks a set of locks of hair laid over a scalp (sculpt_locks.go).
	Strands *SculptStrands `yaml:"strands"`
	Locks   *SculptLocks   `yaml:"locks"`
	// Repeat expands the primitive into copies with stepped offset, rotation, scale and colour (sculpt_repeat.go), each taking the primitive's other keys.
	Repeat *SculptRepeat `yaml:"repeat"`
	// Cover lays the primitive over a body built before it as plates in overlapping rows (sculpt_cover.go), each taking the primitive's other keys.
	Cover *SculptCover `yaml:"cover"`
	// Detail moves the primitive's surface by noise or stripes evaluated in its own frame (sculpt_detail.go).
	Detail []SculptDetail `yaml:"detail"`
	// keys is the set of keys the primitive's mapping in the file sets, which ParseSculpt records so a key set to its zero value (`pos: [0, 0, 0]` on a tube, `closed: false` on a sphere) is refused like any other value; nil for a primitive built in code, which then counts a key as set when its value is not zero.
	keys map[string]bool
	// generated is whether resolveTubeParams made the tube's points from its from, to and profile keys rather than the file listing them.
	generated bool
	// curves are a generated tube's radius, width and twist along its length, which compileTube samples between the generated points.
	curves *tubeCurves
	// pointFrames are the frames the tube's points name, nil when none does (expandSculptPrimitives).
	pointFrames []tubePointFrame
}

// sets reports whether the primitive sets key: the file names it, or its value is not zero (nonZero).
func (p *SculptPrimitive) Sets(key string, nonZero bool) bool { return nonZero || p.keys[key] }

// OwnMesh reports whether the primitive is a surface with a mesh of its own, which no grid samples: an eye that stands out of a face, or feathers.
func (p *CompiledPrim) OwnMesh() bool {
	return p.Shape == "eye" || slices.Contains(sceneplume.Shapes, p.Shape)
}

type CompiledPrim struct {
	Shape string `json:"-" yaml:"-" xml:"-"`
	Op    string `json:"-" yaml:"-" xml:"-"`
	K     float64
	// cb is the band the primitive's colour and material blend over, its colorBlend (the document's when it sets none) or else k; the distance and the bone weights keep k. ownCB is whether the primitive sets colorBlend itself, which SculptColorBlendDiagnostics checks has an edge to apply to.
	Cb         float64 `json:"-" yaml:"-" xml:"-"`
	OwnCB      bool
	Pos        [3]float64
	A, B       [3]float64 `json:"-" yaml:"-" xml:"-"`
	R1, R2     float64
	Radii      [3]float64 `json:"-" yaml:"-" xml:"-"`
	HalfSize   [3]float64
	Round      float64
	MirrorAxis string `json:"-" yaml:"-" xml:"-"`
	// mat is the primitive's index into SculptField.materials (0 is the document's own material), color its linear surface colour, and paints whether it adds colour and material weight: every union does, and a subtract or intersect only when it sets material or color, painting the surface it cuts.
	Mat    int `json:"-" yaml:"-" xml:"-"`
	Color  math3d.Vec4
	Paints bool
	// Tint is the colour that runs over the primitive in place of Color, Light the light in place of its material's emissive and Glow the lamp added to either, its own or its material's, nil for none.
	Tint, Light *SculptRamp   `json:"-" yaml:"-" xml:"-"`
	Glow        *CompiledGlow `json:"-" yaml:"-" xml:"-"`
	// Sheer is whether it is a paint that says nothing of light, through which the light of what it covers shines, tinted by its colour.
	Sheer bool `json:"-" yaml:"-" xml:"-"`
	// Tints is whether it is a paint that names no material, so it colours the surface under it without covering its pattern.
	Tints bool
	// bone and mirrorBone index SculptField.bones, -1 for none: the bone the primitive's own surface follows, and the one its mirrored reflection follows.
	Bone, MirrorBone int `json:"-" yaml:"-" xml:"-"`
	// Plate is whether a cover laid the primitive, and Ride the bones of its body's chain it follows as one rigid piece in place of Bone, nil for none.
	Plate bool       `json:"-" yaml:"-" xml:"-"`
	Ride  *PlateRide `json:"-" yaml:"-" xml:"-"`
	// weighs is whether the primitive takes bone weight in the skin's weight fold, independent of paints: every union does, and a subtract or intersect only when it binds a bone or mirrorBone, so the surface it cuts follows that bone, while an unbound cut keeps the weights of what it cuts whatever its colour.
	Weighs bool `json:"-" yaml:"-" xml:"-"`
	// Kept is a paint's `snap: false`: it stays where it is written, whether or not it touches a surface.
	Kept bool `json:"-" yaml:"-" xml:"-"`
	// rot is the primitive's rotation (row-major, its columns the primitive's own axes in sculpt space), and rotated whether evalPrim turns an ellipsoid, box or torus by it about pos; a capsule's rotation is applied to a and b when compiling, and a sphere has none to apply.
	Rotated bool `json:"-" yaml:"-" xml:"-"`
	Rot     [3][3]float64
	// tube is a tube's centre line divided into sub-segments, nil for every other shape.
	Tube *compiledTube `json:"-" yaml:"-" xml:"-"`
	// panel is a panel's sheet in its own frame (pos, rot), nil for every other shape.
	Panel *compiledPanel `json:"-" yaml:"-" xml:"-"`
	// Lobes are the panels of a sphere or an ellipsoid, nil for none; a tube keeps its own (Panels).
	Lobes *scenemotif.Lobes `json:"-" yaml:"-" xml:"-"`
	// group indexes SculptField.groups, -1 for a primitive outside every group.
	Group int32 `json:"-" yaml:"-" xml:"-"`
	// sharp is the primitive's sharp key: the mesher places the vertices near its surface on creases and corners (sculpt_sharp.go).
	Sharp bool `json:"-" yaml:"-" xml:"-"`
	// detail is the primitive's surface detail, nil for none.
	Detail *CompiledDetail `json:"-" yaml:"-" xml:"-"`
	// pairs are the primitives its sharpWith names (every copy of a repeated one), which it joins with a hard seam (joinK), and seamOnly whether sharpWith rather than sharp made it sharp, so only the cells near one of their surfaces too are creased.
	Pairs    []int32 `json:"-" yaml:"-" xml:"-"`
	SeamOnly bool    `json:"-" yaml:"-" xml:"-"`
	// trim colours a band along the edge of a tube's ribbon or a panel (sculpt_trim.go), nil for none.
	Trim *compiledTrim `json:"-" yaml:"-" xml:"-"`
	// Lay is a band, a beard, an eye, a garment or feathers, nil for every other shape, and Under the primitives of the solid it lies on, whose bones move it when it names none.
	Lay   scenelay.Layer `json:"-" yaml:"-" xml:"-"`
	Under []int32        `json:"-" yaml:"-" xml:"-"`
	// Coats are the plumages that lie on the primitive, whose colours it takes beneath them.
	Coats []int32 `json:"-" yaml:"-" xml:"-"`
	// Relay is Lay over the same solid as prims, a copy of the sculpt's primitives, build it.
	Relay func(prims []CompiledPrim) scenelay.Layer `json:"-" yaml:"-" xml:"-"`
	// sdf replaces the shape's distance with an outside signed distance field (PolygonizeSDF), the shape then only bounding it.
	Sdf func(x, y, z float64) float64 `json:"-" yaml:"-" xml:"-"`
}

// compiledGroup is one compiled blend group: its members (indices into SculptField.prims, in file order) fold into the group's own field, which joins the document's fold by op over k. cb is the band its colour and material blend over and ownCB whether the group sets colorBlend itself; paints and weighs are whether any member paints or weighs.
type CompiledGroup struct {
	Name           string  `json:"-" yaml:"-" xml:"-"`
	Op             string  `json:"-" yaml:"-" xml:"-"`
	K, Cb          float64 `json:"-" yaml:"-" xml:"-"`
	OwnCB          bool
	Members        []int32
	Paints, Weighs bool `json:"-" yaml:"-" xml:"-"`
	// separate is whether the group is polygonized as its own shells rather than folded into the sculpt, perMember whether each member makes a shell, blend whether each shell carries its fillet with the main solid (sculpt_shell.go), res the shells' resolution (0 for the document's), resKey the field it was set at, and smooth their Taubin iterations.
	Separate, PerMember, Blend bool `json:"-" yaml:"-" xml:"-"`
	Res                        int  `json:"-" yaml:"-" xml:"-"`
	ResKey                     string
	Smooth                     int `json:"-" yaml:"-" xml:"-"`
	// detail is the group's surface detail, applied to its folded field before it joins the sculpt; nil for none.
	Detail *CompiledDetail `json:"-" yaml:"-" xml:"-"`
	// deform is the group's domain warp, applied to its folded field before it joins the sculpt; nil for none.
	Deform *CompiledDeform `json:"-" yaml:"-" xml:"-"`
	// Fur is the fur the group's key asks for, nil without one.
	Fur *FurCoat `json:"-" yaml:"-" xml:"-"`
	// Hand is the SculptGroup's, nil for every group a file writes.
	Hand *float64 `json:"-" yaml:"-" xml:"-"`
	// Foot is the SculptGroup's.
	Foot bool `json:"-" yaml:"-" xml:"-"`
}

// HandShare is how many times the share of a triangles budget its area would give it a hand gets: it has five fingers to keep round, and is looked at next after the face.
const HandShare = 3

// SculptFieldError is a problem with the sculpt document's value at Field, a loaderr path such as "primitives[2].radius" ("" for the whole document).
type SculptFieldError struct {
	Field string
	Msg   string
	// Fix is the change that resolves it, when the message alone does not say.
	Fix string
}

func (e *SculptFieldError) Error() string {
	if e.Field == "" {
		return e.Msg
	}
	return e.Field + ": " + e.Msg
}

func SculptFieldErr(field, format string, args ...any) error {
	return &SculptFieldError{Field: field, Msg: fmt.Sprintf(format, args...)}
}

// sculptFieldErrFix is sculptFieldErr with the fix the diagnostic offers.
func SculptFieldErrFix(field, fix, format string, args ...any) error {
	return &SculptFieldError{Field: field, Msg: fmt.Sprintf(format, args...), Fix: fix}
}

// checkFinite reports the first NaN or infinite value of field, so a bad number names its key instead of surfacing later as an empty surface or a missing union.
func CheckFinite(field string, vs ...float64) error {
	for _, v := range vs {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return SculptFieldErr(field, "must be a finite number, got %v", v)
		}
	}
	return nil
}

var YamlLineRE = regexp.MustCompile(`^line (\d+): (.*)$`)

// recordSculptKeys records on each of doc's primitives the keys its mapping in data sets. data has already decoded into doc, so it parses; a primitive whose mapping cannot be found keeps no keys.
func RecordSculptKeys(data []byte, doc *SculptDoc) {
	var root yaml.Node
	if yaml.Unmarshal(data, &root) != nil || len(root.Content) == 0 {
		return
	}
	deref := func(n *yaml.Node) *yaml.Node {
		for n != nil && n.Kind == yaml.AliasNode {
			n = n.Alias
		}
		return n
	}
	top := deref(root.Content[0])
	if top == nil || top.Kind != yaml.MappingNode {
		return
	}
	for k := 0; k+1 < len(top.Content); k += 2 {
		if top.Content[k].Value != "primitives" {
			continue
		}
		seq := deref(top.Content[k+1])
		if seq == nil || seq.Kind != yaml.SequenceNode || len(seq.Content) != len(doc.Primitives) {
			return
		}
		for i, item := range seq.Content {
			item = deref(item)
			if item == nil || item.Kind != yaml.MappingNode {
				continue
			}
			keys := make(map[string]bool, len(item.Content)/2)
			for j := 0; j+1 < len(item.Content); j += 2 {
				keys[item.Content[j].Value] = true
			}
			doc.Primitives[i].keys = keys
		}
		return
	}
}

// yamlErrLine returns the line number a yaml.v3 syntax error names ("yaml: line 3: ..."), or 0.
func YamlErrLine(msg string) int {
	if m := YamlLineRE.FindStringSubmatch(strings.TrimPrefix(msg, "yaml: ")); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return 0
}

// SculptDiagnostic turns a BuildSculptMesh error into an error diagnostic, placed on the line of the field a SculptFieldError names.
func SculptDiagnostic(file string, data []byte, err error) diag.Diagnostic {
	d := diag.Diagnostic{Severity: diag.Error, Code: diag.CodeBuildFailed, Stage: diag.StageBuild, File: file, Message: err.Error()}
	var fe *SculptFieldError
	if errors.As(err, &fe) && fe.Field != "" {
		d.Field = fe.Field
		d.Line, d.Column = SculptFindField(data, fe.Field)
		d.Fix = fe.Fix
		// The document may not compile, so the names come from a lenient read of the file.
		var named struct {
			Primitives []struct {
				Name  string `yaml:"name"`
				Shape string `yaml:"shape"`
				Group string `yaml:"group"`
				Frame string `yaml:"frame"`
			} `yaml:"primitives"`
		}
		if yaml.Unmarshal(data, &named) == nil {
			names := make([]string, len(named.Primitives))
			for i, p := range named.Primitives {
				name := ""
				if SculptNameRE.MatchString(p.Name) {
					name = p.Name
				}
				names[i] = sculptTag(name, p.Shape, p.Group, p.Frame)
			}
			if label := LabelSculptPath(fe.Field, names); label != fe.Field {
				d.Message = strings.Replace(d.Message, fe.Field, label, 1)
			}
		}
	}
	return d
}

// sculptBone is one compiled bone: parent indexes SculptField.bones (-1 for a root) and head and tail are in sculpt space.
type InternalSculptBone struct {
	Name       string `json:"-" yaml:"-" xml:"-"`
	Parent     int    `json:"-" yaml:"-" xml:"-"`
	Head, Tail [3]float64
	// alongBone turns the joint's rest axes to the bone (orient: bone).
	AlongBone bool `json:"-" yaml:"-" xml:"-"`
	// Src is the index in SculptDoc.Bones of the bone the file declares, which a reflection made by mirror: true shares with it, and Other the index of the bone's reflection or of the bone it reflects, -1 for a bone without mirror: true.
	Src, Other int `json:"-" yaml:"-" xml:"-"`
	// along is the tube the bone is one of a chain along, its middle at the fraction at of the tube's length, "" for any other bone and for a reflection.
	along string
	at    float64
}

// sculptSurface is one material a sculpt can assign: index 0 is the document's own material (color, roughness and metallic at the top level), followed by SculptDoc.Materials in list order.
type SculptSurface struct {
	Name      string              `json:"-" yaml:"-" xml:"-"`
	Mat       scenemodel.Material `json:"-" yaml:"-" xml:"-"`
	AoDarken  float64
	CurvRough float64
	// Look is the surface and coats its maps carry, nil for a plain material.
	Look *scenelook.Look `json:"-" yaml:"-" xml:"-"`
	// Tint, Light and Glow are the material's gradient and lamp, nil for none, and Lit whether it says what light it gives off, be it none.
	Tint, Light *SculptRamp   `json:"-" yaml:"-" xml:"-"`
	Glow        *CompiledGlow `json:"-" yaml:"-" xml:"-"`
	Lit         bool          `json:"-" yaml:"-" xml:"-"`
	// Fur is the fur the material's key asks for, nil without one.
	Fur *FurCoat `json:"-" yaml:"-" xml:"-"`
}

// sculptDefaultColor is the linear base colour of a sculpt that sets no colour anywhere.
var sculptDefaultColor = math3d.Vec4{X: 0.72, Y: 0.70, Z: 0.68, W: 1}

// SculptDefaultMaterialName is the name kiln reports for a sculpt's document-level material, which primitives without a material key use.
const SculptDefaultMaterialName = "default"

// parseSculptColor parses an sRGB '#rrggbb' (the '#' optional) into a linear RGBA colour with alpha 1.
func ParseSculptColor(field, s string) (math3d.Vec4, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	v, err := strconv.ParseUint(raw, 16, 32)
	if len(raw) != 6 || err != nil {
		return math3d.Vec4{}, SculptFieldErrFix(field, formspec.ColorFix(s), "must be an sRGB '#rrggbb', got %q", s)
	}
	return math3d.Vec4{X: SrgbByteToLinear(uint8(v >> 16)), Y: SrgbByteToLinear(uint8(v >> 8)), Z: SrgbByteToLinear(uint8(v)), W: 1}, nil
}

func SrgbByteToLinear(v uint8) float32 { return texsample.Linear(v) }

// sculptUnit checks an optional roughness or metallic value and returns it, or def when v is nil.
func SculptUnit(field string, v *float64, def float32) (float32, error) {
	if v == nil {
		return def, nil
	}
	if !(*v >= 0 && *v <= 1) {
		return 0, SculptFieldErr(field, "must be between 0 and 1, got %v", *v)
	}
	return float32(*v), nil
}

// sculptSignedUnit checks an optional value in [-1, 1] and returns it, or def when v is nil.
func sculptSignedUnit(field string, v *float64, def float64) (float64, error) {
	if v == nil {
		return def, nil
	}
	if !(*v >= -1 && *v <= 1) {
		return 0, SculptFieldErr(field, "must be between -1 and 1, got %v", *v)
	}
	return *v, nil
}

// compileSculptMaterials validates the document-level material and doc.Materials and returns them as sculptSurfaces (the document's first) with a name-to-index map, in which SculptDefaultMaterialName is the document's material and is reserved.
func CompileSculptMaterials(doc *SculptDoc) ([]SculptSurface, map[string]int, error) {
	base := scenemodel.Material{BaseColor: sculptDefaultColor, Roughness: 0.55}
	if strings.TrimSpace(doc.Color) != "" {
		c, err := ParseSculptColor("color", doc.Color)
		if err != nil {
			return nil, nil, err
		}
		base.BaseColor = c
	}
	var err error
	if base.Roughness, err = SculptUnit("roughness", doc.Roughness, base.Roughness); err != nil {
		return nil, nil, err
	}
	if base.Metallic, err = SculptUnit("metallic", doc.Metallic, base.Metallic); err != nil {
		return nil, nil, err
	}
	baseAODarken32, err := SculptUnit("aoDarken", doc.AODarken, 0)
	if err != nil {
		return nil, nil, err
	}
	baseCurvRough, err := sculptSignedUnit("curvatureRoughness", doc.CurvatureRoughness, 0)
	if err != nil {
		return nil, nil, err
	}
	surfaces := []SculptSurface{{Name: SculptDefaultMaterialName, Mat: base, AoDarken: float64(baseAODarken32), CurvRough: baseCurvRough}}
	own := surfaceKeys{doc.Surface, doc.SurfaceScale, doc.SurfaceRelief, doc.Variation, doc.Coats}
	if err := surfaces[0].wear(func(key string) string { return key }, own, doc.Seed, strings.TrimSpace(doc.Color) != "", doc.Roughness != nil, doc.Metallic != nil, doc.AODarken != nil); err != nil {
		return nil, nil, err
	}
	if surfaces[0].Fur, err = CompileFur(func(key string) string { return key }, doc.Fur, nil); err != nil {
		return nil, nil, err
	}
	// The document's material is reachable by its reported name too, so `material: default` on a primitive means the same as leaving the key out, and no declared material can share that name in -json or the .glb.
	byName := map[string]int{SculptDefaultMaterialName: 0}
	for i, m := range doc.Materials {
		field := func(key string) string { return loaderr.Path("materials", i, key) }
		name := strings.TrimSpace(m.Name)
		if name == "" {
			return nil, nil, SculptFieldErr(field("name"), "every material needs a name")
		}
		if name == SculptDefaultMaterialName {
			return nil, nil, SculptFieldErr(field("name"), "%q names the document's own material (color, roughness and metallic at the top of the file); give this material another name", name)
		}
		if _, dup := byName[name]; dup {
			return nil, nil, SculptFieldErr(field("name"), "material %q is declared twice", name)
		}
		mat := base
		if strings.TrimSpace(m.Color) != "" {
			if mat.BaseColor, err = ParseSculptColor(field("color"), m.Color); err != nil {
				return nil, nil, err
			}
		}
		if mat.Roughness, err = SculptUnit(field("roughness"), m.Roughness, base.Roughness); err != nil {
			return nil, nil, err
		}
		if mat.Metallic, err = SculptUnit(field("metallic"), m.Metallic, base.Metallic); err != nil {
			return nil, nil, err
		}
		matAODarken32, err := SculptUnit(field("aoDarken"), m.AODarken, baseAODarken32)
		if err != nil {
			return nil, nil, err
		}
		matCurvRough, err := sculptSignedUnit(field("curvatureRoughness"), m.CurvatureRoughness, baseCurvRough)
		if err != nil {
			return nil, nil, err
		}
		if err := compileSculptMaterialLook(field, &m, &mat); err != nil {
			return nil, nil, err
		}
		byName[name] = len(surfaces)
		surface := SculptSurface{Name: name, Mat: mat, AoDarken: float64(matAODarken32), CurvRough: matCurvRough}
		sub := func(key string) func(parts ...any) string {
			return func(parts ...any) string { return SubPath(field(key), parts...) }
		}
		if m.Gradient != nil && len(m.Gradient.Keys) > 0 {
			return nil, nil, SculptFieldErrFix(field("gradient"), "write gradient: {axis: y, stops: [[0, '#rrggbb'], [1, '#rrggbb']]}", "a list of [t, color] keys runs along a tube, not over a material")
		}
		if surface.Tint, surface.Light, err = CompileGradient(sub("gradient"), m.Gradient, false, [3]float64{}, nil); err != nil {
			return nil, nil, err
		}
		if surface.Glow, err = CompileGlow(sub("glow"), m.Glow, false, nil); err != nil {
			return nil, nil, err
		}
		if surface.Light != nil && strings.TrimSpace(m.Emissive) != "" {
			return nil, nil, SculptFieldErrFix(field("emissive"), "drop emissive, or the emissive and strength of the gradient's stops", "the gradient says what light the material gives off")
		}
		surface.Lit = surface.Light != nil || surface.Glow != nil || strings.TrimSpace(m.Emissive) != ""
		keys := surfaceKeys{m.Surface, m.SurfaceScale, m.SurfaceRelief, m.Variation, m.Coats}
		if err := surface.wear(field, keys, doc.Seed, strings.TrimSpace(m.Color) != "", m.Roughness != nil, m.Metallic != nil, m.AODarken != nil); err != nil {
			return nil, nil, err
		}
		if surface.Fur, err = CompileFur(field, m.Fur, surfaces[0].Fur); err != nil {
			return nil, nil, err
		}
		surfaces = append(surfaces, surface)
	}
	for i := range surfaces {
		field := func(key string) string {
			if i == 0 {
				return key
			}
			return loaderr.Path("materials", i-1, key)
		}
		if err := surfaces[i].checkFrom(field, byName); err != nil {
			return nil, nil, err
		}
	}
	return surfaces, byName, nil
}

// sculptGridDims is a sampling grid sized for one surface: the padded box's lower corner, the voxel, the grid's node counts, the node index of the mirror plane (0 without one), and the unpadded longest side and inflation sculptPadVoxel sized it from.
type SculptGridDims struct {
	MinB             [3]float64 `json:"-" yaml:"-" xml:"-"`
	Voxel            float64    `json:"-" yaml:"-" xml:"-"`
	Nx, Ny, Nz, Half int
	Span, Inflation  float64 `json:"-" yaml:"-" xml:"-"`
}

// sizeSculptGrid sizes the grid of resolution res for a surface within [minB, maxB] that smooth unions of radius up to maxK can swell, symmetric about the plane normal to axis mirAx (-1 for none).
func SizeSculptGrid(minB, maxB [3]float64, maxK float64, res, mirAx int) SculptGridDims {
	// A mirrored sculpt is symmetric about its plane, so the grid must be too: extend the bounds to mirror each other on that axis.
	if mirAx >= 0 {
		h := math.Max(math.Abs(minB[mirAx]), math.Abs(maxB[mirAx]))
		minB[mirAx], maxB[mirAx] = -h, h
	}

	span := [3]float64{maxB[0] - minB[0], maxB[1] - minB[1], maxB[2] - minB[2]}
	rawSpan := math.Max(span[0], math.Max(span[1], span[2]))
	inflation := math.Max(maxK, rawSpan*0.08)
	pad, _ := SculptPadVoxel(rawSpan, inflation, res)
	for c := range 3 {
		minB[c] -= pad
		maxB[c] += pad
		span[c] = maxB[c] - minB[c]
	}
	voxel := math.Max(span[0], math.Max(span[1], span[2])) / float64(res)

	nx := max(4, int(math.Ceil(span[0]/voxel)))
	ny := max(4, int(math.Ceil(span[1]/voxel)))
	nz := max(4, int(math.Ceil(span[2]/voxel)))
	// Put a grid node exactly on the mirror plane: an even voxel count centred on 0 along the mirror axis, so node i and node n-i mirror each other.
	half := 0
	if mirAx >= 0 {
		n := []*int{&nx, &ny, &nz}[mirAx]
		*n += *n % 2
		half = *n / 2
		minB[mirAx] = -float64(half) * voxel
	}
	return SculptGridDims{MinB: minB, Voxel: voxel, Nx: nx, Ny: ny, Nz: nz, Half: half, Span: rawSpan, Inflation: inflation}
}

// checkColorBlend refuses a colorBlend at field that is not finite or is negative.
func CheckColorBlend(field string, v float64) error {
	if err := CheckFinite(field, v); err != nil {
		return err
	}
	if v < 0 {
		return SculptFieldErr(field, "must be non-negative, got %v", v)
	}
	return nil
}

// sculptPadVoxel is the padding around a sampled box whose longest side is span and the voxel size at resolution res (up to rounding, which CompileSculpt takes from the padded box itself). The bounds are padded by the most a chain of smooth unions can grow the surface (inflation: each polynomial smin adds at most k/4, and a chain of them stays below the largest k), plus 2.5 exterior voxels so the outer grid layer is always outside and the mesh is closed. The voxel size depends on the padded span, so pad >= inflation + 2.5 * (span + 2*pad) / res is solved for pad.
func SculptPadVoxel(span, inflation float64, res int) (pad, voxel float64) {
	pad = (inflation + 2.5*span/float64(res)) / (1 - 5/float64(res))
	return pad, (span + 2*pad) / float64(res)
}

// sculptThinVoxels is how many voxels across a primitive must be for the grid to keep its shape: Surface Nets places one vertex per voxel, so a thinner primitive comes out thinner than authored, in pieces or not at all.
const SculptThinVoxels = 2

// primThickness is the smallest width of a primitive's solid: its smallest diameter, a box's smallest side with its bevel, or a torus's tube. A capsule is measured at its thicker end, so a tapered one, such as a horn or a claw narrowing to a point on purpose, is thin only when its thick end is, and a tube at its thickest point, twice its largest radius: a flat ribbon is as thin as its radius makes it, whatever its width.
func PrimThickness(cp *CompiledPrim) float64 {
	switch cp.Shape {
	case "sphere":
		return 2 * cp.R1
	case "ellipsoid":
		return 2 * math.Min(cp.Radii[0], math.Min(cp.Radii[1], cp.Radii[2]))
	case "capsule":
		return 2 * math.Max(cp.R1, cp.R2)
	case "box":
		return 2*math.Min(cp.HalfSize[0], math.Min(cp.HalfSize[1], cp.HalfSize[2])) + 2*cp.Round
	case "torus":
		return 2 * cp.R2
	case "tube":
		return 2 * cp.Tube.Rmax
	case "panel":
		return 2 * cp.Panel.half * cp.Panel.Scale
	case "band", "beard", "layer", "eye", "garment", "wing", "fan", "plume", "plumage":
		return cp.Lay.Thickness()
	}
	return math.Inf(1)
}

// colorBlendIgnored is the sculpt-color-blend-ignored warning on the colorBlend at field.
func ColorBlendIgnored(file string, data []byte, field, label, why, fix string) diag.Diagnostic {
	line, col := SculptFindField(data, field)
	return diag.Diagnostic{
		Severity: diag.Warning,
		Code:     diag.CodeSculptColorBlendIgnored,
		Stage:    diag.StageBuild,
		File:     file,
		Line:     line,
		Column:   col,
		Field:    field,
		Message:  fmt.Sprintf("%s has no effect: %s", label, why),
		Fix:      fix,
	}
}

// evalPrimSegs is evalPrim with a tube evaluated over only the sub-segments segs lists, all of them when nil. A distance of lose or more may come out as any value of lose or more.
func EvalPrimSegs(p *CompiledPrim, segs []int32, lose, x, y, z float64) float64 {
	if p.Tube != nil {
		return p.Tube.EvalUnder(segs, lose, x, y, z)
	}
	if p.Lay != nil {
		return p.Lay.Under([3]float64{x, y, z}, lose)
	}
	if p.clears(x, y, z, lose) {
		return lose
	}
	return EvalPrim(p, x, y, z)
}

// clears reports whether an ellipsoid, or a panel that is wrapped or lies on a solid, is certain to be farther than lose from (x, y, z), at a fraction of what its distance costs. Outside, an ellipsoid's is k0·(k0-1)/k1, with k0 at least the distance from its middle over its largest radius and k1 at most k0 over its smallest; such a panel's is never below that to its box.
func (p *CompiledPrim) clears(x, y, z, lose float64) bool {
	switch {
	case p.Sdf != nil || p.Lobes != nil:
		return false
	case p.Panel != nil:
		if p.Panel.Wrap == nil && p.Panel.Body == nil {
			return false
		}
		lx, ly, lz := p.Local(x, y, z)
		q := [3]float64{lx, ly, lz}
		if p.Panel.Scale != 1 {
			q = Scale3(q, 1/p.Panel.Scale)
		}
		return p.Panel.box(q)*p.Panel.Scale > lose+SculptMargin(lose)
	case p.Shape == "ellipsoid":
		least, most := min(p.Radii[0], p.Radii[1], p.Radii[2]), max(p.Radii[0], p.Radii[1], p.Radii[2])
		reach := (lose + SculptMargin(lose) + least) * most / least
		return lose > 0 && Sq(x-p.Pos[0])+Sq(y-p.Pos[1])+Sq(z-p.Pos[2]) > reach*reach*(1+1e-9)
	}
	return false
}

// sculptCombine folds the operand dp into the solid d by op over the blend radius k.
func SculptCombine(d, dp float64, op string, k float64) float64 {
	switch op {
	case "subtract":
		return Smax(d, -dp, k)
	case "intersect":
		return Smax(d, dp, k)
	}
	return Smin(d, dp, k)
}

// blendMode is which weights blendOf folds: the colour and material weights (blendColour), the bone weights (blendBones), or the shape weights (blendShape), which say which primitive made the surface at a point and back the ownership views of kiln sculpt.
type BlendMode int

const (
	BlendColour BlendMode = iota
	BlendBones
	BlendShape
	// BlendGround is BlendColour without the paints that only tint (CompiledPrim.Tints): the materials under them.
	BlendGround
	// BlendTexel is BlendColour with minK widening the paints' edges alone, for a texel as wide as minK: a wide band between two primitives would let the arm under a thin sleeve show through it.
	BlendTexel
	// BlendLook is BlendTexel for a surface that is drawn: a cut with a colour of its own takes the surface only from CutLip voxels behind its edge, so its colour stays inside the hollow where the mesh cuts the corner.
	BlendLook
	// BlendLight is BlendTexel without the paints light shines through (CompiledPrim.Sheer): what gives the light under them.
	BlendLight
	// BlendUnpainted is BlendColour without any paint: the solids under them.
	BlendUnpainted
)

// CutLip is how many voxels of what it cuts a cut leaves in its own colour round its edge, as BlendLook draws it: as far as a mesh of those voxels lies inside a sharp corner.
const CutLip = 0.7

// Colour is whether the fold of mode blends over the colour bands, as BlendColour does.
func (mode BlendMode) Colour() bool {
	return mode == BlendColour || mode == BlendGround || mode == BlendTexel || mode == BlendLook || mode == BlendLight || mode == BlendUnpainted
}

// contributes is whether primitive cp takes its share in the fold of mode: when it paints for colour, when it weighs for bones, and unless it is a paint for the shape.
func (mode BlendMode) Contributes(cp *CompiledPrim) bool {
	switch mode {
	case BlendBones:
		return cp.Weighs
	case BlendShape:
		return cp.Op != "paint"
	case BlendGround:
		return cp.Paints && !cp.Tints
	case BlendLight:
		return cp.Paints && !cp.Sheer
	case BlendUnpainted:
		return cp.Paints && cp.Op != "paint"
	}
	return cp.Paints
}

// blendShare is the share of the weight the operand b takes from the solid a in a smooth minimum (or maximum when isMax) over band: it wins outright, loses, or shares inside the band.
func BlendShare(a, b, band float64, isMax bool) float64 {
	solidWins := a <= b
	if isMax {
		solidWins = a >= b
	}
	if band <= 1e-6 {
		if (isMax && b > a) || (!isMax && b < a) {
			return 1
		}
		return 0
	}
	h := max(band-math.Abs(a-b), 0) / band
	m := h * h * 0.5
	if !solidWins {
		return 1 - m
	}
	return m
}

// paintShare is the share of the surface a paint primitive takes where its operand is dp, over its colour band: all of it at dp <= -band/2, none at dp >= band/2, and blendShare's quadratic ramp between, half at dp = 0. A band of 0 paints exactly where dp <= 0.
func PaintShare(dp, band float64) float64 {
	h := band / 2
	if h <= 1e-6 {
		if dp <= 0 {
			return 1
		}
		return 0
	}
	return BlendShare(0, dp, h, false)
}

// errSculptEmpty and errSculptNoTriangles are the errors of a surface that extracts nothing.
var (
	ErrSculptEmpty       = errors.New("sculpt produced empty surface (primitives may be too small for resolution)")
	ErrSculptNoTriangles = errors.New("sculpt produced zero triangles")
)

// setSculptParts makes parts d's only parts, numbering their meshes and materials 1, 2, ... so ExportGLB writes each as its own mesh primitive and material.
func SetSculptParts(b *scenemodel.Built, d *scenemodel.Drawable, parts []scenemodel.Part) {
	d.Parts = parts
	for i := range d.Parts {
		d.Parts[i].MeshID = uint32(i + 1)
		d.Parts[i].MaterialID = uint32(i + 1)
	}
	b.Meshes = len(parts)
	b.Materials = len(parts)
}

// countOpenEdges counts the undirected edges of the triangle list indices used by one triangle (boundary) and by more than two (non-manifold); a closed manifold surface has neither.
func CountOpenEdges(indices []uint32) (boundary, nonManifold int) {
	uses := make(map[[2]uint32]int, len(indices))
	for t := 0; t+2 < len(indices); t += 3 {
		for k := range 3 {
			a, b := indices[t+k], indices[t+(k+1)%3]
			if a > b {
				a, b = b, a
			}
			uses[[2]uint32{a, b}]++
		}
	}
	for _, n := range uses {
		switch {
		case n == 1:
			boundary++
		case n > 2:
			nonManifold++
		}
	}
	return boundary, nonManifold
}

func AxisIdx(ax string) int {
	switch ax {
	case "x":
		return 0
	case "y":
		return 1
	default:
		return 2
	}
}

func ClampF64(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// Polynomial smooth minimum (Inigo Quilez smin).
func Smin(a, b, k float64) float64 {
	if k <= 1e-6 {
		return min(a, b)
	}
	h := max(k-math.Abs(a-b), 0) / k
	return min(a, b) - h*h*k*0.25
}

func Smax(a, b, k float64) float64 {
	return -Smin(-a, -b, k)
}

// sculptRotation is the rotation matrix of a primitive's rot (row-major, mapping the primitive's own axes into sculpt space), from the same quaternion NSGo Game builds for a scene object's rotX, rotY and rotZ, renormalised in float64 so the matrix is orthonormal and the primitive's distance stays exact: a rotation preserves distances, so a rotated primitive's SDF never overestimates the distance to its surface.
//
// Each angle is first reduced to [-pi, pi] in float64: a finite angle beyond the float32 range would otherwise narrow to an infinity whose sine is NaN and leave the primitive empty, and a large angle keeps its precision. An angle already in that range is unchanged, so it turns the primitive exactly as a scene object.
func SculptRotation(r [3]float64) [3][3]float64 {
	a := func(v float64) float32 { return float32(math.Remainder(v, 2*math.Pi)) }
	q := sceneformat.ObjectLocalTransform3D(&sceneformat.ObjectDoc{RotX: a(r[0]), RotY: a(r[1]), RotZ: a(r[2])}).Rot
	x, y, z, w := float64(q.X), float64(q.Y), float64(q.Z), float64(q.W)
	n := math.Sqrt(x*x + y*y + z*z + w*w)
	x, y, z, w = x/n, y/n, z/n, w/n
	return [3][3]float64{
		{1 - 2*(y*y+z*z), 2 * (x*y - w*z), 2 * (x*z + w*y)},
		{2 * (x*y + w*z), 1 - 2*(x*x+z*z), 2 * (y*z - w*x)},
		{2 * (x*z - w*y), 2 * (y*z + w*x), 1 - 2*(x*x+y*y)},
	}
}

// primShapeBounds is the exact axis-aligned box of a compiled primitive's shape in sculpt space, its rotation included, before any mirror and without its detail (or a conservative one for a tapered capsule, padded by its larger radius at both ends).
func primShapeBounds(cp *CompiledPrim) (lo, hi [3]float64) {
	var ext [3]float64
	bevel := 0.0
	r := &cp.Rot
	switch cp.Shape {
	case "sphere":
		ext = [3]float64{cp.R1, cp.R1, cp.R1}
	case "ellipsoid":
		for c := range 3 {
			ext[c] = cp.Radii[c]
			if cp.Rotated {
				// Along world axis c the ellipsoid reaches the length of row c of R * diag(radii).
				ext[c] = math.Sqrt(Sq(r[c][0]*cp.Radii[0]) + Sq(r[c][1]*cp.Radii[1]) + Sq(r[c][2]*cp.Radii[2]))
			}
		}
	case "capsule":
		rMax := math.Max(cp.R1, cp.R2)
		for c := range 3 {
			lo[c] = math.Min(cp.A[c], cp.B[c]) - rMax
			hi[c] = math.Max(cp.A[c], cp.B[c]) + rMax
		}
		return lo, hi
	case "box":
		for c := range 3 {
			ext[c] = cp.HalfSize[c]
			if cp.Rotated {
				// The box's corners reach |row c of R| . halfSize along world axis c.
				ext[c] = math.Abs(r[c][0])*cp.HalfSize[0] + math.Abs(r[c][1])*cp.HalfSize[1] + math.Abs(r[c][2])*cp.HalfSize[2]
			}
		}
		// The bevel is a sphere swept around the box, the same in every direction.
		bevel = cp.Round
	case "tube":
		return tubeBounds(cp.Tube)
	case "panel":
		return panelBounds(cp)
	case "band", "beard", "layer", "eye", "garment", "wing", "fan", "plume", "plumage":
		return cp.Lay.Bounds()
	case "torus":
		// The tube's centre is a circle of radius r1 about the torus's own Y axis n (column 1 of R, +Y unrotated): along world axis c it reaches r1 * sqrt(1 - n[c]^2), and the tube adds r2 in every direction.
		n := [3]float64{0, 1, 0}
		if cp.Rotated {
			n = [3]float64{r[0][1], r[1][1], r[2][1]}
		}
		for c := range 3 {
			ext[c] = cp.R1*math.Sqrt(math.Max(0, 1-n[c]*n[c])) + cp.R2
		}
	}
	for c := range 3 {
		lo[c], hi[c] = cp.Pos[c]-ext[c]-bevel, cp.Pos[c]+ext[c]+bevel
	}
	return lo, hi
}

// primBounds is the axis-aligned box of a compiled primitive's solid in sculpt space with its detail: the exact box of its shape (primShapeBounds) grown by the most its detail layers can move the surface.
func PrimBounds(cp *CompiledPrim) (lo, hi [3]float64) {
	lo, hi = primShapeBounds(cp)
	if cp.Detail != nil {
		for c := range 3 {
			lo[c] -= cp.Detail.Amp
			hi[c] += cp.Detail.Amp
		}
	}
	return lo, hi
}

// rotateAbout turns p by r about the point c.
func RotateAbout(r [3][3]float64, c, p [3]float64) [3]float64 {
	d := [3]float64{p[0] - c[0], p[1] - c[1], p[2] - c[2]}
	var out [3]float64
	for i := range 3 {
		out[i] = c[i] + r[i][0]*d[0] + r[i][1]*d[1] + r[i][2]*d[2]
	}
	return out
}

func Sq(v float64) float64 { return v * v }

// local is (x, y, z) relative to p's pos in p's own frame: the transpose of its rotation applied to the offset, which is the inverse since the rotation is orthonormal.
func (p *CompiledPrim) Local(x, y, z float64) (float64, float64, float64) {
	px, py, pz := x-p.Pos[0], y-p.Pos[1], z-p.Pos[2]
	if !p.Rotated {
		return px, py, pz
	}
	r := &p.Rot
	return r[0][0]*px + r[1][0]*py + r[2][0]*pz, r[0][1]*px + r[1][1]*py + r[2][1]*pz, r[0][2]*px + r[1][2]*py + r[2][2]*pz
}

func EvalPrim(p *CompiledPrim, x, y, z float64) float64 {
	if p.Sdf != nil {
		return p.Sdf(x, y, z)
	}
	if p.Lobes != nil {
		return p.lobed(evalPlain(p, x, y, z), x, y, z)
	}
	return evalPlain(p, x, y, z)
}

// evalPlain is EvalPrim without a sphere's or an ellipsoid's lobes.
func evalPlain(p *CompiledPrim, x, y, z float64) float64 {
	switch p.Shape {
	case "sphere":
		dx, dy, dz := x-p.Pos[0], y-p.Pos[1], z-p.Pos[2]
		return math.Sqrt(dx*dx+dy*dy+dz*dz) - p.R1
	case "ellipsoid":
		px, py, pz := p.Local(x, y, z)
		rx, ry, rz := p.Radii[0], p.Radii[1], p.Radii[2]
		k0 := math.Sqrt((px/rx)*(px/rx) + (py/ry)*(py/ry) + (pz/rz)*(pz/rz))
		if k0 < 1e-9 {
			return -min(rx, min(ry, rz))
		}
		k1 := math.Sqrt((px/(rx*rx))*(px/(rx*rx)) + (py/(ry*ry))*(py/(ry*ry)) + (pz/(rz*rz))*(pz/(rz*rz)))
		return k0 * (k0 - 1.0) / k1
	case "capsule":
		pax, pay, paz := x-p.A[0], y-p.A[1], z-p.A[2]
		bax, bay, baz := p.B[0]-p.A[0], p.B[1]-p.A[1], p.B[2]-p.A[2]
		b2 := bax*bax + bay*bay + baz*baz
		h := 0.0
		if b2 > 1e-12 {
			h = ClampF64((pax*bax+pay*bay+paz*baz)/b2, 0, 1)
		}
		dx, dy, dz := pax-bax*h, pay-bay*h, paz-baz*h
		r := p.R1 + (p.R2-p.R1)*h
		return math.Sqrt(dx*dx+dy*dy+dz*dz) - r
	case "box":
		px, py, pz := p.Local(x, y, z)
		qx := math.Abs(px) - p.HalfSize[0]
		qy := math.Abs(py) - p.HalfSize[1]
		qz := math.Abs(pz) - p.HalfSize[2]
		ox, oy, oz := max(qx, 0), max(qy, 0), max(qz, 0)
		return math.Sqrt(ox*ox+oy*oy+oz*oz) + min(max(qx, max(qy, qz)), 0) - p.Round
	case "torus":
		px, py, pz := p.Local(x, y, z)
		qx := math.Sqrt(px*px+pz*pz) - p.R1
		return math.Sqrt(qx*qx+py*py) - p.R2
	case "tube":
		return p.Tube.Eval(nil, x, y, z)
	case "panel":
		lx, ly, lz := p.Local(x, y, z)
		return p.Panel.Dist([3]float64{lx, ly, lz})
	case "band", "beard", "layer", "eye", "garment", "wing", "fan", "plume", "plumage":
		return p.Lay.Dist([3]float64{x, y, z})
	default:
		return 1e9
	}
}

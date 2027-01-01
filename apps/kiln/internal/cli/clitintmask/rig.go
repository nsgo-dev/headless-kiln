package clitintmask

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/autorig"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/basebody"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/garment"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/hairrig"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/garment/scenegarmentref"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenegarments"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneskinweights"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenesubway"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneautorig"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var RigCommand = &cliassemble2.Command{
	Name:    "rig",
	Args:    "<model" + clicore.ModelArgExts + ">",
	Summary: "Fit a humanoid skeleton named for NSGo Game's humanoid roles, or a quadruped, bird, serpent, hexapod or spider one, to an unskinned mesh and weight it by geodesic voxel binding, or transfer, smooth, mirror, clean, limit and normalize skin weights, so kiln retarget and gltfClip animate it; for a skinned humanoid to start from use kiln init -template skinned",
	// The empty extension lets /dev/null through.
	OutExts: []string{".glb", ""},
	Define:  defineRig,
}

type RigResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	// Preview is the -preview image of the skin weights, each bone in its report colour.
	Preview  string `json:"preview,omitempty"`
	Template string `json:"template,omitempty"`
	// BoneMap is the -map-out file naming the fitted bones' roles.
	BoneMap string `json:"boneMap,omitempty"`
	sceneautorig.AutoRigReport
	// Weights summarizes skin weight transfer, smoothing, mirroring, cleaning, limiting and normalization when any weight tool ran.
	Weights *scenelod.SkinWeightReport `json:"weights,omitempty"`
	// Body is the template body -body built in place of the model's own body.
	Body *sceneobject.TemplateBodyReport `json:"body,omitempty"`
	// SpringBones is the chains' springs as the VRMC_springBone extension written into the output, joints and colliders by node index.
	SpringBones json.RawMessage `json:"springBones,omitempty"`
	// FaceBones is what -face-bones added to the head and what it skipped.
	FaceBones *sceneface.FaceBonesReport `json:"faceBones,omitempty"`
	// Shapes are the morph targets -face-shapes added, and Face the landmarks they were placed by.
	Shapes []scenecore3.AddedShape  `json:"shapes,omitempty"`
	Face   *sceneface.FaceLandmarks `json:"face,omitempty"`
	// Remap is what -remap folded into the compact target skeleton.
	Remap *scenelod.SkeletonRemapReport `json:"remap,omitempty"`
}

// landmarkFlag is the repeatable -landmark name=x,y,z flag.
type landmarkFlag map[string][3]float64

func (l *landmarkFlag) String() string {
	if l == nil || len(*l) == 0 {
		return ""
	}
	parts := make([]string, 0, len(*l))
	for _, k := range clicore.SortedKeys(*l) {
		p := (*l)[k]
		parts = append(parts, fmt.Sprintf("%s=%g,%g,%g", k, p[0], p[1], p[2]))
	}
	return strings.Join(parts, " ")
}

func (l *landmarkFlag) Set(s string) error {
	name, val, ok := strings.Cut(s, "=")
	name = strings.TrimSpace(name)
	if !ok || name == "" {
		return fmt.Errorf("want name=x,y,z, got %q", s)
	}
	if !slices.ContainsFunc(autorig.Templates, func(t string) bool { return slices.Contains(autorig.SettableLandmarks(t, autorig.MaxSegments), name) }) {
		return fmt.Errorf("unknown landmark %q (want one of %s; or for a quadruped %s; or another template's, which kiln rig -json lists)", name, strings.Join(autorig.LandmarkNames, ", "), strings.Join(autorig.QuadrupedLandmarkNames, ", "))
	}
	parts := strings.Split(val, ",")
	if len(parts) != 3 {
		return fmt.Errorf("%s: want x,y,z in metres, got %q", name, val)
	}
	var p [3]float64
	for i, part := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("%s: want three finite numbers, got %q", name, val)
		}
		p[i] = v
	}
	if *l == nil {
		*l = landmarkFlag{}
	}
	if _, dup := (*l)[name]; dup {
		return fmt.Errorf("%s is set twice", name)
	}
	(*l)[name] = p
	return nil
}

// bindFlag is the repeatable -bind piece=Bone flag.
type bindFlag map[string]string

func (b *bindFlag) String() string {
	if b == nil {
		return ""
	}
	parts := make([]string, 0, len(*b))
	for _, k := range clicore.SortedKeys(*b) {
		parts = append(parts, k+"="+(*b)[k])
	}
	return strings.Join(parts, " ")
}

func (b *bindFlag) Set(s string) error {
	piece, bone, ok := strings.Cut(s, "=")
	piece, bone = strings.TrimSpace(piece), strings.TrimSpace(bone)
	if !ok || piece == "" || bone == "" {
		return fmt.Errorf("want piece=Bone, got %q", s)
	}
	if *b == nil {
		*b = bindFlag{}
	}
	if _, dup := (*b)[piece]; dup {
		return fmt.Errorf("%s is bound twice", piece)
	}
	(*b)[piece] = bone
	return nil
}

func defineRig(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out, template, up, front, orient          string
		preview, view, chains                     string
		faceBones, mouthLine, faceShapes          string
		bodyFront, bodyBack, bodyOverlay          string
		outfit, outfitFit, clothFrom              string
		transferWeights, mirrorWeights, mirrorDir string
		voxels, limitWeights, smoothWeights       int
		segments                                  int
		mapOut                                    string
		cleanWeights, smoothFactor, mirrorTol     float64
		landmarks                                 landmarkFlag
		rigid                                     string
		bind                                      bindFlag
		asJSON, body, bodyKeep, normalizeWeights  bool
		fingers, noCache                          bool
		bodyTemplate, bodyHands, remapFile        string
		compactHair, compactFingers, compactSkirt bool
		lockWeights, levelsWeights, levelsBones   string
	)
	prevSz := clicore.Size{W: 480, H: 480}
	fs.StringVar(&out, "o", "", "output `file` (.glb) (default out/<name>-rigged.glb); /dev/null fits the skeleton and writes no model, for a look at the landmarks with -json or -preview")
	fs.StringVar(&template, "template", autorig.TemplateHumanoid, "skeleton `template` to fit: humanoid, standing in a T-, A- or I-pose; quadruped, standing on four legs, with a pair of wings when it has them; bird, standing on two legs with its wings spread or folded; serpent, lying along its length; hexapod or spider, standing on six or eight legs splayed from its body; each facing the -front axis")
	fs.IntVar(&segments, "segments", autorig.DefaultSegments, fmt.Sprintf("with -template serpent, the spine bones `N` from the neck to the tail's base (%d-%d)", autorig.MinSegments, autorig.MaxSegments))
	fs.StringVar(&mapOut, "map-out", "", "also write the fitted bones' roles as a boneMap YAML `file`, which the -map flags of kiln clip and kiln retarget take: NSGo Game's humanoid or quadruped profile, or for the other templates a custom profile named for the template whose roles are its bones")
	fs.StringVar(&up, "up", "+y", "`axis` the character stands along in the loaded model, after its format's own frame (an .stl is read Z-up): +x, -x, +y, -y, +z or -z; the output stands along +Y")
	fs.StringVar(&front, "front", "+z", "`axis` the character faces in the loaded model: +x, -x, +y, -y, +z or -z; the output faces +Z")
	fs.Var(&landmarks, "landmark", "place a landmark at `name=x,y,z` metres in the loaded model's frame instead of where the fit finds it: a humanoid's crotch, armpit.L/R, hips, spine, chest, neck, head, headTop, clavicle, shoulder, elbow, wrist, handTip, hip, knee, ankle or toe, a quadruped's pelvis, spine, chest, neck, head, nose, tailBase, tail1, tail2, tailTip, scapula, shoulder, elbow, wrist, frontPaw, frontToe, hip, knee, hock, hindPaw, hindToe, wingRoot, wingElbow, wingWrist or wingTip, limbs with .L or .R (the character's left and right); repeatable")
	fs.StringVar(&rigid, "rigid", autorig.RigidAuto, "`rule` for a figure built of separate solid pieces, such as a mannequin or a robot: auto takes it for one where most shoulders, elbows, hips and knees are cut, and then binds each piece wholly to one bone, blends only a piece that runs across several joints, and moves the joints to the joint balls' centres; on treats any model so; off blends every piece")
	fs.Var(&bind, "bind", "give a piece wholly to one bone, `piece=Bone`: the piece by its number, as the output lists them, or every piece of a node or material by its name; repeatable")
	fs.IntVar(&voxels, "voxels", autorig.DefaultResolution, fmt.Sprintf("voxels `N` along the character's height that the fit and the weights work at (%d-%d)", autorig.MinResolution, autorig.MaxResolution))
	fs.StringVar(&chains, "chains", "auto", "add secondary bone `kinds` to a humanoid, comma-separated, where the mesh has them hanging loose: auto (skirt, when a skirt, robe or coat hangs over much of the thighs, so the legs do not come through it, and hair, when it reaches the shoulders in locks of its own or as a part named hair; not with -body), none, hair (up to seven chains Hair<n>_0, _1 ... under Head down the long locks, two to five segments each, a pigtail or ponytail its own; hair in one piece with the body, or short, has chains of three every eighth of the way round the head but the face, n eighths of a turn from the front toward the character's left, the locks either side of the face only where kiln mesh -toon named the face and skin parts, and Hair9 up a lock standing out from the top, such as an ahoge) and skirt (chains Skirt<n>_0 to _2 down a skirt or dress all round, each under a helper Skirt<n>_root under Hips that kiln clip turns to follow the thighs; -outfit skirt supplies missing sectors from the fitted tiers), for spring tracks to swing; the output carries them as the VRMC_springBone springs kiln clip bakes and kiln vrm exports, kept out of the head, neck, trunk, arms and legs by colliders")
	fs.StringVar(&faceBones, "face-bones", "", "add face bone `kinds` to a humanoid's own head, comma-separated, rigging it or on a model already rigged with Hips and Head: eyes (LeftEye and RightEye at the centres of loose, roughly spherical eyeballs in the front of the head, +Z toward the pupil, each eyeball and the parts lying on it bound wholly to its eye; skipped on a head with its eyes fused into it), jaw (Jaw at the jaw hinge behind and above the mouth's corners, taking Head's weight below the mouth line, fading at the corners and a little under the chin), lids (LeftUpperEyelid to RightLowerEyelid at the eye centres, taking the skin hugging each eyeball above and below it; needs eyes), brows (LeftInnerBrow, LeftOuterBrow, RightInnerBrow and RightOuterBrow over the eyes), cheeks (LeftCheek and RightCheek below and outside the eyes, toward the mouth line) and lips (UpperLip and LowerLip either side of the mouth line, the lower under Jaw when there is one, and LeftLipCorner and RightLipCorner at its ends); each brow, cheek and lip joint takes a soft region of the face's front on its own side, and the brows and cheeks are placed from the eyeballs or by a head's usual proportions. What the head does not show is skipped with a rig-face-bone-skipped warning; kiln vrm maps Jaw and the eyes to its humanoid and aims the eyes by bone, and kiln rigik -look-at turns them")
	fs.StringVar(&faceShapes, "face-shapes", "", "add preset morph target `sets` to a humanoid's face, comma-separated: arkit (ARKit's 52 blend shapes) and visemes (the 15 Oculus viseme_ shapes), generated on the face found on the head as kiln mesh -add-shapes generates them, rigging the model or on one already rigged, whose face is looked for on the side -front names, +z or -z, or without -front the side its skeleton faces, as it stands along +Y")
	fs.StringVar(&mouthLine, "mouth-line", "auto", "with -face-bones jaw, lips or cheeks, the mouth line: auto finds the lips' open seam or the fold between them on the lower face, or `y=<h>` gives its height in metres in the output's frame")
	fs.StringVar(&orient, "orient", "world", "joint rest `axes`: world keeps the world axes; bone turns each joint's +Y along its bone with +Z to the front, as a sculpt's orient: bone")
	fs.StringVar(&preview, "preview", "", "also render the skin weights to PNG `file`: each vertex in the colour of its bones, blended by weight, the colours listed with the bones in -json, so a joint that pulls on the wrong part shows")
	fs.Var(&prevSz, "size", "-preview size `N|WxH`")
	fs.StringVar(&view, "view", "", "look at the -preview from the `preset` front, back, right (or side), left, top, bottom, isometric, dimetric (orthographic) or iso, or from az,el in degrees, instead of the studio camera at 32,22")
	fs.BoolVar(&compactHair, "compact-hair", false, "with hair chains, fit at most five side and back chains without separate cheek or crown chains, and at most four down long locks")
	fs.BoolVar(&compactSkirt, "compact-skirt", false, "with skirt chains, fit four diagonal sectors instead of eight")
	fs.BoolVar(&fingers, "fingers", false, "give a humanoid's hands finger bones, three a finger and thumb as VRM names them, so kiln grip and kiln pose close them: separate fingers each get their own, a mitten or a paw four side by side that close it as a whole; -body brings its own")
	fs.BoolVar(&compactFingers, "compact-fingers", false, "with -body, add only one joint per finger, keeping existing joints")
	fs.BoolVar(&body, "body", false, "replace a humanoid's body with the parts design's template body once rigged: a quad ring loft with the full VRM humanoid skeleton below the face (UpperChest, fifteen finger bones a hand and the toes), its skin a flat colour; the model's skin it replaces goes, its clothing stays as shells weighted to the body near it, and the body's faces under the clothing go. The model needs the toon parts kiln mesh -toon names")
	fs.StringVar(&bodyTemplate, "body-template", basebody.TemplateAnimeFemale, "with -body, the body `template` to build: "+strings.Join(basebody.Templates, " or "))
	fs.BoolVar(&bodyKeep, "body-keep-surface", false, "with -body, keep the model's own textured skin and clothing: the fitted body lends them its skeleton (UpperChest, fingers, toes) and weights, the skin taking them where it lies on the body, and adds no surface of its own; not with -outfit or -cloth-from")
	fs.StringVar(&bodyHands, "body-hands", sceneassembly.HandsModel, "with -body-keep-surface, `hands` "+sceneassembly.HandsModel+" keeps the model's own hands, and "+sceneassembly.HandsTemplate+" replaces its bare hands from the wrist on with the template body's, their fingers apart on their own bones, welded to the model's wrist and painted from its texture where its hand lay")
	fs.StringVar(&bodyFront, "body-front", "", "with -body, fit the body's visible skin to the concept's front view, image `file`, as the model stands in it")
	fs.StringVar(&bodyBack, "body-back", "", "with -body, fit the body's visible skin to the concept's back view, image `file`, too; -body-front and -body-back go together")
	fs.StringVar(&bodyOverlay, "body-overlay", "", "with -body-front, also write the visible skin's comparison with the concept's to `prefix`-front.png and -back.png: grey where both show skin, red where only the model does, blue where only the concept does")
	fs.StringVar(&outfit, "outfit", "", "experimental, opt-in: with -body, build the outfit from the garment library's `pieces`, comma-separated, fitted to the body and, with -body-front, the concept, in place of the model's clothing: "+strings.Join(garment.Pieces, ", ")+"; "+scenegarments.PieceGenerated+" keeps the model's clothing that lies away from every piece built. The body's faces under the opaque pieces go; the skirt hangs from the Skirt chains, the boots, cuffs, buttons, brooch, bow and bracelet each wholly from one bone. With -body-overlay, the outfit's comparison with the concept's clothing goes to prefix-outfit-front.png and -back.png")
	fs.StringVar(&clothFrom, "cloth-from", "", "with -body, `mode` "+sceneobject.ClothFromMesh+" rebuilds the model's own clothing as clean cel clothing: shards dropped, its shading smoothed and the texture redrawn in flat colours with clean trim lines; not with -outfit")
	fs.StringVar(&outfitFit, "outfit-fit", "", "with -outfit, `mode` "+scenegarmentref.OutfitFitMesh+" fits the pieces to the model's own clothing before it goes: each takes the clothing's volume, hems, folds and sizes, and keeps its own clean mesh, UVs and flat colours")
	fs.StringVar(&transferWeights, "transfer-weights", "", "transfer skeleton and vertex skin weights from a rigged `source.glb` (.glb, .gltf, .fbx, .usda, .usdc, .usdz, .dae or .blend) onto the input mesh by nearest-surface barycentric interpolation, skipping auto-rigging")
	fs.IntVar(&limitWeights, "limit-weights", 0, "keep at most `N` bone influences per vertex (1-4; 4 for glTF/game engines) and renormalize the remaining weights to 1.0")
	fs.Float64Var(&cleanWeights, "clean-weights", 0, "drop bone influences strictly below `threshold` (0-1) while preserving each vertex's strongest influence, then renormalize to 1.0; to repair a broken skin or quantize its weights use kiln meshskinfix")
	fs.BoolVar(&normalizeWeights, "normalize-weights", false, "ensure every skinned vertex's weights sum strictly to 1.0, assigning zero-weight vertices to joint 0")
	fs.IntVar(&smoothWeights, "smooth-weights", 0, "run `iterations` passes of Laplacian smoothing on vertex skin weights across mesh neighbors, keeping the top 4 influences normalized to 1.0")
	fs.Float64Var(&smoothFactor, "smooth-factor", 0.5, "blend `factor` (0-1) per iteration for -smooth-weights")
	fs.StringVar(&lockWeights, "lock-weights", "", "keep the skin weights of these `bones`, comma-separated, as Blender's vertex group locks do: -levels-weights, -smooth-weights, -clean-weights, -limit-weights and -normalize-weights leave them as they are and share only the rest among the other bones (-mirror-weights still rewrites them), and -json counts in lockConflicts the vertices where that could not hold")
	fs.StringVar(&levelsWeights, "levels-weights", "", "run Blender's Levels on the skin weights, `offset,gain`: each influence of a -levels-bones bone becomes weight*gain + offset, clamped to [0, 1], on the vertices it already influences, before the other weight tools run")
	fs.StringVar(&levelsBones, "levels-bones", "", "the `bones`, comma-separated, that -levels-weights changes, keeping their new weights while the other unlocked bones take up the rest (default every unlocked bone)")
	fs.StringVar(&mirrorWeights, "mirror-weights", "", "symmetrize skin weights across `axis` (x, y or z), as Blender's Symmetrize with X-Mirror: each target vertex copies the source vertex at its mirrored rest position, else the nearest point of the source surface, with L/R bones swapped (humanoid roles, .L/.R, _L/_R, Left/Right); centre-line vertices average each bone with its partner, and -json lists the vertices without an exact mirror")
	fs.StringVar(&mirrorDir, "mirror-dir", "+to-", "mirror `direction` for -mirror-weights: +to- copies from positive to negative side, -to+ from negative to positive")
	fs.Float64Var(&mirrorTol, "mirror-tolerance", scenelod.DefaultMirrorTolerance, "with -mirror-weights, the `distance` in metres within which a mirrored position matches a source vertex, and the half-width of the centre line")
	fs.StringVar(&remapFile, "remap", "", "remap the skeleton and deterministically fold vertex skin weights onto a compact target hierarchy described by a YAML `file` (see kiln spec rigremap), preserving separate primitives, materials and facial morph targets")
	fs.BoolVar(&noCache, "no-cache", false, "fit the model afresh instead of reusing what an earlier run found on it with the same flags but for -bind, -fingers and the -preview")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("rig takes one model file, got %d arguments", len(args))
		}
		if !slices.Contains(autorig.Templates, template) {
			return clicore.Usagef("-template must be %s, got %q", strings.Join(autorig.Templates, ", "), template)
		}
		if clicore.FlagSet(fs, "segments") && template != autorig.TemplateSerpent {
			return clicore.Usagef("-segments needs -template serpent")
		}
		names := autorig.SettableLandmarks(template, segments)
		if names == nil {
			return clicore.Usagef("-segments must be %d to %d, got %d", autorig.MinSegments, autorig.MaxSegments, segments)
		}
		if mapOut != "" {
			if ext := strings.ToLower(filepath.Ext(mapOut)); ext != ".yaml" && ext != ".yml" {
				return clicore.Usagef("-map-out %q must end with .yaml", mapOut)
			}
			if transferWeights != "" {
				return clicore.Usagef("-map-out names the roles of the skeleton kiln rig fits, so it does not go with -transfer-weights")
			}
			if remapFile != "" {
				return clicore.Usagef("-map-out names the roles of the skeleton kiln rig fits, so it does not go with -remap")
			}
		}
		for _, name := range clicore.SortedKeys(landmarks) {
			if !slices.Contains(names, name) {
				return clicore.Usagef("-landmark %s is not a %s landmark (want one of %s)", name, template, strings.Join(names, ", "))
			}
		}
		if !slices.Contains(autorig.RigidModes, rigid) {
			return clicore.Usagef("-rigid must be %s, got %q", strings.Join(autorig.RigidModes, ", "), rigid)
		}
		if (clicore.FlagSet(fs, "rigid") || len(bind) > 0) && transferWeights != "" {
			return clicore.Usagef("-rigid and -bind steer the weights kiln rig makes, so they do not go with -transfer-weights")
		}
		boneNames := autorig.TemplateBonesN(template, segments)
		for _, piece := range clicore.SortedKeys(bind) {
			if !slices.ContainsFunc(boneNames, func(b autorig.BoneSpec) bool { return b.Name == bind[piece] }) {
				var known []string
				for _, b := range boneNames {
					known = append(known, b.Name)
				}
				return clicore.Usagef("-bind %s=%s: no such %s bone (want one of %s)", piece, bind[piece], template, strings.Join(known, ", "))
			}
		}
		var chainKinds []string
		autoSkirt, autoHair := false, false
		switch strings.TrimSpace(chains) {
		case "", "none":
		case "auto":
			// -body builds its own clothing, whose chains it is told of.
			autoSkirt = template == autorig.TemplateHumanoid && !body
			autoHair = autoSkirt && remapFile == ""
		default:
			if template != autorig.TemplateHumanoid {
				return clicore.Usagef("-chains needs -template humanoid")
			}
			for _, k := range strings.Split(chains, ",") {
				k = strings.TrimSpace(k)
				if !slices.Contains(autorig.ChainKinds, k) {
					return clicore.Usagef("-chains takes auto, none, or %s, got %q", strings.Join(autorig.ChainKinds, " and "), k)
				}
				if !slices.Contains(chainKinds, k) {
					chainKinds = append(chainKinds, k)
				}
			}
		}
		var faceKinds []string
		var mouthY *float64
		if faceBones != "" {
			if template != autorig.TemplateHumanoid {
				return clicore.Usagef("-face-bones needs -template humanoid")
			}
			for _, k := range strings.Split(faceBones, ",") {
				k = strings.TrimSpace(k)
				if !slices.Contains(sceneface.FaceBoneKinds, k) {
					return clicore.Usagef("-face-bones takes %s, got %q", strings.Join(sceneface.FaceBoneKinds, ", "), k)
				}
				if !slices.Contains(faceKinds, k) {
					faceKinds = append(faceKinds, k)
				}
			}
			if slices.Contains(faceKinds, sceneface.FaceBoneLids) && !slices.Contains(faceKinds, sceneface.FaceBoneEyes) {
				return clicore.Usagef("-face-bones lids pivot at the eyes, so they need eyes too")
			}
		}
		if mouthLine != "auto" {
			if !slices.Contains(faceKinds, sceneface.FaceBoneJaw) && !slices.Contains(faceKinds, sceneface.FaceBoneLips) && !slices.Contains(faceKinds, sceneface.FaceBoneCheeks) {
				return clicore.Usagef("-mouth-line places the jaw, the lips and the cheeks, so it needs -face-bones jaw, lips or cheeks")
			}
			v, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimPrefix(mouthLine, "y=")), 64)
			if !strings.HasPrefix(mouthLine, "y=") || err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				return clicore.Usagef("-mouth-line takes auto or y=<height>, got %q", mouthLine)
			}
			mouthY = &v
		}
		var shapeSets []string
		if faceShapes != "" {
			if template != autorig.TemplateHumanoid {
				return clicore.Usagef("-face-shapes needs -template humanoid")
			}
			for _, k := range strings.Split(faceShapes, ",") {
				k = strings.TrimSpace(k)
				if !slices.Contains(rigShapeSets, k) {
					return clicore.Usagef("-face-shapes takes %s, got %q", strings.Join(rigShapeSets, " and "), k)
				}
				if !slices.Contains(shapeSets, k) {
					shapeSets = append(shapeSets, k)
				}
			}
		}
		if orient != "world" && orient != "bone" {
			return clicore.Usagef("-orient must be world or bone, got %q", orient)
		}
		var viewPreset string
		if (bodyFront != "") != (bodyBack != "") {
			return clicore.Usagef("-body-front and -body-back go together")
		}
		if bodyOverlay != "" && bodyFront == "" {
			return clicore.Usagef("-body-overlay compares the body with the concept, so it needs -body-front and -body-back")
		}
		if bodyFront != "" && !body {
			return clicore.Usagef("-body-front and -body-back fit the template body, so they need -body")
		}
		if bodyKeep && (!body || outfit != "" || clothFrom != "") {
			return clicore.Usagef("-body-keep-surface needs -body, and takes neither -outfit nor -cloth-from")
		}
		if bodyHands != sceneassembly.HandsModel && bodyHands != sceneassembly.HandsTemplate {
			return clicore.Usagef("-body-hands must be %s or %s, got %q", sceneassembly.HandsModel, sceneassembly.HandsTemplate, bodyHands)
		}
		if bodyHands == sceneassembly.HandsTemplate && !bodyKeep {
			return clicore.Usagef("-body-hands %s needs -body-keep-surface", sceneassembly.HandsTemplate)
		}
		if fingers && (template != autorig.TemplateHumanoid || body) {
			return clicore.Usagef("-fingers fits finger bones to a humanoid's own hands, so it takes neither another -template nor -body")
		}
		if compactFingers && !body {
			return clicore.Usagef("-compact-fingers needs -body")
		}
		if compactHair && !slices.Contains(chainKinds, autorig.ChainHair) {
			return clicore.Usagef("-compact-hair needs hair in -chains")
		}
		skirtChains := slices.Contains(chainKinds, autorig.ChainSkirt)
		if compactSkirt && !skirtChains {
			return clicore.Usagef("-compact-skirt needs skirt in -chains")
		}
		var pieces []string
		if outfit != "" {
			if !body {
				return clicore.Usagef("-outfit dresses the template body, so it needs -body")
			}
			for _, p := range strings.Split(outfit, ",") {
				p = strings.TrimSpace(p)
				if !slices.Contains(garment.Pieces, p) && p != scenegarments.PieceGenerated {
					return clicore.Usagef("-outfit takes %s or %s, got %q", strings.Join(garment.Pieces, ", "), scenegarments.PieceGenerated, p)
				}
				if !slices.Contains(pieces, p) {
					pieces = append(pieces, p)
				}
			}
		}
		if outfitFit != "" && (outfit == "" || outfitFit != scenegarmentref.OutfitFitMesh) {
			return clicore.Usagef("-outfit-fit takes %s, with -outfit; got %q", scenegarmentref.OutfitFitMesh, outfitFit)
		}
		if clothFrom != "" && (!body || outfit != "" || clothFrom != sceneobject.ClothFromMesh) {
			return clicore.Usagef("-cloth-from takes %s, with -body and without -outfit; got %q", sceneobject.ClothFromMesh, clothFrom)
		}
		if body && template != autorig.TemplateHumanoid {
			return clicore.Usagef("-body builds a humanoid's body, so it needs -template humanoid")
		}
		if !basebody.ValidTemplate(bodyTemplate) {
			return clicore.Usagef("-body-template must be %s, got %q", strings.Join(basebody.Templates, " or "), bodyTemplate)
		}
		if clicore.FlagSet(fs, "body-template") && !body {
			return clicore.Usagef("-body-template chooses the template body, so it needs -body")
		}
		if transferWeights != "" {
			switch strings.ToLower(filepath.Ext(transferWeights)) {
			case ".glb", ".gltf", ".fbx", ".usda", ".usdc", ".usdz", ".usd", ".dae", ".blend":
			default:
				return clicore.Usagef("-transfer-weights takes a .glb, .gltf, .fbx, .usda, .usdc, .usdz, .dae or .blend model, got %q", transferWeights)
			}
			if body {
				return clicore.Usagef("-transfer-weights cannot be combined with -body")
			}
		}
		if limitWeights < 0 || limitWeights > 4 {
			return clicore.Usagef("-limit-weights must be 1 to 4, got %d", limitWeights)
		}
		if math.IsNaN(cleanWeights) || math.IsInf(cleanWeights, 0) || cleanWeights < 0 || cleanWeights > 1 {
			return clicore.Usagef("-clean-weights must be in [0, 1], got %g", cleanWeights)
		}
		if smoothWeights < 0 {
			return clicore.Usagef("-smooth-weights must be >= 0, got %d", smoothWeights)
		}
		if math.IsNaN(smoothFactor) || math.IsInf(smoothFactor, 0) || smoothFactor < 0 || smoothFactor > 1 {
			return clicore.Usagef("-smooth-factor must be in [0, 1], got %g", smoothFactor)
		}
		if mirrorWeights != "" {
			switch strings.ToLower(strings.TrimSpace(mirrorWeights)) {
			case "x", "y", "z":
			default:
				return clicore.Usagef("-mirror-weights must be x, y or z, got %q", mirrorWeights)
			}
		}
		locked, err := climesh.ParseListFlag("-lock-weights", lockWeights)
		if err != nil {
			return err
		}
		lvBones, err := climesh.ParseListFlag("-levels-bones", levelsBones)
		if err != nil {
			return err
		}
		levelsOffset, levelsGain := 0.0, 1.0
		if levelsWeights != "" {
			parts := strings.Split(levelsWeights, ",")
			var err1, err2 error
			if len(parts) == 2 {
				levelsOffset, err1 = strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
				levelsGain, err2 = strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
			}
			if len(parts) != 2 || err1 != nil || err2 != nil {
				return clicore.Usagef("-levels-weights takes offset,gain, got %q", levelsWeights)
			}
			if math.IsNaN(levelsOffset) || levelsOffset < -1 || levelsOffset > 1 {
				return clicore.Usagef("-levels-weights offset must be in [-1, 1], got %g", levelsOffset)
			}
			if math.IsNaN(levelsGain) || math.IsInf(levelsGain, 0) || levelsGain < 0 {
				return clicore.Usagef("-levels-weights gain must be finite and >= 0, got %g", levelsGain)
			}
		} else if len(lvBones) > 0 {
			return clicore.Usagef("-levels-bones needs -levels-weights")
		}
		if mirrorDir != "+to-" && mirrorDir != "-to+" {
			return clicore.Usagef("-mirror-dir must be +to- or -to+, got %q", mirrorDir)
		}
		if math.IsNaN(mirrorTol) || math.IsInf(mirrorTol, 0) || mirrorTol <= 0 {
			return clicore.Usagef("-mirror-tolerance must be finite and > 0, got %g", mirrorTol)
		}
		viewAz, viewEl := float32(32), float32(22)
		if view != "" {
			if preview == "" {
				return clicore.Usagef("-view turns the -preview, so it needs -preview <file>")
			}
			var err error
			if viewPreset, viewAz, viewEl, err = clibakemaps.ParseSculptView(view); err != nil {
				return err
			}
		}
		if preview != "" && !strings.EqualFold(filepath.Ext(preview), ".png") {
			return clicore.Usagef("-preview %q must end with .png", preview)
		}
		if voxels < autorig.MinResolution || voxels > autorig.MaxResolution {
			return clicore.Usagef("-voxels must be %d to %d, got %d", autorig.MinResolution, autorig.MaxResolution, voxels)
		}
		if _, err := sceneautorig.RigTurn(up, front); err != nil {
			return clicore.Usagef("%v", err)
		}
		inPath := args[0]
		if !clicore.IsMeshModel(inPath) {
			return clicore.Usagef("rig takes a model file (%s), got %q", clicore.ModelArgExts, inPath)
		}
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if out == "" {
			out = filepath.Join("out", stem+"-rigged.glb")
		}
		look := out == "/dev/null" || out == os.DevNull
		if !look && !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}
		abs, err := filepath.Abs(inPath)
		if err != nil {
			return err
		}
		if _, err := os.Stat(abs); err != nil {
			return err
		}
		dir := filepath.Dir(abs)
		id := clicore.SanitizeFilePart(stem)
		fsys, name, err := climesh.ModelDirFS(abs)
		if err != nil {
			return err
		}
		wrapper := filepath.Join(dir, "_kiln_rig_wrapper.scene.yaml")
		sc, ds, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML(id, id, name), scenecore2.LoadOptions{FS: fsys})
		ds = scenecore4.WrappedModelDiagnostics(wrapper, inPath, ds)
		if err != nil && sc == nil {
			return err
		}
		doc := RigResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "rig", Diagnostics: ds}, Input: inPath, Template: template}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		var remapSpec scenelod.SkeletonRemapSpec
		if remapFile != "" {
			var err error
			if remapSpec, err = scenelod.ParseSkeletonRemapFile(remapFile); err != nil {
				return a.Fail(asJSON, &doc, &doc.JSONResult, err)
			}
		}
		hasWeightOp := transferWeights != "" || limitWeights > 0 || cleanWeights > 0 || normalizeWeights || smoothWeights > 0 || mirrorWeights != "" || levelsWeights != ""
		if len(locked) > 0 && !hasWeightOp {
			return clicore.Usagef("-lock-weights needs a weight tool: -levels-weights, -smooth-weights, -clean-weights, -limit-weights or -normalize-weights")
		}
		// A new skeleton leaves the nodes the model's own clips move with nothing to draw.
		lost := scenefbx.ModelRig(sc.Built)
		var weightRep scenelod.SkinWeightReport
		var rep sceneautorig.AutoRigReport
		ranAutoRig := false
		rawRemapOnly := false
		switch {
		case transferWeights != "":
			srcAbs, err := filepath.Abs(transferWeights)
			if err != nil {
				return err
			}
			if _, err := os.Stat(srcAbs); err != nil {
				return err
			}
			srcDir := filepath.Dir(srcAbs)
			srcStem := strings.TrimSuffix(filepath.Base(srcAbs), filepath.Ext(srcAbs))
			srcID := clicore.SanitizeFilePart(srcStem)
			srcFS, srcName, err := climesh.ModelDirFS(srcAbs)
			if err != nil {
				return err
			}
			srcWrapper := filepath.Join(srcDir, "_kiln_rig_src_wrapper.scene.yaml")
			srcScene, srcDS, err := sceneclothedit1.LoadBytes(srcWrapper, scenecore8.WrapModelYAML(srcID, srcID, srcName), scenecore2.LoadOptions{FS: srcFS})
			srcDS = scenecore4.WrappedModelDiagnostics(srcWrapper, transferWeights, srcDS)
			if err != nil && srcScene == nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, srcDS...)
			if diag.HasErrors(srcDS) || srcScene == nil || srcScene.Built == nil {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			transferred, wrep, err := sceneface.TransferSkinWeights(srcScene.Built, sc.Built, scenelod.TransferWeightsOptions{})
			if err != nil {
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeRigFitFailed, Stage: diag.StageMesh, File: inPath, Message: err.Error(), Fix: "pass a rigged .glb, .gltf, .fbx, .usda, .usdc, .usdz or .dae model to -transfer-weights"})
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			sc.Built = transferred
			weightRep.Merge(wrep)
			doc.Template = ""
		case scenelod.HasSkin(sc.Built) && (hasWeightOp || len(faceKinds) > 0 || len(shapeSets) > 0 || remapFile != ""):
			// Input is already skinned and weight tools, face bones, face shapes or skeleton remap were requested: edit it in place.
			doc.Template = ""
			rawRemapOnly = remapFile != "" && !hasWeightOp && len(faceKinds) == 0 && len(shapeSets) == 0 && !body && strings.EqualFold(filepath.Ext(abs), ".glb")
		default:
			if !scenelod.HasSkin(sc.Built) {
				if d, off := rigFrame(sc.Built, inPath, template, up, front); off {
					doc.Diagnostics = append(doc.Diagnostics, d)
					return a.Finish(asJSON, &doc, &doc.JSONResult)
				}
			}
			// A replacement skirt needs chains fitted to its own hem, not to the discarded source garment.
			if skirtChains && slices.Contains(pieces, garment.PieceSkirt) && !slices.Contains(pieces, scenegarments.PieceGenerated) {
				chainKinds = slices.DeleteFunc(chainKinds, func(k string) bool { return k == autorig.ChainSkirt })
			}
			var partNames *autorig.PartNames
			if raw, err := os.ReadFile(abs); err == nil && strings.EqualFold(filepath.Ext(abs), ".glb") {
				partNames = sceneautorig.ReadPartNames(raw)
			}
			var fits autorig.Store
			if !noCache {
				fits = keptFits{}
			}
			var err error
			rep, err = sceneassembly.AutoRig(sc, id, sceneautorig.AutoRigOptions{Template: template, Up: up, Front: front, Resolution: voxels, Segments: serpentSegments(template, segments), Landmarks: landmarks, OrientBone: orient == "bone", Chains: chainKinds, AutoSkirt: autoSkirt, Fingers: fingers, CompactSkirt: compactSkirt, CompactHair: compactHair, LooseHair: !body && remapFile == "", Rigid: rigid, Bind: bind, PartNames: partNames, Store: fits})
			doc.AutoRigReport = rep
			if err != nil {
				fix := "set the landmarks the fit could not find with -landmark name=x,y,z"
				if len(bind) > 0 && strings.Contains(err.Error(), "bind") {
					fix = "name a piece by its number in the pieces kiln rig -rigid on -json lists, or by its node or material"
				}
				if errors.Is(err, sceneautorig.ErrAlreadySkinned) {
					fix = "kiln rig binds an unskinned mesh; retarget the model's own skeleton with kiln retarget, edit its weights with -levels-weights/-smooth-weights/-clean-weights/-limit-weights/-mirror-weights/-normalize-weights, or write its rest pose with kiln mesh -o <file>.obj and rig that"
				}
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeRigFitFailed, Stage: diag.StageMesh, File: inPath, Message: err.Error(), Fix: fix})
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			ranAutoRig = true
			for _, w := range rep.Warnings {
				d := diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeRigLandmarkEstimated, Stage: diag.StageMesh, File: inPath, Message: w.Message, Fix: "check the joints in a render, and set any that are off with -landmark name=x,y,z"}
				if len(w.Landmarks) > 0 {
					d.Field = "landmark." + w.Landmarks[0]
				}
				if w.Kind == "orientation" {
					d.Code, d.Fix = diag.CodeRigOrientationSuspect, "pass the axis the character faces with -front (and stands along with -up)"
				}
				doc.Diagnostics = append(doc.Diagnostics, d)
			}
			if len(rep.DroppedLODs) > 0 {
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeExportAttributeDropped, Stage: diag.StageExport, File: inPath,
					Message: fmt.Sprintf("the coarser LOD levels of %s are dropped, since a skinned part has none", strings.Join(rep.DroppedLODs, ", ")),
					Fix:     "rebuild the LOD chain from the rigged model with kiln mesh -lods"})
			}
			if body {
				br, err := addRigBody(sc, rep, bodyFront, bodyBack, sceneassembly.TemplateBodyOptions{Template: bodyTemplate, Outfit: pieces, OutfitFit: outfitFit, ClothFrom: clothFrom, SkirtChains: skirtChains, CompactSkirt: compactSkirt, CompactFingers: compactFingers, KeepSurface: bodyKeep, TemplateHands: bodyHands == sceneassembly.HandsTemplate})
				if err != nil {
					doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeRigFitFailed, Stage: diag.StageMesh, File: inPath, Message: err.Error(), Fix: "check the rig's landmarks in a -preview, and set any that are off with -landmark name=x,y,z"})
					return a.Finish(asJSON, &doc, &doc.JSONResult)
				}
				doc.Body = br
				doc.Chains = append(doc.Chains, br.AddedChains...)
				if bodyOverlay != "" && br.Fit != nil {
					for i, v := range []string{"front", "back"} {
						if err := climesh.WritePNGFile(bodyOverlay+"-"+v+".png", br.Overlays[i]); err != nil {
							return err
						}
						if br.Outfit != nil && br.OutfitOverlays[i] != nil {
							if err := climesh.WritePNGFile(bodyOverlay+"-outfit-"+v+".png", br.OutfitOverlays[i]); err != nil {
								return err
							}
						}
					}
				}
				doc.AutoRigReport.Bones = appendBodyBones(doc.AutoRigReport.Bones, sc)
			}
		}
		if transferWeights != "" || ranAutoRig {
			doc.Diagnostics = append(doc.Diagnostics, lost.Dropped(inPath, "rig, which binds the meshes to a new skeleton,", "animate the new skeleton, or put a rigged model's clips on it with kiln retarget")...)
		}
		if len(faceKinds) > 0 {
			fr, err := sceneface.AddFaceBones(sc.Built, sceneface.FaceBonesOptions{Kinds: faceKinds, MouthLine: mouthY})
			if err != nil {
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeRigFitFailed, Stage: diag.StageMesh, File: inPath, Message: err.Error(), Fix: "rig the model as a humanoid with kiln rig first, and rename any node a face joint takes"})
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			doc.FaceBones = fr
			for _, sk := range fr.Skipped {
				fix := "add the part the head lacks, or leave the kind out of -face-bones"
				switch sk.Kind {
				case sceneface.FaceBoneJaw:
					fix = "give the mouth line with -mouth-line y=<height>"
				case sceneface.FaceBoneCheeks:
					fix = "give -mouth-line a height between the chin and the eyes, or leave it at auto"
				case sceneface.FaceBoneEyes:
					fix = "model the eyeballs as separate closed spheres, or aim the eyes by expression"
				}
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeRigFaceBoneSkipped, Stage: diag.StageMesh, File: inPath, Field: "face-bones." + sk.Kind, Message: fmt.Sprintf("%s skipped: %s", sk.Kind, sk.Reason), Fix: fix})
			}
			if ranAutoRig {
				doc.AutoRigReport.Bones = appendBodyBones(doc.AutoRigReport.Bones, sc)
			} else {
				doc.Bones = sceneskinweights.SkinBonesSummary(sc.Built)
			}
		}
		if len(shapeSets) > 0 {
			// kiln rig turns the characters it rigs to face +Z, but a model that came skinned keeps its own facing, which -front or else its skeleton names.
			faceFront := 1.0
			if !ranAutoRig {
				switch strings.ToLower(front) {
				case "+z", "":
					// Without -front the skeleton tells, when it does.
					if f := sceneface.SkeletonFront(sc.Built); f != 0 && !clicore.FlagSet(fs, "front") {
						faceFront = f
					}
				case "-z":
					faceFront = -1
				default:
					doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeRigFitFailed, Stage: diag.StageMesh, File: inPath, Field: "face-shapes", Message: fmt.Sprintf("-face-shapes on a skinned model looks for the face along +z or -z, but -front is %s", front), Fix: "stand the model along +Y and pass the side it faces with -front +z or -front -z"})
					return a.Finish(asJSON, &doc, &doc.JSONResult)
				}
			}
			added, face, err := sceneface.AddRiggedFaceShapes(sc.Built, shapeSets, faceFront)
			if err != nil {
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeRigFitFailed, Stage: diag.StageMesh, File: inPath, Field: "face-shapes", Message: err.Error(), Fix: "stand the character along -up facing -front with its head clear of its hair, so kiln finds its face"})
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			doc.Shapes, doc.Face = added, face
			doc.Diagnostics = append(doc.Diagnostics, climesh.FaceShapeDiagnostics(inPath, "-face-shapes", added, face)...)
			if !ranAutoRig && doc.Bones == nil {
				doc.Bones = sceneskinweights.SkinBonesSummary(sc.Built)
			}
			if face != nil && face.Painted != nil {
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeShapePaintedFace, Stage: diag.StageMesh, File: inPath, Field: "face-shapes",
					Message: fmt.Sprintf("the face's eyes and mouth are painted on it (skin %s); -face-shapes %s moves only the surface under them, so eyeBlink and the mouth shapes close and open them only as far as its vertices move", face.Painted.Skin, strings.Join(shapeSets, ",")),
					Fix:     "add the shapes with kiln mesh -add-shapes vrm," + strings.Join(shapeSets, ",") + " instead, which draws lids and a mouth over the painted features for these sets to close and open"})
			}
		}
		if hasWeightOp {
			if levelsWeights != "" {
				wr, err := scenelod.LevelSkinWeights(sc.Built, levelsOffset, levelsGain, lvBones, locked)
				if err != nil {
					doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeRigFitFailed, Stage: diag.StageMesh, File: inPath, Message: err.Error(), Fix: "name bones the model's skeleton has; -json lists them"})
					return a.Finish(asJSON, &doc, &doc.JSONResult)
				}
				weightRep.Merge(wr)
			}
			if smoothWeights > 0 {
				wr, err := scenelod.SmoothSkinWeightsLocked(sc.Built, smoothWeights, smoothFactor, locked)
				if err != nil {
					doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeRigFitFailed, Stage: diag.StageMesh, File: inPath, Message: err.Error()})
					return a.Finish(asJSON, &doc, &doc.JSONResult)
				}
				weightRep.Merge(wr)
			}
			if mirrorWeights != "" {
				wr, err := sceneskinweights.MirrorSkinWeights(sc.Built, scenelod.MirrorWeightsOptions{
					Axis:      mirrorWeights,
					Dir:       mirrorDir,
					Tolerance: mirrorTol,
					Partners: func(names []string) []int {
						p, _ := animclipedit.MirrorJointPartners(names)
						return p
					},
				})
				if err != nil {
					doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeRigFitFailed, Stage: diag.StageMesh, File: inPath, Message: err.Error()})
					return a.Finish(asJSON, &doc, &doc.JSONResult)
				}
				weightRep.Merge(wr)
			}
			if cleanWeights > 0 {
				wr, err := scenelod.CleanSkinWeightsLocked(sc.Built, cleanWeights, locked)
				if err != nil {
					doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeRigFitFailed, Stage: diag.StageMesh, File: inPath, Message: err.Error()})
					return a.Finish(asJSON, &doc, &doc.JSONResult)
				}
				weightRep.Merge(wr)
			}
			if limitWeights > 0 {
				wr, err := scenelod.LimitSkinWeightsLocked(sc.Built, limitWeights, locked)
				if err != nil {
					doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeRigFitFailed, Stage: diag.StageMesh, File: inPath, Message: err.Error()})
					return a.Finish(asJSON, &doc, &doc.JSONResult)
				}
				weightRep.Merge(wr)
			}
			if normalizeWeights {
				wr, err := scenelod.NormalizeSkinWeightsLocked(sc.Built, locked)
				if err != nil {
					doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeRigFitFailed, Stage: diag.StageMesh, File: inPath, Message: err.Error()})
					return a.Finish(asJSON, &doc, &doc.JSONResult)
				}
				weightRep.Merge(wr)
			}
			doc.Weights = &weightRep
			if !ranAutoRig {
				doc.Bones = sceneskinweights.SkinBonesSummary(sc.Built)
			}
			doc.Vertices = weightRep.Vertices
			doc.MaxInfluences = weightRep.MaxInfluences
		}
		var data []byte
		if rawRemapOnly {
			var err error
			data, err = os.ReadFile(abs)
			if err != nil {
				return a.Fail(asJSON, &doc, &doc.JSONResult, err)
			}
		} else {
			var anims []scenemodel.GLBAnimation
			if transferWeights == "" && !ranAutoRig {
				anims = scenefbx.ModelAnimations(sc.Built)
			}
			var err error
			data, err = sceneexportglb.EncodeGLBFull(sc.Built, anims)
			if err != nil {
				return a.Fail(asJSON, &doc, &doc.JSONResult, err)
			}
			if rep.LooseHair && (autoHair || slices.Contains(chainKinds, autorig.ChainHair)) {
				haired, hsc, err := rigHair(data, id, inPath, &doc, hairrig.Options{Long: autoHair, Compact: compactHair, AlongBones: orient == "bone", Influences: limitWeights})
				if err != nil {
					return a.Fail(asJSON, &doc, &doc.JSONResult, err)
				}
				if haired != nil {
					data, sc, wrapper = haired, hsc, hairWrapper
				}
			}
			doc.Diagnostics = append(doc.Diagnostics, scenecore4.WrappedModelDiagnostics(wrapper, inPath, scenesubway.SkinCheckDiagnostics(sc))...)
		}
		if len(doc.Chains) > 0 && doc.SpringBones == nil && remapFile == "" {
			// The chains go into the file as VRMC_springBone, so kiln clip, kiln vrm and NSGo Game's spring bones all read the one setup rather than fitting their own.
			var gd *gltf.Document
			if gd, err = modelfile.Load(data, nil); err == nil {
				if doc.SpringBones, err = animbvh.AutoSpringSetup(gd, nil); err == nil && doc.SpringBones != nil {
					data, err = scenecore4.SetGLBExtension(data, gltf.ExtVRMCSpringBone, doc.SpringBones)
				}
			}
			if err != nil {
				return a.Fail(asJSON, &doc, &doc.JSONResult, err)
			}
		}
		if remapFile != "" {
			remapped, rrep, err := scenelod.RemapSkeletonGLB(data, remapSpec)
			if err != nil {
				return a.Fail(asJSON, &doc, &doc.JSONResult, err)
			}
			data = remapped
			doc.Remap = &rrep
			doc.Bones = remappedAutoRigBones(rrep.Bones)
			doc.Vertices = rrep.Vertices
			doc.MaxInfluences = rrep.MaxInfluences
			doc.Chains = nil
			doc.SpringBones = nil
			if preview != "" {
				memFS := fstest.MapFS{"remapped.glb": &fstest.MapFile{Data: data}}
				if rsc, _, err := sceneclothedit1.LoadBytes("_kiln_rig_remap_preview.scene.yaml", scenecore8.WrapModelYAML(id, id, "remapped.glb"), scenecore2.LoadOptions{FS: memFS}); err == nil && rsc != nil && rsc.Built != nil {
					sc = rsc
				}
			}
		}
		if look {
			out = "no model written"
		} else {
			if err := mediaexr.WriteFile(out, data); err != nil {
				return a.Fail(asJSON, &doc, &doc.JSONResult, err)
			}
			doc.Output = out
		}
		if mapOut != "" {
			if !ranAutoRig {
				doc.Error = "-map-out names the roles of the skeleton kiln rig fits, and this model was skinned already"
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			data, err := anim3d.EncodeBoneMap(rigBoneMap(template, doc.Bones))
			if err == nil {
				err = mediaexr.WriteFile(mapOut, data)
			}
			if err != nil {
				return a.Fail(asJSON, &doc, &doc.JSONResult, err)
			}
			doc.BoneMap = mapOut
		}
		if preview != "" {
			wb, ok, err := scenecore8.TargetBounds(sc.Built, "")
			if err != nil || !ok {
				return fmt.Errorf("preview: the rigged model has no bounds: %v", err)
			}
			aspect := float32(prevSz.W) / float32(prevSz.H)
			cam := scenecore8.FittedOrbitCamera(sc.Built, "", wb, viewAz, viewEl, 38, aspect)
			if viewPreset != "" {
				if cam, err = scenecore8.FittedViewCamera(sc.Built, "", wb, viewPreset, aspect); err != nil {
					return err
				}
			}
			img, _ := renderlookdev.RenderSkinWeights(sc.Built, cam, prevSz.W, prevSz.H, image.Rect(0, 0, prevSz.W, prevSz.H))
			if err := climesh.WritePNGFile(preview, img); err != nil {
				return err
			}
			doc.Preview = preview
			for i := range doc.Bones {
				doc.Bones[i].Color = renderlookdev.WeightColorHex(i)
			}
		}
		if !asJSON {
			if ranAutoRig {
				estimated := 0
				for _, l := range rep.Landmarks {
					if l.Source == autorig.Estimated {
						estimated++
					}
				}
				fmt.Fprintf(a.Stdout, "%s (%d bones, %d vertices, %d landmarks estimated)\n", out, len(doc.Bones), doc.Vertices, estimated)
				if len(rep.Pieces) > 0 {
					fmt.Fprintf(a.Stdout, "  %s\n", piecesLine(rep))
				}
				if autoSkirt && len(rep.Chains) > 0 {
					fmt.Fprintf(a.Stdout, "  %d skirt chains follow the thighs under the cloth hanging over them; -chains none leaves it to the hips\n", len(rep.Chains))
				}
				if hair := doc.Chains[len(rep.Chains):]; len(hair) > 0 && !body {
					fmt.Fprintf(a.Stdout, "  %d hair chains swing the long hair in every clip, clear of the head, neck, trunk and arms; -chains none leaves it still\n", len(hair))
				}
				for _, pr := range rep.Props {
					fmt.Fprintf(a.Stdout, "  %s holds a rigid part of %d vertices, from %v to %v, bound wholly to it\n", pr.Bone, pr.Vertices, pr.Min, pr.Max)
				}
			} else {
				fmt.Fprintf(a.Stdout, "%s (%d bones, %d vertices, max %d influences)\n", out, len(doc.Bones), doc.Vertices, doc.MaxInfluences)
			}
			if w := doc.Weights; mirrorWeights != "" && w != nil {
				fmt.Fprintf(a.Stdout, "  mirrored %d bone pairs: %d exact, %d nearest, %d without a source, %d centre-line\n", w.MirroredBones, w.MirrorExact, w.MirrorNearest, w.MirrorMissing, w.MirrorCentre)
				for _, v := range w.NoMirror {
					how := fmt.Sprintf("%.4g m from the source surface", v.Distance)
					if v.Distance < 0 {
						how = "kept, nothing on the source side"
					}
					fmt.Fprintf(a.Stdout, "  %s part %d vertex %d at %.4g,%.4g,%.4g: no exact mirror, %s\n", v.Node, v.Part, v.Vertex, v.Position[0], v.Position[1], v.Position[2], how)
				}
			}
			if fb := doc.FaceBones; fb != nil {
				if fb.Jaw != nil {
					fmt.Fprintf(a.Stdout, "  %s at %v, mouth line %.4g (%s), %d vertices\n", fb.Jaw.Joint, fb.Jaw.Pivot, fb.Jaw.MouthY, fb.Jaw.Mouth, fb.Jaw.Vertices)
				}
				for _, e := range fb.Eyes {
					fmt.Fprintf(a.Stdout, "  %s at %v, radius %.4g, looking along %v (%s), %d vertices\n", e.Joint, e.Center, e.Radius, e.Forward, e.Pupil, e.Vertices)
				}
				for _, l := range fb.Lids {
					fmt.Fprintf(a.Stdout, "  %s, %d vertices\n", l.Joint, l.Vertices)
				}
				for _, rs := range [][]sceneface.FaceRegion{fb.Brows, fb.Cheeks, fb.Lips} {
					for _, r := range rs {
						fmt.Fprintf(a.Stdout, "  %s at %v (%s), %d vertices\n", r.Joint, r.Pivot, r.From, r.Vertices)
					}
				}
			}
			if len(doc.Shapes) > 0 {
				fmt.Fprintf(a.Stdout, "  %d face shapes (%s) on the face whose eyes are at %.4g and mouth at %.4g\n", len(doc.Shapes), strings.Join(shapeSets, ","), doc.Face.Eyes, doc.Face.Mouth)
			}
			if doc.Remap != nil {
				fmt.Fprintf(a.Stdout, "  remapped %d source bones -> %d target bones (%d primitives, %d vertices, max %d influences)\n", doc.Remap.SourceJoints, doc.Remap.TargetJoints, doc.Remap.Primitives, doc.Remap.Vertices, doc.Remap.MaxInfluences)
			}
			if doc.Preview != "" {
				fmt.Fprintln(a.Stdout, doc.Preview)
				for _, b := range doc.Bones {
					fmt.Fprintf(a.Stdout, "  %s %s\n", b.Color, b.Name)
				}
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// piecesLine says in one line which pieces of a jointed figure follow which bones, by the numbers -bind takes.
func piecesLine(rep sceneautorig.AutoRigReport) string {
	bent, blended := []string{}, 0
	by := map[string][]string{}
	for _, p := range rep.Pieces {
		switch len(p.Bones) {
		case 0:
			blended++
		case 1:
			by[p.Bones[0]] = append(by[p.Bones[0]], strconv.Itoa(p.Piece))
		default:
			bent = append(bent, fmt.Sprintf("%d (%s)", p.Piece, strings.Join(p.Bones, " ")))
		}
	}
	const most = 8
	var parts []string
	for _, b := range rep.Bones {
		ps := by[b.Name]
		if len(ps) == 0 {
			continue
		}
		if len(ps) > most {
			ps = append(ps[:most:most], fmt.Sprintf("and %d more", len(ps)-most))
		}
		parts = append(parts, b.Name+" "+strings.Join(ps, " "))
	}
	s := fmt.Sprintf("%d separate pieces, rigid on one bone: %s", len(rep.Pieces), strings.Join(parts, ", "))
	if len(bent) > 0 {
		s += "; blended over the joints they cross: " + strings.Join(bent, ", ")
	}
	if blended > 0 {
		s += fmt.Sprintf("; %d blended", blended)
	}
	return s + "; -bind <piece>=<Bone> moves one, -rigid off blends them all"
}

// rigShapeSets are the preset morph target sets kiln rig -face-shapes adds.
var rigShapeSets = []string{"arkit", "visemes"}

// serpentSegments is the spine bone count to fit for template: segments for a serpent, 0 (none asked) for the rest.
func serpentSegments(template string, segments int) int {
	if template != autorig.TemplateSerpent {
		return 0
	}
	return segments
}

// rigBoneMap maps the roles of the template kiln rig fitted to bones: NSGo Game's humanoid or quadruped profile, guessed from the bone names, which are those roles; for the other templates a custom profile named for the template, its roles the template's bones and their parents, each mapped to itself.
func rigBoneMap(template string, bones []sceneautorig.AutoRigBone) anim3d.BoneMap {
	names := make([]string, len(bones))
	for i, b := range bones {
		names[i] = b.Name
	}
	if p, ok := anim3d.BuiltinBoneProfile(template); ok {
		m, _ := anim3d.GuessProfileBoneMap(p, names)
		return m
	}
	m := anim3d.BoneMap{Type: "boneMap", Version: 1, Profile: template, Bones: map[string]string{}}
	for _, b := range bones {
		m.Roles = append(m.Roles, anim3d.BoneRole{Name: b.Name, Parent: b.Parent})
		m.Bones[b.Name] = b.Name
	}
	return m
}

func remappedAutoRigBones(bones []scenelod.RemappedBone) []sceneautorig.AutoRigBone {
	firstChild := map[string]scenecore2.Vec{}
	for _, b := range bones {
		if b.Parent != "" {
			if _, ok := firstChild[b.Parent]; !ok {
				firstChild[b.Parent] = scenecore2.Vec{b.WorldPosition[0], b.WorldPosition[1], b.WorldPosition[2]}
			}
		}
	}
	out := make([]sceneautorig.AutoRigBone, 0, len(bones))
	for _, b := range bones {
		head := scenecore2.Vec{b.WorldPosition[0], b.WorldPosition[1], b.WorldPosition[2]}
		tail, ok := firstChild[b.Name]
		if !ok {
			tail = scenecore2.Vec{head[0], head[1] + 0.05, head[2]}
		}
		out = append(out, sceneautorig.AutoRigBone{
			Name:     b.Name,
			Parent:   b.Parent,
			Head:     head,
			Tail:     tail,
			Vertices: b.Vertices,
		})
	}
	return out
}

func init() {
	cliassemble2.RigModel = func(a *cliassemble2.App, in, out, template string, fingers bool) ([]diag.Diagnostic, error) {
		var buf bytes.Buffer
		inner := *a
		inner.Stdout, inner.Stderr, inner.OnResult = &buf, io.Discard, nil
		fs := flag.NewFlagSet("kiln rig", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		run := defineRig(&inner, fs)
		args := []string{"-json", "-template", template, "-o", out}
		if fingers {
			args = append(args, "-fingers")
		}
		if err := fs.Parse(append(args, in)); err != nil {
			return nil, err
		}
		err := run(fs.Args())
		var doc RigResult
		if jerr := json.Unmarshal(buf.Bytes(), &doc); jerr != nil {
			return nil, errors.Join(err, jerr)
		}
		if doc.Error != "" {
			return doc.Diagnostics, errors.New(doc.Error)
		}
		if err != nil {
			return doc.Diagnostics, err
		}
		if i := slices.IndexFunc(doc.Diagnostics, func(d diag.Diagnostic) bool { return d.Severity == diag.Error }); i >= 0 {
			return doc.Diagnostics, errors.New(doc.Diagnostics[i].Message)
		}
		return doc.Diagnostics, nil
	}
}

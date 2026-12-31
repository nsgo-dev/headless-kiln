package cliuv

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenemask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvabf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvaudit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvfollow"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvlightmap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvlscm"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvminimize"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvstitch"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvtransform"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var UvCommand = &cliassemble2.Command{
	Name:    "uv",
	Args:    "<scene.yaml|model" + clicore.ModelArgExts + ">",
	Summary: "Project, unwrap, stitch, weld, rectify, align, snap to pixels, fix overlaps, pack, transform, UDIM-pack, manage UV0/UV1 lightmap channels and audit 2D UVs (Smart UV Project, least-stretch, LSCM conformal and ABF angle-based unwrap, Follow Active Quads, Minimize Stretch, seam Stitch, Merge by Distance, Align x/y/auto, Snap to Pixels, island rectify and axis alignment, overlap detection and auto-repack, mipmap margin bleed audit, box/cylinder/sphere/unfold, texel-density and UDIM packing, transforms/flip/normalize, non-overlapping lightmap UV2 generation, channel copy/swap/drop, coverage, lightmap readiness and stretch heatmap); to only transform, copy or swap existing UVs, use kiln uvfix",
	Define:  defineUV,
}

type UvResult struct {
	clicore.JSONResult
	Scene            string                                   `json:"scene"`
	Object           string                                   `json:"object,omitempty"`
	File             string                                   `json:"file,omitempty"`
	Format           string                                   `json:"format,omitempty"`
	Bytes            int                                      `json:"bytes,omitempty"`
	Channel          int                                      `json:"channel,omitempty"`
	Project          string                                   `json:"project,omitempty"`
	Seams            string                                   `json:"seams,omitempty"`
	SeamEdges        int                                      `json:"seamEdges,omitempty"`
	EdgeLengthMode   string                                   `json:"edgeLengthMode,omitempty"`
	Quads            int                                      `json:"quads,omitempty"`
	ABFFallbacks     int                                      `json:"abfFallbacks,omitempty"`
	SlimFallbacks    int                                      `json:"slimFallbacks,omitempty"`
	MinimizeStretch  *sceneuvminimize.UVMinimizeStretchReport `json:"minimizeStretch,omitempty"`
	Stitch           *sceneuvstitch.UVStitchReport            `json:"stitch,omitempty"`
	Weld             *sceneuvstitch.UVEditReport              `json:"weld,omitempty"`
	AlignUV          *sceneuvstitch.UVEditReport              `json:"alignUV,omitempty"`
	SnapPixels       *sceneuvstitch.UVEditReport              `json:"snapPixels,omitempty"`
	DistortionBefore *sceneuvminimize.UVDistortion            `json:"distortionBefore,omitempty"`
	DistortionAfter  *sceneuvminimize.UVDistortion            `json:"distortionAfter,omitempty"`
	Rectified        bool                                     `json:"rectified,omitempty"`
	AlignedIslands   bool                                     `json:"alignedIslands,omitempty"`
	AlignReport      *authoruv.UVAlignReport                  `json:"alignReport,omitempty"`
	FixedOverlaps    bool                                     `json:"fixedOverlaps,omitempty"`
	OverlapFix       *authoruv.UVOverlapFixReport             `json:"overlapFix,omitempty"`
	MarginAudit      *authoruv.UVMarginAuditReport            `json:"marginAudit,omitempty"`
	Packed           bool                                     `json:"packed,omitempty"`
	Transformed      bool                                     `json:"transformed,omitempty"`
	GeneratedUV2     bool                                     `json:"generatedUV2,omitempty"`
	ChannelOp        string                                   `json:"channelOp,omitempty"`
	Charts           int                                      `json:"charts,omitempty"`
	MergedIslands    int                                      `json:"mergedIslands,omitempty"`
	UDIMTiles        []int                                    `json:"udimTiles,omitempty"`
	PinnedIslands    int                                      `json:"pinnedIslands,omitempty"`
	Heatmap          string                                   `json:"heatmap,omitempty"`
	Size             int                                      `json:"size,omitempty"`
	PixelSHA256      string                                   `json:"pixelSha256,omitempty"`
	Objects          map[string]sceneuvaudit.UVObjectStats    `json:"objects,omitempty"`
}

func defineUV(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out            string
		objectID       string
		sz             int
		isolateStr     string
		hideStr        string
		projectMode    string
		seamsMode      string
		edgeLengthMode string
		maxStretch     float64
		minStretch     bool
		stretchIters   int
		stretchBlend   float64
		pinBoundary    bool
		stitch         bool
		weldUV         float64
		alignUV        string
		snapPixelsStr  string
		pixelRound     string
		uvSelectStr    string
		rectifyFlag    bool
		alignIslands   bool
		fixOverlaps    bool
		marginAudit    bool
		texSize        int
		minGutterPx    float64
		angleLimit     float64
		axis           string
		packFlag       bool
		margin         int
		uvSize         int
		texelDensity   float64
		udimTile       int
		pinMaterials   string
		pinObjects     string
		noRotate       bool
		mergeOverlap   bool
		keepScale      bool
		uvScaleStr     string
		uvOffsetStr    string
		uvRotate       float64
		flipU          bool
		flipV          bool
		normalizeUV    bool
		udimTiles      int
		udimByMaterial bool
		generateUV2    bool
		uv2Margin      int
		uv2Size        int
		uv2Angle       float64
		copyUVStr      string
		swapUV         bool
		dropUV2        bool
		channel        int
		auditUV2       bool
		stretchFlag    bool
		heatmap        string
		asJSON         bool
	)
	fs.StringVar(&out, "o", "", "output UV layout PNG or UV-modified GLB `file` (default out/<name>-uv.png, or out/<name>-uv.glb when modifying UVs)")
	fs.StringVar(&objectID, "object", "", "optional object `id` (and descendants) to inspect or modify instead of the whole scene")
	fs.IntVar(&sz, "size", 512, "square output PNG image size in `pixels` (64-4096)")
	fs.StringVar(&isolateStr, "isolate", "", "comma-separated object `ids` to isolate")
	fs.StringVar(&hideStr, "hide", "", "comma-separated object `ids` to hide")
	fs.StringVar(&projectMode, "project", "", "UV projection/unwrap `mode`: slim (the least stretch, no triangle turned over, few charts: the one to take for organic shapes and textures to paint), smart (flat projections, many charts), box, cylinder, sphere, unfold, lscm, abf (Blender's Angle Based unwrap) or follow-quads (Follow Active Quads); for box tiles of a real-world size use kiln triplanar, and for a cylinder or sphere with a chosen seam angle, or a cylinder with a chosen tile size, kiln unwrap")
	fs.StringVar(&seamsMode, "seams", string(sceneuvlscm.UVSeamAuto), "comma-separated seam `sources`: one angle mode auto, sharp or symmetry for -project slim, lscm, abf and the triangles follow-quads leaves out of quads, plus material (cut where an object's materials meet, unwrapping its parts as one surface), vgroup:<name> (around a vertex group: a joint, color:r|g|b|a or a _CUSTOM attribute), edges:<file> (listed edges) and keep (where the input UVs already split) for those and -project smart; listing only these cuts no edges by angle")
	fs.StringVar(&edgeLengthMode, "edge-length-mode", string(sceneuvfollow.UVEdgeLengthAverage), "grid spacing `mode` for -project follow-quads: even, length or length-average")
	fs.Float64Var(&maxStretch, "max-stretch", sceneuvproject.DefaultMaxStretch, "with -project slim, the most L2 `stretch` a chart may keep before it is cut further, 1 being none: nearer 1 cuts more and smaller charts, higher fewer and larger ones")
	fs.BoolVar(&minStretch, "minimize-stretch", false, "move the vertices of every UV island to where its L2 texture stretch is least (what Blender's Minimize Stretch is for), turning no triangle over, then pack the islands again, as they change shape, at the sizes they have to one another; with -pin-boundary they stay where they are, as UVs that tile a texture should")
	fs.IntVar(&stretchIters, "iterations", sceneuvminimize.DefaultUVStretchIterations, "most `steps` -minimize-stretch takes (1-10000); islands settle after ten or twenty")
	fs.Float64Var(&stretchBlend, "blend", 0, "`factor` (0-1) blending the original UVs back in after -minimize-stretch")
	fs.BoolVar(&pinBoundary, "pin-boundary", false, "keep island boundary vertices in place during -minimize-stretch")
	fs.BoolVar(&stitch, "stitch", false, "join UV islands along shared 3D seam edges, rotating and moving the smaller island of each pair onto the larger (Blender's Stitch with Snap Islands)")
	fs.Float64Var(&weldUV, "weld-uv", -1, "merge UVs within `distance` in UV space to their average (Blender's Merge by Distance; 0 is a no-op)")
	fs.StringVar(&alignUV, "align-uv", "", "flatten the selected UVs onto one line through their centre: `axis` x, y or auto (Blender's Align)")
	fs.StringVar(&snapPixelsStr, "snap-pixels", "", "round the selected UVs to the texel grid of a `w[,h]` pixel texture (Blender's Snap to Pixels)")
	fs.StringVar(&pixelRound, "pixel-round", string(sceneuvstitch.UVPixelCenter), "where -snap-pixels lands UVs: `mode` center or corner")
	fs.StringVar(&uvSelectStr, "uv-select", "", "limit -stitch, -weld-uv, -align-uv and -snap-pixels to UVs inside the box `umin,vmin,umax,vmax` (default all)")
	fs.BoolVar(&rectifyFlag, "rectify", false, "straighten UV island boundaries to axis-aligned rectangles and relax interior UVs")
	fs.BoolVar(&alignIslands, "align-islands", false, "rotate each UV island around its centroid to align its minimum-area oriented bounding box to U/V axes")
	fs.BoolVar(&fixOverlaps, "fix-overlaps", false, "detect cross-island UV triangle overlaps and repack colliding islands into non-overlapping [0,1]^2 space with -margin padding")
	fs.BoolVar(&marginAudit, "margin-audit", false, "audit minimum pixel gutter between distinct UV islands and from the [0,1]^2 border against -min-gutter-px at -tex-size")
	fs.IntVar(&texSize, "tex-size", authoruv.DefaultUVToolTexSize, "texture size in `pixels` (64-8192) for -margin-audit")
	fs.Float64Var(&minGutterPx, "min-gutter-px", authoruv.DefaultUVMinGutterPx, "minimum required mipmap bleed margin in `pixels` for -margin-audit")
	fs.Float64Var(&angleLimit, "angle-limit", sceneuvproject.DefaultSmartAngleLimit, "face angle limit in `degrees` (0-90) for -project smart, and above which -seams auto and sharp cut an edge for slim, lscm and abf")
	fs.StringVar(&axis, "axis", sceneuvproject.DefaultProjectAxis, "symmetry `axis` (x, y or z) for -project cylinder and -project sphere")
	fs.BoolVar(&packFlag, "pack", false, "repack UV islands into [0,1]^2 with uniform world-scale texel density")
	fs.IntVar(&margin, "margin", sceneuvpack.DefaultUVPackMargin, "pixel `margin` between packed UV islands and atlas border (0-256)")
	fs.IntVar(&uvSize, "uv-size", scenemesh.DefaultUVSize, "target atlas size in `pixels` (64-4096) for packing and texel density calculation")
	fs.Float64Var(&texelDensity, "texel-density", 0, "target texel density in `px/m` for packing (0 maximizes atlas fill)")
	fs.IntVar(&udimTile, "udim-tile", 0, "with -pack, pack into UDIM `tile` 1001-1100 instead of 1001")
	fs.StringVar(&pinMaterials, "pin-material", "", "with -pack, keep the UV islands of these comma-separated `materials` in place and pack the rest around them")
	fs.StringVar(&pinObjects, "pin-object", "", "with -pack, keep the UV islands of these comma-separated object `ids` (and descendants) in place and pack the rest around them")
	fs.BoolVar(&noRotate, "no-rotate", false, "lock UV island orientation during packing")
	fs.BoolVar(&keepScale, "keep-scale", false, "with -pack, keep each UV island's size relative to the others instead of giving every island the same texel density per metre")
	fs.BoolVar(&mergeOverlap, "merge-overlapping", false, "with -pack, keep UV islands that overlap stacked by packing them as one (Blender's Merge Overlapping), for mirrored or repeated parts sharing texels")
	fs.StringVar(&uvScaleStr, "uv-scale", "", "scale UVs around (0.5, 0.5) by `sx[,sy]`")
	fs.StringVar(&uvOffsetStr, "uv-offset", "", "translate UVs by `du,dv`")
	fs.Float64Var(&uvRotate, "uv-rotate", 0, "rotate UVs counter-clockwise around (0.5, 0.5) by `degrees`")
	fs.BoolVar(&flipU, "flip-u", false, "mirror UVs horizontally around u=0.5 (u' = 1 - u)")
	fs.BoolVar(&flipV, "flip-v", false, "mirror UVs vertically around v=0.5 (v' = 1 - v)")
	fs.BoolVar(&normalizeUV, "normalize-uv", false, "fit all UVs tightly into [0,1]^2 preserving aspect ratio (respects -margin and -uv-size)")
	fs.IntVar(&udimTiles, "udim", 0, "pack UV islands across `N` UDIM tiles (1001, 1002, ...) balanced by island area; to audit, collapse or split UDIM tiles use kiln udim")
	fs.BoolVar(&udimByMaterial, "udim-by-material", false, "pack UV islands into one UDIM tile per material (1001, 1002, ...)")
	fs.BoolVar(&generateUV2, "generate-uv2", false, "generate non-overlapping [0,1]^2 lightmap UVs in TEXCOORD_1 (UV2s), preserving TEXCOORD_0 (UVs) intact; for a gutter that bilinear filtering does not cross use kiln lightmapuv")
	fs.IntVar(&uv2Margin, "uv2-margin", sceneuvlightmap.DefaultUV2Margin, "pixel `margin` between packed lightmap UV2 charts and atlas border (0-256)")
	fs.IntVar(&uv2Size, "uv2-size", sceneuvlightmap.DefaultUV2Size, "target lightmap atlas size in `pixels` (64-4096) for -generate-uv2 and UV2 auditing")
	fs.Float64Var(&uv2Angle, "uv2-angle", sceneuvlightmap.DefaultUV2AngleLimit, "face angle limit in `degrees` (0-90) for -generate-uv2 Smart UV charting")
	fs.StringVar(&copyUVStr, "copy-uv", "", "copy UV channel `src:dst` (0:1 or 1:0)")
	fs.BoolVar(&swapUV, "swap-uv", false, "swap UV0 (TEXCOORD_0) and UV1 (TEXCOORD_1) and regenerate tangents for the new UV0")
	fs.BoolVar(&dropUV2, "drop-uv2", false, "strip TEXCOORD_1 (UV2s) from meshes to save VRAM")
	fs.IntVar(&channel, "channel", 0, "UV `channel` to audit and render, and with -pack the one to pack (0 = TEXCOORD_0, 1 = TEXCOORD_1, packed alone, leaving TEXCOORD_0 as it is)")
	fs.BoolVar(&auditUV2, "audit-uv2", false, "audit TEXCOORD_1 (UV2s) lightmap readiness (shorthand for -channel 1)")
	fs.BoolVar(&stretchFlag, "stretch", false, "render stretch heatmap PNG (shorthand for -heatmap stretch)")
	fs.StringVar(&heatmap, "heatmap", "coverage", "UV PNG visualization `mode`: coverage or stretch")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("uv takes one scene or model file, got %d arguments", len(args))
		}
		if sz < 64 || sz > 4096 {
			return clicore.Usagef("-size must be between 64 and 4096, got %d", sz)
		}
		if uvSize < 64 || uvSize > 4096 {
			return clicore.Usagef("-uv-size must be between 64 and 4096, got %d", uvSize)
		}
		if margin < 0 || margin > 256 {
			return clicore.Usagef("-margin must be between 0 and 256, got %d", margin)
		}
		if texSize < 64 || texSize > 8192 {
			return clicore.Usagef("-tex-size must be between 64 and 8192, got %d", texSize)
		}
		if math.IsNaN(minGutterPx) || math.IsInf(minGutterPx, 0) || minGutterPx < 0 {
			return clicore.Usagef("-min-gutter-px must be >= 0, got %v", minGutterPx)
		}
		if uv2Size < 64 || uv2Size > 4096 {
			return clicore.Usagef("-uv2-size must be between 64 and 4096, got %d", uv2Size)
		}
		if uv2Margin < 0 || uv2Margin > 256 {
			return clicore.Usagef("-uv2-margin must be between 0 and 256, got %d", uv2Margin)
		}
		if math.IsNaN(uv2Angle) || math.IsInf(uv2Angle, 0) || uv2Angle <= 0 || uv2Angle >= 90 {
			return clicore.Usagef("-uv2-angle must be in (0, 90) degrees, got %v", uv2Angle)
		}
		if channel != 0 && channel != 1 {
			return clicore.Usagef("-channel must be 0 or 1, got %d", channel)
		}
		if math.IsNaN(texelDensity) || math.IsInf(texelDensity, 0) || texelDensity < 0 {
			return clicore.Usagef("-texel-density must be >= 0, got %v", texelDensity)
		}
		if math.IsNaN(angleLimit) || math.IsInf(angleLimit, 0) || angleLimit <= 0 || angleLimit >= 90 {
			return clicore.Usagef("-angle-limit must be in (0, 90) degrees, got %v", angleLimit)
		}
		axis = strings.ToLower(strings.TrimSpace(axis))
		if axis != "x" && axis != "y" && axis != "z" {
			return clicore.Usagef("-axis must be x, y or z, got %q", axis)
		}
		projectMode = strings.ToLower(strings.TrimSpace(projectMode))
		switch projectMode {
		case "", "smart", "box", "cylinder", "sphere", "unfold", "lscm", "abf", "slim", "follow-quads":
		default:
			return clicore.Usagef("-project must be slim, smart, box, cylinder, sphere, unfold, lscm, abf or follow-quads, got %q", projectMode)
		}
		edgeLengthMode = strings.ToLower(strings.TrimSpace(edgeLengthMode))
		switch sceneuvfollow.UVEdgeLengthMode(edgeLengthMode) {
		case sceneuvfollow.UVEdgeLengthEven, sceneuvfollow.UVEdgeLengthLength, sceneuvfollow.UVEdgeLengthAverage:
		default:
			return clicore.Usagef("-edge-length-mode must be even, length or length-average, got %q", edgeLengthMode)
		}
		if stretchIters < 1 || stretchIters > 10000 {
			return clicore.Usagef("-iterations must be between 1 and 10000, got %d", stretchIters)
		}
		if math.IsNaN(stretchBlend) || stretchBlend < 0 || stretchBlend > 1 {
			return clicore.Usagef("-blend must be between 0 and 1, got %v", stretchBlend)
		}
		seamsMode = strings.TrimSpace(seamsMode)
		seamSpec, err := sceneuvlscm.ParseUVSeams(seamsMode, os.ReadFile)
		if err != nil {
			return clicore.Usagef("-seams: %v", err)
		}
		if seamSpec.Explicit() {
			switch projectMode {
			case "smart", "lscm", "abf", "slim", "follow-quads":
			default:
				return clicore.Usagef("-seams material, vgroup, edges and keep need -project slim, smart, lscm, abf or follow-quads")
			}
		}

		weldSet := false
		pixelRoundSet := false
		heatmapSet := false
		udimSet := false
		marginSet := false
		channelSet := false
		uvSizeSet := false
		uv2SizeSet := false
		texSizeSet := false
		stretchFlagsSet := ""
		edgeLengthSet := false
		maxStretchSet := false
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "heatmap":
				heatmapSet = true
			case "weld-uv":
				weldSet = true
			case "pixel-round":
				pixelRoundSet = true
			case "udim":
				udimSet = true
			case "margin":
				marginSet = true
			case "channel":
				channelSet = true
			case "uv-size":
				uvSizeSet = true
			case "uv2-size":
				uv2SizeSet = true
			case "tex-size":
				texSizeSet = true
			case "iterations", "blend", "pin-boundary":
				stretchFlagsSet = f.Name
			case "edge-length-mode":
				edgeLengthSet = true
			case "max-stretch":
				maxStretchSet = true
			}
		})
		if stretchFlagsSet != "" && !minStretch {
			return clicore.Usagef("-%s requires -minimize-stretch", stretchFlagsSet)
		}
		if weldSet && (math.IsNaN(weldUV) || math.IsInf(weldUV, 0) || weldUV < 0) {
			return clicore.Usagef("-weld-uv must be a finite distance >= 0, got %v", weldUV)
		}
		alignUV = strings.ToLower(strings.TrimSpace(alignUV))
		switch alignUV {
		case "", "x", "y", "auto":
		default:
			return clicore.Usagef("-align-uv must be x, y or auto, got %q", alignUV)
		}
		snapW, snapH, snapSet, err := parseSnapPixelsFlag(snapPixelsStr)
		if err != nil {
			return err
		}
		pixelRound = strings.ToLower(strings.TrimSpace(pixelRound))
		if pixelRound != string(sceneuvstitch.UVPixelCenter) && pixelRound != string(sceneuvstitch.UVPixelCorner) {
			return clicore.Usagef("-pixel-round must be center or corner, got %q", pixelRound)
		}
		if pixelRoundSet && !snapSet {
			return clicore.Usagef("-pixel-round requires -snap-pixels")
		}
		uvSel, err := parseUVSelectFlag(uvSelectStr)
		if err != nil {
			return err
		}
		if uvSel.HasBox && !stitch && !weldSet && alignUV == "" && !snapSet {
			return clicore.Usagef("-uv-select requires -stitch, -weld-uv, -align-uv or -snap-pixels")
		}
		if edgeLengthSet && projectMode != "follow-quads" {
			return clicore.Usagef("-edge-length-mode requires -project follow-quads")
		}
		if maxStretchSet && (projectMode != "slim" || seamSpec.Mode != sceneuvlscm.UVSeamAuto) {
			return clicore.Usagef("-max-stretch requires -project slim with -seams auto (alone or with other sources), since only those seams may be added to")
		}
		if !(maxStretch > 1) || math.IsInf(maxStretch, 0) {
			return clicore.Usagef("-max-stretch must be above 1, the stretch of a sheet laid flat, got %v", maxStretch)
		}
		// -pack -channel 1 packs TEXCOORD_1 alone; -audit-uv2 and -generate-uv2 only pick the channel to audit.
		packChannel := 0
		if packFlag && channelSet {
			packChannel = channel
		}
		if auditUV2 {
			if channelSet && channel != 1 {
				return clicore.Usagef("-audit-uv2 cannot be combined with -channel %d", channel)
			}
			channel = 1
			channelSet = true
		}
		copyUVStr = strings.TrimSpace(copyUVStr)
		var copySrc, copyDst int
		if copyUVStr != "" {
			switch copyUVStr {
			case "0:1":
				copySrc, copyDst = 0, 1
			case "1:0":
				copySrc, copyDst = 1, 0
			default:
				return clicore.Usagef("-copy-uv must be 0:1 or 1:0, got %q; kiln uvfix copies, swaps and moves TEXCOORD_0..3", copyUVStr)
			}
		}
		chanOps := 0
		if copyUVStr != "" {
			chanOps++
		}
		if swapUV {
			chanOps++
		}
		if dropUV2 {
			chanOps++
		}
		if chanOps > 1 {
			return clicore.Usagef("-copy-uv, -swap-uv and -drop-uv2 cannot be used together")
		}
		if generateUV2 && dropUV2 {
			return clicore.Usagef("-generate-uv2 and -drop-uv2 cannot be used together")
		}
		if generateUV2 && copyUVStr == "0:1" {
			return clicore.Usagef("-generate-uv2 and -copy-uv 0:1 cannot be used together")
		}
		if generateUV2 && !channelSet {
			channel = 1
		}
		if stretchFlag && !heatmapSet {
			heatmap = "stretch"
		}
		heatmap = strings.ToLower(strings.TrimSpace(heatmap))
		if heatmap != "coverage" && heatmap != "stretch" {
			return clicore.Usagef("-heatmap must be coverage or stretch, got %q", heatmap)
		}

		if math.IsNaN(uvRotate) || math.IsInf(uvRotate, 0) {
			return clicore.Usagef("-uv-rotate must be a finite angle in degrees, got %v", uvRotate)
		}
		sx, sy, uvScaleSet, err := parseUVPairFlag("-uv-scale", uvScaleStr, true)
		if err != nil {
			return err
		}
		if uvScaleSet && (sx == 0 || sy == 0) {
			return clicore.Usagef("-uv-scale factors must be non-zero, got %q", uvScaleStr)
		}
		ox, oy, uvOffsetSet, err := parseUVPairFlag("-uv-offset", uvOffsetStr, false)
		if err != nil {
			return err
		}
		if udimSet && (udimTiles < 1 || udimTiles > 100) {
			return clicore.Usagef("-udim must be between 1 and 100, got %d", udimTiles)
		}
		if udimTiles > 0 && udimByMaterial {
			return clicore.Usagef("-udim and -udim-by-material cannot be used together")
		}
		if mergeOverlap && (!packFlag || projectMode != "" || udimTiles > 0 || udimByMaterial || fixOverlaps) {
			return clicore.Usagef("-merge-overlapping requires -pack without -project, -udim, -udim-by-material or -fix-overlaps")
		}
		if keepScale && (!packFlag || projectMode != "" || udimTiles > 0 || udimByMaterial || fixOverlaps || mergeOverlap || texelDensity > 0) {
			return clicore.Usagef("-keep-scale requires -pack without -project, -udim, -udim-by-material, -fix-overlaps, -merge-overlapping or -texel-density")
		}
		if packChannel == 1 && (projectMode != "" || udimTiles > 0 || udimByMaterial || fixOverlaps || mergeOverlap || rectifyFlag || minStretch || generateUV2 || swapUV || dropUV2 || copyUVStr == "1:0") {
			return clicore.Usagef("-pack -channel 1 cannot be combined with -project, -udim, -udim-by-material, -fix-overlaps, -merge-overlapping, -rectify, -minimize-stretch, -generate-uv2, -swap-uv, -drop-uv2 or -copy-uv 1:0")
		}

		transformOpts := sceneuvtransform.UVTransformOptions{
			Offset:    [2]float64{ox, oy},
			RotateDeg: uvRotate,
			FlipU:     flipU,
			FlipV:     flipV,
			Normalize: normalizeUV,
			Size:      uvSize,
		}
		if uvScaleSet {
			transformOpts.Scale = [2]float64{sx, sy}
		}
		if marginSet {
			transformOpts.Margin = margin
		}
		hasTransform := uvScaleSet || uvOffsetSet || uvRotate != 0 || flipU || flipV || normalizeUV
		hasUDIM := udimTiles > 0 || udimByMaterial
		modifying := projectMode != "" || stitch || weldSet || alignUV != "" || snapSet || rectifyFlag || minStretch || alignIslands || fixOverlaps || packFlag || hasTransform || hasUDIM || generateUV2 || copyUVStr != "" || swapUV || dropUV2
		pinMatList, err := climesh.ParseListFlag("-pin-material", pinMaterials)
		if err != nil {
			return err
		}
		pinObjList, err := climesh.ParseListFlag("-pin-object", pinObjects)
		if err != nil {
			return err
		}
		if udimTile != 0 && (udimTile < 1001 || udimTile > 1100) {
			return clicore.Usagef("-udim-tile must be between 1001 and 1100, got %d", udimTile)
		}
		if udimTile != 0 && (!packFlag || hasUDIM || fixOverlaps) {
			return clicore.Usagef("-udim-tile requires -pack without -udim, -udim-by-material or -fix-overlaps")
		}
		if len(pinMatList)+len(pinObjList) > 0 && (!packFlag || projectMode != "" || hasUDIM || fixOverlaps || stitch || weldSet || alignUV != "" || snapSet || rectifyFlag || minStretch || alignIslands || hasTransform) {
			return clicore.Usagef("-pin-material and -pin-object require -pack without -project, -udim, -udim-by-material or a flag that edits UVs before or after packing")
		}
		scenePath := args[0]
		if out == "" {
			if modifying {
				out = filepath.Join("out", clicore.SceneBase(scenePath)+"-uv.glb")
			} else {
				out = filepath.Join("out", clicore.SceneBase(scenePath)+"-uv.png")
			}
		}
		ext := strings.ToLower(filepath.Ext(out))
		if ext != ".png" && ext != ".glb" {
			return clicore.Usagef("-o must end in .png or .glb, got %q", out)
		}
		if ext == ".glb" && !modifying {
			return clicore.Usagef("-o ending in .glb requires -project, -stitch, -weld-uv, -align-uv, -snap-pixels, -rectify, -minimize-stretch, -align-islands, -fix-overlaps, -pack, -udim, -udim-by-material, -generate-uv2, -copy-uv, -swap-uv, -drop-uv2, or a UV transform flag")
		}

		sc, ds, err := climesh.LoadMeshInput(scenePath)
		if err != nil && sc == nil {
			return err
		}
		doc := UvResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "uv", Diagnostics: ds},
			Scene:      scenePath,
			Object:     objectID,
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		isoIDs, err := climesh.ParseListFlag("-isolate", isolateStr)
		if err != nil {
			return err
		}
		hideIDs, err := climesh.ParseListFlag("-hide", hideStr)
		if err != nil {
			return err
		}
		restoreVis, err := scenecore6.ApplyVisibility(sc.Built, isoIDs, hideIDs)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		defer restoreVis()

		packOpts := sceneuvpack.UVPackOptions{
			Size:             uvSize,
			Margin:           margin,
			TexelDensity:     texelDensity,
			NoRotate:         noRotate,
			MergeOverlapping: mergeOverlap,
		}
		packOpts.Tile, packOpts.PinMaterials, packOpts.PinObjects = udimTile, pinMatList, pinObjList
		if udimTile != 0 {
			doc.UDIMTiles = []int{udimTile}
		}
		// The unwraps Kiln adds from Blender report distortion before and after; the older modes keep their output unchanged.
		reportDistortion := projectMode == "abf" || projectMode == "slim" || projectMode == "follow-quads" || minStretch
		if reportDistortion {
			if d, ok := sceneuvminimize.MeasureBuiltUVDistortion(sc.Built, objectID); ok {
				doc.DistortionBefore = &d
			}
		}
		if projectMode != "" {
			projOpts := sceneuvproject.UVProjectOptions{
				Mode:       sceneuvproject.UVProjectMode(projectMode),
				AngleLimit: angleLimit,
				Seams:      scenecore.UVSeamMode(seamsMode),
				Axis:       axis,
				MaxStretch: maxStretch,
				Pack:       packFlag && !hasUDIM && !rectifyFlag && !minStretch,
				PackOpts:   packOpts,
			}
			if projectMode == "follow-quads" {
				projOpts.EdgeLength = sceneuvfollow.UVEdgeLengthMode(edgeLengthMode)
				projOpts.PairQuads = authormeshdecimate.UVQuadPairs
			}
			projRep, err := sceneuvabf.ProjectBuiltUVs(sc.Built, objectID, projOpts)
			if err != nil {
				return err
			}
			doc.Project = string(projRep.Mode)
			switch projectMode {
			case "smart":
				if seamSpec.Explicit() {
					doc.Seams = seamsMode
				}
			case "lscm", "abf", "slim":
				doc.Seams = seamsMode
			case "follow-quads":
				doc.Seams = seamsMode
				doc.EdgeLengthMode = edgeLengthMode
			}
			doc.SeamEdges = projRep.SeamEdges
			doc.Quads = projRep.Quads
			doc.ABFFallbacks = projRep.ABFFallbacks
			doc.SlimFallbacks = projRep.SlimFallbacks
			doc.Packed = packFlag || projectMode == "smart" || projectMode == "box" || projectMode == "unfold" || projectMode == "lscm" || projectMode == "abf" || projectMode == "slim" || projectMode == "follow-quads"
			doc.Charts = projRep.Charts
		}
		if stitch {
			stRep, err := sceneuvstitch.StitchBuiltUVs(sc.Built, objectID, uvSel)
			if err != nil {
				return err
			}
			doc.Stitch = &stRep
		}
		if weldSet {
			wRep, err := sceneuvstitch.WeldBuiltUVs(sc.Built, objectID, weldUV, uvSel)
			if err != nil {
				return err
			}
			doc.Weld = &wRep
		}
		if alignUV != "" {
			aRep, err := sceneuvstitch.AlignBuiltUVs(sc.Built, objectID, sceneuvstitch.UVAlignAxis(alignUV), uvSel)
			if err != nil {
				return clicore.Usagef("%v", err)
			}
			doc.AlignUV = &aRep
		}
		if rectifyFlag {
			if _, err := sceneuvlscm.RectifyBuiltUVs(sc.Built, objectID); err != nil {
				return err
			}
			doc.Rectified = true
		}
		if minStretch {
			msRep, err := sceneuvminimize.MinimizeBuiltUVStretch(sc.Built, objectID, sceneuvminimize.UVMinimizeStretchOptions{
				Iterations:  stretchIters,
				Blend:       stretchBlend,
				PinBoundary: pinBoundary,
			})
			if err != nil {
				return err
			}
			doc.MinimizeStretch = &msRep
		}
		if alignIslands {
			alignRep, err := authoruv.AlignBuiltUVIslands(sc.Built, objectID, authoruv.UVAlignOptions{
				Channel: channel,
			})
			if err != nil {
				return err
			}
			doc.AlignedIslands = true
			doc.AlignReport = &alignRep
		}
		if fixOverlaps {
			fixSize := uvSize
			if texSizeSet && !uvSizeSet {
				fixSize = texSize
			}
			fixRep, err := authoruv.FixBuiltUVOverlaps(sc.Built, objectID, authoruv.UVOverlapFixOptions{
				Size:     fixSize,
				Margin:   margin,
				NoRotate: noRotate || alignIslands,
				Channel:  channel,
			})
			if err != nil {
				return err
			}
			doc.FixedOverlaps = fixRep.Fixed
			doc.OverlapFix = &fixRep
			if fixRep.Fixed {
				doc.Packed = true
				doc.Charts = fixRep.Islands
			}
		}
		if hasUDIM {
			udimRep, err := sceneuvtransform.PackBuiltUDIM(sc.Built, objectID, sceneuvtransform.UDIMPackOptions{
				Tiles:      udimTiles,
				ByMaterial: udimByMaterial,
				PackOpts:   packOpts,
			})
			if err != nil {
				return err
			}
			doc.Packed = true
			doc.Charts = udimRep.Charts
			doc.UDIMTiles = udimRep.UDIMTiles
		} else if packFlag && (projectMode == "" || rectifyFlag || minStretch) {
			plainOpts := packOpts
			plainOpts.Channel, plainOpts.KeepScale = packChannel, keepScale
			// Packing TEXCOORD_1 packs what -copy-uv 0:1 writes there, so the copy runs first.
			if packChannel == 1 && copyUVStr != "" {
				if _, err := sceneuvlightmap.CopyBuiltUVChannel(sc.Built, objectID, copySrc, copyDst); err != nil {
					return err
				}
				doc.ChannelOp = "copy:" + copyUVStr
				copyUVStr = ""
			}
			packRep, err := sceneuvpack.PackBuiltUVs(sc.Built, objectID, plainOpts)
			if err != nil {
				return err
			}
			doc.PinnedIslands = packRep.PinnedIslands
			doc.Packed = true
			doc.Charts = packRep.Charts
			doc.MergedIslands = packRep.MergedIslands
		}
		if minStretch && !pinBoundary && !packFlag && !hasUDIM {
			// The islands have new outlines, so where they were they may overlap or leave the texture. They keep their sizes to one another.
			again := packOpts
			again.KeepScale = true
			packRep, err := sceneuvpack.PackBuiltUVs(sc.Built, objectID, again)
			if err != nil {
				return err
			}
			doc.Packed = true
			doc.Charts = packRep.Charts
		}
		if (packFlag || hasUDIM || minStretch) && !mergeOverlap {
			overlaps, err := sceneuvpack.OverlappingUVs(sc.Built, objectID, packOpts, packChannel)
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, packOverlapDiags(args[0], overlaps)...)
		}
		if hasTransform {
			if _, err := sceneuvtransform.TransformBuiltUVs(sc.Built, objectID, transformOpts); err != nil {
				return err
			}
			doc.Transformed = true
		}
		if snapSet {
			snRep, err := sceneuvstitch.SnapBuiltUVsToPixels(sc.Built, objectID, snapW, snapH, sceneuvstitch.UVPixelRound(pixelRound), uvSel)
			if err != nil {
				return err
			}
			doc.SnapPixels = &snRep
		}
		if generateUV2 {
			uv2Rep, err := sceneuvlightmap.GenerateBuiltUV2(sc.Built, objectID, sceneuvlightmap.UV2GenerateOptions{
				Size:       uv2Size,
				Margin:     uv2Margin,
				AngleLimit: uv2Angle,
				NoRotate:   noRotate,
			})
			if err != nil {
				return err
			}
			doc.GeneratedUV2 = true
			doc.Charts = uv2Rep.Charts
		}
		switch {
		case copyUVStr != "":
			if _, err := sceneuvlightmap.CopyBuiltUVChannel(sc.Built, objectID, copySrc, copyDst); err != nil {
				return err
			}
			doc.ChannelOp = "copy:" + copyUVStr
		case swapUV:
			if _, err := sceneuvlightmap.SwapBuiltUVChannels(sc.Built, objectID); err != nil {
				return err
			}
			doc.ChannelOp = "swap"
		case dropUV2:
			if _, err := sceneuvlightmap.DropBuiltUV2(sc.Built, objectID); err != nil {
				return err
			}
			doc.ChannelOp = "drop-uv2"
		}
		if marginAudit {
			auditTexSize := texSize
			if !texSizeSet && uvSizeSet {
				auditTexSize = uvSize
			}
			mRep, err := authoruv.AuditBuiltUVMargins(sc.Built, objectID, authoruv.UVMarginAuditOptions{
				TexSize:     auditTexSize,
				MinGutterPx: minGutterPx,
				Channel:     channel,
			})
			if err != nil {
				return err
			}
			doc.MarginAudit = &mRep
			if !mRep.Passed {
				doc.Error = fmt.Sprintf("margin audit failed at %dpx (min gutter %.1f px): %d island violation(s), %d border violation(s), min observed %.2f px",
					mRep.TexSize, mRep.MinGutterPx, len(mRep.IslandViolations), len(mRep.BorderViolations), mRep.MinObservedPx)
			}
		}

		auditUVSize := uvSize
		if channel == 1 && (uv2SizeSet || (generateUV2 && !uvSizeSet)) {
			auditUVSize = uv2Size
		}
		img, stats, err := scenemask.RenderUVLayoutWithOptions(sc, objectID, sceneuvaudit.UVLayoutOptions{
			Size:    sz,
			UVSize:  auditUVSize,
			Heatmap: heatmap,
			Channel: channel,
		})
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		doc.Channel = channel
		if reportDistortion {
			if d, ok := sceneuvminimize.MeasureBuiltUVDistortion(sc.Built, objectID); ok {
				doc.DistortionAfter = &d
			}
		}

		if ext == ".glb" {
			var modelAnims []scenemodel.GLBAnimation
			modelClips, _ := scenefbx.ModelClips(sc.Built, 30)
			for _, mc := range modelClips {
				modelAnims = append(modelAnims, mc.Animation)
			}
			glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
			if err != nil {
				return fmt.Errorf("uv export: %w", err)
			}
			if err := WriteBytesAtomic(out, glbBytes); err != nil {
				return err
			}
			doc.File = out
			doc.Format = "glb"
			doc.Bytes = len(glbBytes)
		} else {
			if err := climesh.WritePNGFile(out, img); err != nil {
				return err
			}
			doc.File = out
			doc.Format = "png"
			doc.Size = sz
			doc.Heatmap = heatmap
			doc.PixelSHA256 = renderanime.PixelHash(img)
		}
		doc.Objects = stats

		if !asJSON {
			fmt.Fprintln(a.Stdout, out)
			for _, id := range clicore.SortedKeys(stats) {
				st := stats[id]
				udimSuffix := ""
				if len(st.UDIMTiles) > 1 {
					udimSuffix = fmt.Sprintf(", udim %v", st.UDIMTiles)
				}
				if channel == 1 {
					ready := st.LightmapReady != nil && *st.LightmapReady
					fmt.Fprintf(a.Stdout, "uv2 %s: hasUV %v, charts %d, coverage %.1f%%, overlap %.1f%%, oob %d, zero-area %d, min-margin %.1f px, lightmap-ready %v, area-stretch %.3f, angle-dist %.3f, texel-density %.1f px/m%s\n",
						id, st.HasUV, st.Charts, st.Coverage*100, st.OverlapRatio*100, st.OutOfBoundsTriangles, st.ZeroAreaUVTriangles,
						st.MinChartMarginPx, ready, st.AreaStretch, st.AngleDistortion, st.TexelDensity, udimSuffix)
				} else {
					fmt.Fprintf(a.Stdout, "uv %s: hasUV %v, coverage %.1f%%, overlap %.1f%%, oob %d, zero-area %d, area-stretch %.3f, angle-dist %.3f, texel-density %.1f px/m%s\n",
						id, st.HasUV, st.Coverage*100, st.OverlapRatio*100, st.OutOfBoundsTriangles, st.ZeroAreaUVTriangles,
						st.AreaStretch, st.AngleDistortion, st.TexelDensity, udimSuffix)
				}
			}
			if doc.MinimizeStretch != nil {
				fmt.Fprintf(a.Stdout, "minimize-stretch: l2-stretch %.4f -> %.4f (islands=%d, iterations=%d, blend=%.2f)\n",
					doc.MinimizeStretch.Before, doc.MinimizeStretch.After, doc.MinimizeStretch.Islands, doc.MinimizeStretch.Iterations, doc.MinimizeStretch.Blend)
			}
			if doc.Stitch != nil {
				fmt.Fprintf(a.Stdout, "stitch: islands %d -> %d (edges=%d, moved=%d)\n", doc.Stitch.IslandsBefore, doc.Stitch.IslandsAfter, doc.Stitch.StitchedEdges, doc.Stitch.MovedIslands)
			}
			if doc.Weld != nil {
				fmt.Fprintf(a.Stdout, "weld-uv: %d/%d UVs merged\n", doc.Weld.Moved, doc.Weld.Selected)
			}
			if doc.AlignUV != nil {
				fmt.Fprintf(a.Stdout, "align-uv %s: %d/%d UVs moved\n", doc.AlignUV.Axis, doc.AlignUV.Moved, doc.AlignUV.Selected)
			}
			if doc.SnapPixels != nil {
				fmt.Fprintf(a.Stdout, "snap-pixels %dx%d %s: %d/%d UVs moved\n", snapW, snapH, pixelRound, doc.SnapPixels.Moved, doc.SnapPixels.Selected)
			}
			if doc.DistortionAfter != nil {
				var b sceneuvminimize.UVDistortion
				if doc.DistortionBefore != nil {
					b = *doc.DistortionBefore
				}
				af := *doc.DistortionAfter
				fmt.Fprintf(a.Stdout, "distortion: angle-dist %.4f -> %.4f, area-stretch %.4f -> %.4f, l2-stretch %.4f -> %.4f\n",
					b.AngleDistortion, af.AngleDistortion, b.AreaStretch, af.AreaStretch, b.L2Stretch, af.L2Stretch)
			}
			if doc.ABFFallbacks > 0 {
				fmt.Fprintf(a.Stdout, "abf: %d chart(s) fell back to LSCM\n", doc.ABFFallbacks)
			}
			if doc.SlimFallbacks > 0 {
				fmt.Fprintf(a.Stdout, "slim: %d chart(s) fell back to LSCM, as these seams leave them no layout without turned triangles; add auto to -seams\n", doc.SlimFallbacks)
			}
			if doc.AlignReport != nil {
				fmt.Fprintf(a.Stdout, "align-islands: %d/%d islands aligned\n", doc.AlignReport.AlignedIslands, doc.AlignReport.Islands)
			}
			if doc.OverlapFix != nil {
				fmt.Fprintf(a.Stdout, "fix-overlaps: overlaps %d -> %d (fixed=%v, islands=%d, margin=%dpx@%dpx)\n",
					doc.OverlapFix.OverlapsBefore, doc.OverlapFix.OverlapsAfter, doc.OverlapFix.Fixed, doc.OverlapFix.Islands, doc.OverlapFix.Margin, doc.OverlapFix.Size)
			}
			if doc.MarginAudit != nil {
				fmt.Fprintf(a.Stdout, "margin-audit: passed=%v, islands=%d, min-observed=%.2f px, required=%.1f px @ %dpx (island-violations=%d, border-violations=%d)\n",
					doc.MarginAudit.Passed, doc.MarginAudit.Islands, doc.MarginAudit.MinObservedPx, doc.MarginAudit.MinGutterPx, doc.MarginAudit.TexSize,
					len(doc.MarginAudit.IslandViolations), len(doc.MarginAudit.BorderViolations))
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// packOverlapDiags warns of each object whose UVs still overlap after packing, given how many triangles of each do.
func packOverlapDiags(file string, overlaps map[string]int) []diag.Diagnostic {
	var ds []diag.Diagnostic
	for _, id := range clicore.SortedKeys(overlaps) {
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Warning, Code: diag.CodeUVOverlap, Stage: diag.StageBuild, File: file, Object: id,
			Message: fmt.Sprintf("%d triangles still overlap others in UV space after packing, as in an island folded over itself, so a bake writes several surfaces into the same texels", overlaps[id]),
			Fix:     "unwrap the object again with -project slim, which cuts an island until it lies nowhere over itself, or leave it when the overlap is meant, as for mirrored halves that share a texture",
		})
	}
	return ds
}

func parseUVPairFlag(flagName, raw string, allowSingle bool) (x, y float64, set bool, err error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, 0, false, nil
	}
	parts := strings.Split(raw, ",")
	if len(parts) == 1 && allowSingle {
		v, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, 0, false, clicore.Usagef("%s expects sx[,sy] numbers, got %q", flagName, raw)
		}
		return v, v, true, nil
	}
	if len(parts) != 2 {
		if allowSingle {
			return 0, 0, false, clicore.Usagef("%s expects sx or sx,sy, got %q", flagName, raw)
		}
		return 0, 0, false, clicore.Usagef("%s expects du,dv, got %q", flagName, raw)
	}
	x, err1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	y, err2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err1 != nil || err2 != nil || math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) {
		return 0, 0, false, clicore.Usagef("%s expects finite numbers, got %q", flagName, raw)
	}
	return x, y, true, nil
}

func parseSnapPixelsFlag(raw string) (w, h int, set bool, err error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, 0, false, nil
	}
	parts := strings.Split(raw, ",")
	if len(parts) > 2 {
		return 0, 0, false, clicore.Usagef("-snap-pixels expects w or w,h, got %q", raw)
	}
	var dims [2]int
	for i, p := range parts {
		n, perr := strconv.Atoi(strings.TrimSpace(p))
		if perr != nil || n < 1 || n > 16384 {
			return 0, 0, false, clicore.Usagef("-snap-pixels expects pixel sizes between 1 and 16384, got %q", raw)
		}
		dims[i] = n
	}
	if len(parts) == 1 {
		dims[1] = dims[0]
	}
	return dims[0], dims[1], true, nil
}

func parseUVSelectFlag(raw string) (sceneuvstitch.UVSelection, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return sceneuvstitch.UVSelection{}, nil
	}
	parts := strings.Split(raw, ",")
	if len(parts) != 4 {
		return sceneuvstitch.UVSelection{}, clicore.Usagef("-uv-select expects umin,vmin,umax,vmax, got %q", raw)
	}
	var box [4]float64
	for i, p := range parts {
		v, perr := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if perr != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return sceneuvstitch.UVSelection{}, clicore.Usagef("-uv-select expects finite numbers, got %q", raw)
		}
		box[i] = v
	}
	if box[0] > box[2] || box[1] > box[3] {
		return sceneuvstitch.UVSelection{}, clicore.Usagef("-uv-select needs umin <= umax and vmin <= vmax, got %q", raw)
	}
	return sceneuvstitch.UVSelection{Box: box, HasBox: true}, nil
}

func WriteBytesAtomic(path string, data []byte) (err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := atomicfile.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() {
		if err != nil {
			f.Close()
			os.Remove(tmp)
		}
	}()
	if _, err = f.Write(data); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

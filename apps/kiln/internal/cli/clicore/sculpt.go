package clicore

import (
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetopology"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

type SculptResult struct {
	JSONResult
	// DeviceDoc is where the field was meshed (-device).
	DeviceDoc
	Input string `json:"input"`
	// Params and Seed are the file's params and seed the mesh was built with, after -param and -seed.
	Params map[string]float64 `json:"params,omitempty"`
	Seed   int64              `json:"seed,omitempty"`
	File   string             `json:"file,omitempty"`
	// Sidecars are the files an .obj, .fbx, .usda or .usdc output references, written beside it: an .obj's material library and base colour maps, and the baked maps of an .fbx, .usda or .usdc.
	Sidecars []string `json:"sidecars,omitempty"`
	Format   string   `json:"format,omitempty"`
	Preview  string   `json:"preview,omitempty"`
	Fast     bool     `json:"fast,omitempty"`
	// Legend is the legend (the preview's name with .legend.json in place of its extension) written next to a -preview-by preview: the view, and each owner's id, name, line, colour, vertex share and screen centroid.
	Legend    string `json:"legend,omitempty"`
	Bytes     int    `json:"bytes,omitempty"`
	Triangles int    `json:"triangles"`
	Vertices  int    `json:"vertices"`
	// Resolution and Voxel are the grid the surface was sampled on: voxels along the longest side of the sampled box, and one voxel's edge in metres. SampledTriangles is the triangle count of the extracted surface, before -decimate, -target-tris or the file's triangles reduced it.
	Resolution       int     `json:"resolution"`
	Voxel            float64 `json:"voxel"`
	SampledTriangles int     `json:"sampledTriangles"`
	// FeatureVertices is how many extracted vertices dual contouring placed on a crease or corner of a sharp primitive, counted before decimation; absent without one.
	FeatureVertices int                                   `json:"featureVertices,omitempty"`
	UVCharts        int                                   `json:"uvCharts,omitempty"`
	Bounds          *scenecore4.Box                       `json:"bounds,omitempty"`
	Topology        map[string]scenetopology.TopologyInfo `json:"topology,omitempty"`
	// Materials lists the materials the mesh uses, with the triangles each covers: one per part in a .glb, .fbx, .dae or USD file, while the other formats stay one mesh.
	Materials []scenesculpt.SculptMaterialUse `json:"materials,omitempty"`
	// Paints lists every paint primitive (op: paint) with the final vertices it colours.
	Paints []scenesculpt.SculptPaintUse `json:"paints,omitempty"`
	// Snaps lists every anchor surface snapping moved (a primitive's pos, a capsule's a, a tube point's pos) with where it ended up in sculpt space and how far it moved, so a scene can place things against the surface.
	Snaps []scenesculpt.SculptSnapUse `json:"snaps,omitempty"`
	// Frames lists the sculpt's local frames in file order, each with its world transform in sculpt space (a column-major 4x4 matrix) with Pose, the -pose applied, if any.
	Frames []scenesculpt.SculptFrameInfo `json:"frames,omitempty"`
	Pose   string                        `json:"pose,omitempty"`
	// VertexColors reports whether the mesh carries blended per-vertex colours; it is false when they were baked into ColorTexture instead.
	VertexColors bool `json:"vertexColors"`
	// ColorTexture reports the base-colour texture the blended colours were baked into, with -color-texture.
	ColorTexture *scenesculpt.SculptColorTexture `json:"colorTexture,omitempty"`
	// NormalMap reports the tangent-space normal map the detail was baked into, with -normal-map.
	NormalMap *scenesculpt.SculptNormalMap `json:"normalMap,omitempty"`
	// AOMap reports the SDF ambient-occlusion map baked with -ao-map or packed into -orm-map.
	AOMap *scenesculpt.SculptAOMap `json:"aoMap,omitempty"`
	// ORMMap reports the packed occlusion/roughness/metallic map baked with -orm-map.
	ORMMap *scenesculpt.SculptORMMap `json:"ormMap,omitempty"`
	// EmissiveMap reports the emissive map that carries the light of a sculpt with gradients or glows.
	EmissiveMap *scenesculpt.SculptLightMap `json:"emissiveMap,omitempty"`
	// BakedTexels counts the texels of those maps by the device that baked them, with -device gpu or auto.
	BakedTexels *scenesculpt.SculptBakeTexels `json:"bakedTexels,omitempty"`
	// Bones lists the skeleton the mesh is skinned to, in file order, with the vertices each bone influences; MaxInfluences is the most bones weighting one vertex.
	Bones         []scenesculpt.SculptBoneInfo `json:"bones,omitempty"`
	MaxInfluences int                          `json:"maxInfluences,omitempty"`
	// Owners lists every primitive (each copy of a repeated one) with the share of the final mesh's vertices it owns, the largest of its shape weights; a primitive owning none is also a sculpt-primitive-buried note.
	Owners []scenesculpt.SculptOwnerUse `json:"owners,omitempty"`
	// Shells lists the separate shells (groups with surface: separate), in group declaration order and then member order, each with its own grid, triangles and area; Resolution, Voxel and SampledTriangles above are the main solid's grid and every surface's triangles together, and MainSurface the main solid's own triangles and area when there are shells.
	Shells      []scenesculpt.SculptShellInfo  `json:"shells,omitempty"`
	MainSurface *scenesculpt.SculptSurfaceInfo `json:"mainSurface,omitempty"`
	// Shapes lists the file's shapes, in file order, each written as the morph target of its name: the vertices it moves and how far, and what kiln found wrong with it. PreviewShape is the shape the -preview shows at full weight.
	Shapes       []scenesculpt.SculptShapeInfo `json:"shapes,omitempty"`
	PreviewShape string                        `json:"previewShape,omitempty"`
	// Fur lists the coats of fur the file's fur keys grew, each one primitive of a .glb over the triangles above, which do not count it.
	Fur []authorbuild.SculptFurInfo `json:"fur,omitempty"`
}

func IsSculptPath(p string) bool {
	l := strings.ToLower(p)
	return strings.HasSuffix(l, ".sculpt.yaml") || strings.HasSuffix(l, ".sculpt.yml")
}

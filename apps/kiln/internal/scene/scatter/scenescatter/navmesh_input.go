package scenescatter

// navSurfaceExtrasKey is author.SurfaceExtrasKey, the glTF material extras key `kiln surfacetype` writes; author imports scene, so the name is repeated here and the CLI test TestNavMeshAreasCLI, reading surfacetype's tags back, holds the two together.
const NavSurfaceExtrasKey = "kiln_surface"

// NavMaterial is a material the walkable triangles are drawn with: its name and the surface `kiln surfacetype` tagged it with, empty when untagged.
type NavMaterial struct {
	Name    string `json:"name"`
	Surface string `json:"surface,omitempty"`
}

// NavMeshInput is the world-space triangles BuildNavMesh reads, in the same order, each with the index of its material in Materials and the object that draws it.
type NavMeshInput struct {
	Tris        [][3][3]float64
	TriMaterial []int
	Materials   []NavMaterial
	// TriObject is the id of the object each triangle belongs to, as WorldMeshes owns it.
	TriObject []string
}

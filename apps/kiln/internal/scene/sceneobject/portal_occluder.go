package sceneobject

// OccluderMesh holds the raw triangle buffers of a greedy-meshed conservative occluder proxy.
type OccluderMesh struct {
	Positions [][3]float64
	Normals   [][3]float64
	Indices   []uint32
}

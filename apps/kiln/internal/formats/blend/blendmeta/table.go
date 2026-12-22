package blendmeta

// The cube table follows Bloomenthal's implicit surface polygonizer (Jules Bloomenthal, "An Implicit Surface Polygonizer", Graphics Gems IV, 1994): each of a cube's 256 corner configurations gets its polygons by walking clockwise from edge to edge around the faces they cross. A cube's corners are numbered by their offsets, x in bit 2 (left, right), y in bit 1 (bottom, top) and z in bit 0 (near, far), and a corner's bit is set when it is outside the surface, as Blender's polygons come out.

// Cube faces.
const (
	faceL = iota
	faceR
	faceB
	faceT
	faceN
	faceF
)

// Cube edges, named by the two faces they join.
const (
	edgeLB = iota
	edgeLT
	edgeLN
	edgeLF
	edgeRB
	edgeRT
	edgeRN
	edgeRF
	edgeBN
	edgeBF
	edgeTN
	edgeTF
)

// edgeCorners are each edge's two corners, the first nearer the origin.
var edgeCorners = [12][2]int{
	{0, 1}, {2, 3}, {0, 2}, {1, 3},
	{4, 5}, {6, 7}, {4, 6}, {5, 7},
	{0, 4}, {1, 5}, {2, 6}, {3, 7},
}

// edgeFaces are the two faces each edge joins, Bloomenthal's left face and right face of it.
var edgeFaces = [12][2]int{
	{faceB, faceL}, {faceL, faceT}, {faceL, faceN}, {faceF, faceL},
	{faceR, faceB}, {faceT, faceR}, {faceN, faceR}, {faceR, faceF},
	{faceN, faceB}, {faceB, faceF}, {faceT, faceN}, {faceF, faceT},
}

// nextEdge is the edge after e, clockwise around face f.
func nextEdge(e, f int) int {
	pick := func(on int, a, b int) int {
		if f == on {
			return a
		}
		return b
	}
	switch e {
	case edgeLB:
		return pick(faceL, edgeLF, edgeBN)
	case edgeLT:
		return pick(faceL, edgeLN, edgeTF)
	case edgeLN:
		return pick(faceL, edgeLB, edgeTN)
	case edgeLF:
		return pick(faceL, edgeLT, edgeBF)
	case edgeRB:
		return pick(faceR, edgeRN, edgeBF)
	case edgeRT:
		return pick(faceR, edgeRF, edgeTN)
	case edgeRN:
		return pick(faceR, edgeRT, edgeBN)
	case edgeRF:
		return pick(faceR, edgeRB, edgeTF)
	case edgeBN:
		return pick(faceB, edgeRB, edgeLN)
	case edgeBF:
		return pick(faceB, edgeLB, edgeRF)
	case edgeTN:
		return pick(faceT, edgeLT, edgeRN)
	default: // edgeTF
		return pick(faceT, edgeRT, edgeLF)
	}
}

// cubePolygons lists, for each corner configuration, its polygons as the cube edges their corners lie on.
var cubePolygons = makeCubeTable()

func makeCubeTable() [256][][]int {
	var table [256][][]int
	for cfg := range 256 {
		out := func(c int) bool { return cfg>>c&1 == 1 }
		crosses := func(e int) bool { return out(edgeCorners[e][0]) != out(edgeCorners[e][1]) }
		var done [12]bool
		for start := range 12 {
			if done[start] || !crosses(start) {
				continue
			}
			// Begin on the edge's right face when its first corner is outside, else on its left face.
			face := edgeFaces[start][0]
			if out(edgeCorners[start][0]) {
				face = edgeFaces[start][1]
			}
			var poly []int
			for e := start; ; {
				e = nextEdge(e, face)
				done[e] = true
				if !crosses(e) {
					continue
				}
				poly = append([]int{e}, poly...)
				if e == start {
					break
				}
				if face == edgeFaces[e][0] {
					face = edgeFaces[e][1]
				} else {
					face = edgeFaces[e][0]
				}
			}
			table[cfg] = append(table[cfg], poly)
		}
	}
	return table
}

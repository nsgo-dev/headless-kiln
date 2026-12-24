// Package gnmesh evaluates the mesh operations, topology and sampling nodes of Blender's geometry nodes: the topology lookups (Corners of Vertex, Face and Edge, Edges of Vertex and Corner, Face of Corner, Vertex of Corner, Offset Corner in Face) and the mesh measures (UV Tangent, Pack UV Islands, Edge Angle, Edge Neighbors, Edge Vertices, Face Area, Is Face Planar, Face Neighbors, Vertex Neighbors, Mesh Island); the field statistics (Accumulate Field, Evaluate at Index, Evaluate on Domain, Field Average, Field Variance, Field Min & Max, Attribute Statistic, Sample Index); and the nodes that walk the mesh or its positions (Blur Attribute, Face Group Boundaries, Edges to Face Groups, Shortest Edge Paths, Edge Paths to Selection, Index of Nearest); the mesh operations Flip Faces, Split Edges, Scale Elements, Triangulate, Extrude Mesh, Dual Mesh, Convex Hull, Mesh Boolean, Subdivide Mesh and Subdivision Surface, Cluster by Connected and Cluster by Distance, and Merge by Distance and Merge Points; UV Unwrap; Distribute Points on Faces; and the samplers Geometry Proximity, Sample Nearest, Sample Nearest Surface, Raycast and Sample UV Surface.
//
// Written from the Blender manual and the values Blender 5.2 evaluates for testdata/gen/make_field_fixtures.py and, in testdata/gen/mesh, make_topo_fixtures.py, make_meshop_fixtures.py, make_sample_fixtures.py, make_tri_fixtures.py, make_subdiv_fixtures.py, make_extrude_fixtures.py, make_dual_fixtures.py, make_hull_fixtures.py, make_tangent_fixtures.py (UV Tangent and Pack UV Islands), make_merge_fixtures.py, make_uvunwrap_fixtures.py, make_boolean_fixtures.py, make_bevel_fixtures.py and make_distribute_fixtures.py, without reference to Blender's source code.
package gnmesh

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"

// Nodes returns the node types the package evaluates.
func Nodes() gn.Registry {
	index := func(keys ...string) map[string]gn.Implicit {
		m := map[string]gn.Implicit{}
		for _, k := range keys {
			m[k] = gn.ImplicitIndex
		}
		return m
	}
	return gn.Registry{
		"GeometryNodeCornersOfVertex":          {Exec: cornersOfVertex, Implicit: index("Vertex Index")},
		"GeometryNodeCornersOfFace":            {Exec: cornersOfFace, Implicit: index("Face Index")},
		"GeometryNodeCornersOfEdge":            {Exec: cornersOfEdge, Implicit: index("Edge Index")},
		"GeometryNodeEdgesOfVertex":            {Exec: edgesOfVertex, Implicit: index("Vertex Index")},
		"GeometryNodeEdgesOfCorner":            {Exec: edgesOfCorner, Implicit: index("Corner Index")},
		"GeometryNodeFaceOfCorner":             {Exec: faceOfCorner, Implicit: index("Corner Index")},
		"GeometryNodeVertexOfCorner":           {Exec: vertexOfCorner, Implicit: index("Corner Index")},
		"GeometryNodeOffsetCornerInFace":       {Exec: offsetCornerInFace, Implicit: index("Corner Index")},
		"GeometryNodeInputMeshEdgeAngle":       {Exec: edgeAngle},
		"GeometryNodeInputMeshEdgeNeighbors":   {Exec: edgeNeighbors},
		"GeometryNodeInputMeshEdgeVertices":    {Exec: edgeVertices},
		"GeometryNodeInputMeshFaceArea":        {Exec: faceArea},
		"GeometryNodeUVTangent":                {Exec: uvTangent},
		"GeometryNodeUVPackIslands":            {Exec: uvPackIslands},
		"GeometryNodeUVUnwrap":                 {Exec: uvUnwrap},
		"GeometryNodeInputMeshFaceIsPlanar":    {Exec: faceIsPlanar},
		"GeometryNodeInputMeshFaceNeighbors":   {Exec: faceNeighbors},
		"GeometryNodeInputMeshVertexNeighbors": {Exec: vertexNeighbors},
		"GeometryNodeInputMeshIsland":          {Exec: meshIsland},
		"GeometryNodeAccumulateField":          {Exec: accumulateField},
		"GeometryNodeFieldAtIndex":             {Exec: fieldAtIndex},
		"GeometryNodeFieldOnDomain":            {Exec: fieldOnDomain},
		"GeometryNodeFieldAverage":             {Exec: fieldAverage},
		"GeometryNodeFieldVariance":            {Exec: fieldVariance},
		"GeometryNodeFieldMinAndMax":           {Exec: fieldMinAndMax},
		"GeometryNodeAttributeStatistic":       {Exec: attributeStatistic},
		"GeometryNodeSampleIndex":              {Exec: sampleIndex},
		"GeometryNodeBlurAttribute":            {Exec: blurAttribute},
		"GeometryNodeMeshFaceSetBoundaries":    {Exec: faceGroupBoundaries},
		"GeometryNodeEdgesToFaceGroups":        {Exec: edgesToFaceGroups},
		"GeometryNodeInputShortestEdgePaths":   {Exec: shortestEdgePaths},
		"GeometryNodeEdgePathsToSelection":     {Exec: edgePathsToSelection},
		"GeometryNodeIndexOfNearest":           {Exec: indexOfNearest, Implicit: map[string]gn.Implicit{"Position": gn.ImplicitPosition}},
		"GeometryNodeFlipFaces":                {Exec: flipFaces},
		"GeometryNodeSplitEdges":               {Exec: splitEdges},
		"GeometryNodeTriangulate":              {Exec: triangulate},
		"GeometryNodeSubdivideMesh":            {Exec: subdivideMesh},
		"GeometryNodeSubdivisionSurface":       {Exec: subdivisionSurface},
		"GeometryNodeConvexHull":               {Exec: convexHull},
		"GeometryNodeMeshBoolean":              {Exec: meshBoolean},
		"GeometryNodeMeshBevel":                {Exec: meshBevel},
		"GeometryNodeDualMesh":                 {Exec: dualMesh},
		"GeometryNodeExtrudeMesh":              {Exec: extrudeMesh, Implicit: map[string]gn.Implicit{"Offset": gn.ImplicitNormal}},
		"GeometryNodeScaleElements":            {Exec: scaleElements, Implicit: map[string]gn.Implicit{"Center": gn.ImplicitPosition}},
		"GeometryNodeClusterByConnected":       {Exec: clusterByConnected, Implicit: map[string]gn.Implicit{"Position": gn.ImplicitPosition}},
		"GeometryNodeClusterByDistance":        {Exec: clusterByDistance, Implicit: map[string]gn.Implicit{"Position": gn.ImplicitPosition}},
		"GeometryNodeMergeByDistance":          {Exec: mergeByDistance},
		"GeometryNodeMergePoints":              {Exec: mergePoints, Implicit: map[string]gn.Implicit{"Merge ID": gn.ImplicitIndex}},
		"GeometryNodeProximity":                {Exec: proximity, Implicit: map[string]gn.Implicit{"Source Position": gn.ImplicitPosition}},
		"GeometryNodeSampleNearest":            {Exec: sampleNearest, Implicit: map[string]gn.Implicit{"Sample Position": gn.ImplicitPosition}},
		"GeometryNodeSampleNearestSurface":     {Exec: sampleNearestSurface, Implicit: map[string]gn.Implicit{"Sample Position": gn.ImplicitPosition}},
		"GeometryNodeRaycast":                  {Exec: raycast, Implicit: map[string]gn.Implicit{"Source Position": gn.ImplicitPosition}},
		"GeometryNodeSampleUVSurface":          {Exec: sampleUVSurface},
		"GeometryNodeDistributePointsOnFaces":  {Exec: distributePointsOnFaces},
	}
}

package blendgeo

import (
	"strings"
	"testing"
)

// TestImportMeshNodes holds Import STL, and Import OBJ of a file of triangles without normals, to the geometry sets Blender evaluates.
func TestImportMeshNodes(t *testing.T) { checkGeometryFixture(t, "import/import_mesh_b52") }

// TestImportOBJ holds Import OBJ to what Blender evaluates: of a file of quads and a pentagon with normals, texture coordinates and materials, and of one of n-gons in groups and smoothing groups whose second object uses vertices of the first, which Blender numbers in the order the file lists them. Custom normals are held to four steps of the 16-bit numbers Blender stores them as, as for Set Mesh Normal.
func TestImportOBJ(t *testing.T) {
	geomTol = func(name, attr string) float64 {
		if strings.HasSuffix(attr, "mesh custom_normal") {
			return 4
		}
		return floatTol
	}
	t.Cleanup(func() { geomTol = nil })
	checkGeometryFixture(t, "import/obj_b52")
}

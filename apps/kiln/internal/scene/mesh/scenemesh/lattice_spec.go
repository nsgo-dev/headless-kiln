package scenemesh

import (
	"reflect"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
)

// LatticeFormat describes the FFD lattice file, reflected from the Go types ParseLatticeYAML decodes, for kiln spec lattice.
func LatticeFormat() (*formspec.Format, error) {
	names := map[string]string{"LatticeSpec": "File", "LatticeOffset": "Offset"}
	root, _, err := formspec.FromStruct(reflect.TypeFor[LatticeSpec](), formspec.StructOptions{
		Name: func(n string) string {
			if m, ok := names[n]; ok {
				return m
			}
			return n
		},
		Notes: map[string]formspec.Note{
			"LatticeSpec.dims":    {Required: true, Doc: "control points along x, y, z, each 2.." + strconv.Itoa(maxLatticeDim)},
			"LatticeSpec.interp":  {Default: string(LatticeInterpBernstein), Enum: []string{string(LatticeInterpBernstein), string(LatticeInterpLinear)}, Doc: "bernstein bends the whole mesh smoothly, linear only the cells around a point"},
			"LatticeSpec.points":  {Unit: "m", Doc: "one displacement per control point, x slowest and z fastest, exactly x*y*z of them"},
			"LatticeSpec.offsets": {Doc: "sparse displacements added to points"},
			"LatticeOffset.i":     {Doc: "control point along x, from 0"},
			"LatticeOffset.j":     {Doc: "along y"},
			"LatticeOffset.k":     {Doc: "along z"},
			"LatticeOffset.delta": {Unit: "m"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "lattice",
		Title: "kiln lattice: *.lattice.yaml, free-form deformation grids stretched over a mesh's world bounds; apply with kiln mesh <model> -lattice <file> -o out.glb (kiln lattice builds its grid from flags instead)",
		Notes: []string{
			"Types: s string, i integer, n number, vN N numbers, [t] list. ! required, =default. Metres, world axes; an undisplaced point leaves the mesh where it is.",
		},
		Root:    root,
		Example: latticeExample,
	}, nil
}

const latticeExample = `dims: [2, 3, 2]
interp: bernstein
offsets:
  - {i: 0, j: 2, k: 0, delta: [-0.1, 0, -0.1]}
  - {i: 1, j: 2, k: 1, delta: [0.1, 0, 0.1]}
`

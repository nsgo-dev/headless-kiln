// Package gnvolume evaluates the volume nodes of Blender's geometry nodes on the sparse grids of package gn: Volume Cube, Cube Grid Topology, Get and Store Named Grid, Grid Info, Grid to Points, Sample Grid, Sample Grid Index, Set Grid Background and Set Grid Transform; Field to Grid and the Voxel Index input, Grid Gradient, Divergence, Curl and Laplacian, Voxelize Grid and Clip Grid; Prune Grid, Dilate and Erode Grid, Grid Mean and Grid Median; Grid to Mesh, Volume to Mesh, Mesh to Volume and Mesh to Density Grid; Mesh to SDF Grid, Points to SDF Grid, Points to Volume and SDF Grid Boolean; SDF Grid Offset, Mean, Median, Laplacian, Mean Curvature and Fillet; Distribute Points in Grid and in Volume; Grid Advect; and Import VDB, through NSGo Game's OpenVDB reader.
//
// Written from the Blender manual (Geometry Nodes > Volume) and the values Blender 5.2 evaluates for testdata/gen/volume/make_volume_fixtures.py, make_volume_ops_fixtures.py, make_volume_filter_fixtures.py, make_volume_mesh_fixtures.py, make_volume_sdf_fixtures.py, make_volume_sdffilter_fixtures.py, make_volume_distribute_fixtures.py and make_volume_import_fixtures.py, without reference to Blender's or OpenVDB's source code.
package gnvolume

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// Nodes returns the node types the package evaluates.
func Nodes() gn.Registry {
	return gn.Registry{
		"GeometryNodeVolumeCube":               {Exec: volumeCube},
		"GeometryNodeCubeGridTopology":         {Exec: cubeGridTopology},
		"GeometryNodeGetNamedGrid":             {Exec: getNamedGrid},
		"GeometryNodeStoreNamedGrid":           {Exec: storeNamedGrid},
		"GeometryNodeGridInfo":                 {Exec: gridInfo},
		"GeometryNodeGridToPoints":             {Exec: gridToPoints},
		"GeometryNodeSampleGrid":               {Exec: sampleGrid, Implicit: map[string]gn.Implicit{"Position": gn.ImplicitPosition}},
		"GeometryNodeSampleGridIndex":          {Exec: sampleGridIndex},
		"GeometryNodeSetGridBackground":        {Exec: setGridBackground},
		"GeometryNodeSetGridTransform":         {Exec: setGridTransform},
		"GeometryNodeFieldToGrid":              {Exec: fieldToGrid},
		"GeometryNodeInputVoxelIndex":          {Exec: inputVoxelIndex},
		"GeometryNodeGridGradient":             {Exec: gridGradient},
		"GeometryNodeGridDivergence":           {Exec: gridDivergence},
		"GeometryNodeGridCurl":                 {Exec: gridCurl},
		"GeometryNodeGridLaplacian":            {Exec: gridLaplacian},
		"GeometryNodeGridVoxelize":             {Exec: gridVoxelize},
		"GeometryNodeGridClip":                 {Exec: gridClip},
		"GeometryNodeGridPrune":                {Exec: gridPrune},
		"GeometryNodeGridDilateAndErode":       {Exec: gridDilateErode},
		"GeometryNodeGridMean":                 {Exec: gridMean},
		"GeometryNodeGridMedian":               {Exec: gridMedian},
		"GeometryNodeGridToMesh":               {Exec: gridToMesh},
		"GeometryNodeVolumeToMesh":             {Exec: volumeToMesh},
		"GeometryNodeMeshToVolume":             {Exec: meshToVolume},
		"GeometryNodeMeshToDensityGrid":        {Exec: meshToDensityGrid},
		"GeometryNodeMeshToSDFGrid":            {Exec: meshToSDFGrid},
		"GeometryNodePointsToSDFGrid":          {Exec: pointsToSDFGrid},
		"GeometryNodePointsToVolume":           {Exec: pointsToVolume},
		"GeometryNodeSDFGridBoolean":           {Exec: sdfGridBoolean},
		"GeometryNodeSDFGridOffset":            {Exec: sdfGridOffset},
		"GeometryNodeSDFGridMean":              {Exec: sdfGridMean},
		"GeometryNodeSDFGridMedian":            {Exec: sdfGridMedian},
		"GeometryNodeSDFGridLaplacian":         {Exec: sdfGridLaplacian},
		"GeometryNodeSDFGridMeanCurvature":     {Exec: sdfGridMeanCurvature},
		"GeometryNodeSDFGridFillet":            {Exec: sdfGridFillet},
		"GeometryNodeGridAdvect":               {Exec: gridAdvect},
		"GeometryNodeDistributePointsInGrid":   {Exec: distributePointsInGrid},
		"GeometryNodeDistributePointsInVolume": {Exec: distributePointsInVolume},
		"GeometryNodeImportVDB":                {Exec: importVDB},
	}
}

// grid returns the grid input key carries, nil for none; a field that varies, which Blender shows as an invalid link into a grid socket, is an error.
func grid(x *gn.Exec, key string) (*gn.Grid, error) {
	v, err := x.In(key)
	if err != nil {
		return nil, err
	}
	if v.Grid == nil && v.Field != nil && !v.Field.IsSingle() {
		return nil, fmt.Errorf("the input %s is a %s field, not a %s grid", key, v.Type, v.Type)
	}
	return v.Grid, nil
}

// dataType is the grid type the node's data type setting picks.
func dataType(x *gn.Exec) (gn.Type, error) {
	t, ok := gn.GridTypeOf(x.Prop("custom1"))
	if !ok {
		return gn.TNone, fmt.Errorf("grids of data type %d are not evaluated", x.Prop("custom1"))
	}
	return t, nil
}

// setGrid sets output key to grid g of the node's data type.
func setGrid(x *gn.Exec, key string, t gn.Type, g *gn.Grid) {
	x.Set(key, gn.GridSocketValue(t, g))
}

// volumeCube fills a box of voxels with the density field: Resolution voxels along each axis, their centres from Min to Max, each with the density at its position. A voxel whose density is the background is left inactive, and blocks of voxels alike are kept as tiles. A resolution under 2 or an empty extent makes no volume.
func volumeCube(x *gn.Exec) error {
	var res [3]int
	for a, k := range []string{"Resolution X", "Resolution Y", "Resolution Z"} {
		r, err := x.Single(k, gn.TInt)
		if err != nil {
			return err
		}
		res[a] = int(r.I[0])
	}
	lo, err := x.Single("Min", gn.TVector)
	if err != nil {
		return err
	}
	hi, err := x.Single("Max", gn.TVector)
	if err != nil {
		return err
	}
	bg, err := x.Single("Background", gn.TFloat)
	if err != nil {
		return err
	}
	density, err := x.Field("Density", gn.TFloat)
	if err != nil {
		return err
	}
	l, h := lo.Vec(0), hi.Vec(0)
	min3, max3 := [3]float32{l.X, l.Y, l.Z}, [3]float32{h.X, h.Y, h.Z}
	var size [3]float64
	for a := range 3 {
		if res[a] < 2 {
			x.Set("Volume", gn.GeometryValue(&gn.Geometry{}))
			return nil
		}
		// The voxel size is worked out in double precision, as the sampled grids show.
		size[a] = (float64(max3[a]) - float64(min3[a])) / float64(res[a]-1)
		if !(size[a] > 0) {
			x.Set("Volume", gn.GeometryValue(&gn.Geometry{}))
			return nil
		}
	}
	if float64(res[0])*float64(res[1])*float64(res[2]) > maxVoxels {
		return fmt.Errorf("its %dx%dx%d voxels are more than kiln makes, %d", res[0], res[1], res[2], maxVoxels)
	}
	n := res[0] * res[1] * res[2]
	g := gn.NewGrid(gn.TFloat, gn.GridValue{float64(bg.F[0])})
	g.Transform = [16]float64{size[0], 0, 0, 0, 0, size[1], 0, 0, 0, 0, size[2], 0, float64(min3[0]), float64(min3[1]), float64(min3[2]), 1}
	pc := &gn.PointCloud{}
	pos := gn.NewArray(gn.TVector, n)
	i := 0
	for a := range res[0] {
		for b := range res[1] {
			for c := range res[2] {
				// The density is evaluated at positions worked out in single precision.
				pos.SetVec(i, gn.Vec3{X: min3[0] + float32(a)*float32(size[0]), Y: min3[1] + float32(b)*float32(size[1]), Z: min3[2] + float32(c)*float32(size[2])})
				i++
			}
		}
	}
	pc.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: pos})
	d, err := gn.NewContext(pc, gn.Point).EvalFull(density)
	if err != nil {
		return fmt.Errorf("its density: %w", err)
	}
	i = 0
	for a := range res[0] {
		for b := range res[1] {
			for c := range res[2] {
				v := gn.GridValue{float64(d.Float(i))}
				if v != g.Background {
					g.Set([3]int32{int32(a), int32(b), int32(c)}, v, true)
				}
				i++
			}
		}
	}
	g.Prune()
	x.Set("Volume", gn.GeometryValue(&gn.Geometry{Volume: &gn.Volume{Grids: []gn.NamedGrid{{Name: "density", Grid: g}}}}))
	return nil
}

// cubeGridTopology makes a boolean grid whose active voxels, each true, are the Resolution voxels along each axis from index Min, the box from Bounds Min to Bounds Max divided among them: index Min's voxel sits at Bounds Min and each is (Bounds Max - Bounds Min) / Resolution a side. A resolution under 1 or an extent that is not positive makes no grid.
func cubeGridTopology(x *gn.Exec) error {
	lo, err := x.Single("Bounds Min", gn.TVector)
	if err != nil {
		return err
	}
	hi, err := x.Single("Bounds Max", gn.TVector)
	if err != nil {
		return err
	}
	res, err := ints(x, "Resolution X", "Resolution Y", "Resolution Z")
	if err != nil {
		return err
	}
	mn, err := ints(x, "Min X", "Min Y", "Min Z")
	if err != nil {
		return err
	}
	l, h := lo.Vec(0), hi.Vec(0)
	min3, max3 := [3]float32{l.X, l.Y, l.Z}, [3]float32{h.X, h.Y, h.Z}
	var size [3]float64
	n := 1
	for a := range 3 {
		size[a] = (float64(max3[a]) - float64(min3[a])) / float64(res[a])
		if res[a] < 1 || !(size[a] > 0) {
			setGrid(x, "Topology", gn.TBool, nil)
			return nil
		}
		if n *= int(res[a]); n > maxVoxels {
			return fmt.Errorf("its %dx%dx%d voxels are more than kiln makes, %d", res[0], res[1], res[2], maxVoxels)
		}
	}
	g := gn.NewGrid(gn.TBool, gn.GridValue{})
	var t [3]float64
	for a := range 3 {
		t[a] = float64(min3[a]) - float64(mn[a])*size[a]
	}
	g.Transform = [16]float64{size[0], 0, 0, 0, 0, size[1], 0, 0, 0, 0, size[2], 0, t[0], t[1], t[2], 1}
	for a := range res[0] {
		for b := range res[1] {
			for c := range res[2] {
				g.Set([3]int32{mn[0] + a, mn[1] + b, mn[2] + c}, gn.GridValue{1}, true)
			}
		}
	}
	setGrid(x, "Topology", gn.TBool, g)
	return nil
}

// ints reads the single integer inputs keys.
func ints(x *gn.Exec, keys ...string) ([3]int32, error) {
	var out [3]int32
	for a, k := range keys {
		v, err := x.Single(k, gn.TInt)
		if err != nil {
			return out, err
		}
		out[a] = v.I[0]
	}
	return out, nil
}

// maxVoxels is the most voxels a node fills, about half a gigabyte of grid.
const maxVoxels = 1 << 24

// getNamedGrid takes the volume's grid of the name out, leaving the volume without it when Remove is set; a name no grid has gives no grid.
func getNamedGrid(x *gn.Exec) error {
	t, err := dataType(x)
	if err != nil {
		return err
	}
	geo, err := x.Geometry("Volume")
	if err != nil {
		return err
	}
	name, err := x.Single("Name", gn.TString)
	if err != nil {
		return err
	}
	remove, err := x.Single("Remove", gn.TBool)
	if err != nil {
		return err
	}
	g, ok := geo.Volume.Grid(name.S[0])
	if ok && g.Type != t {
		g = nil
	}
	if ok && remove.B[0] {
		v := geo.Volume.Copy()
		for i, ng := range v.Grids {
			if ng.Name == name.S[0] {
				v.Grids = append(v.Grids[:i], v.Grids[i+1:]...)
				break
			}
		}
		geo = geo.Copy()
		geo.Volume = v
	}
	x.Set("Volume", gn.GeometryValue(geo))
	setGrid(x, "Grid", t, g)
	return nil
}

// storeNamedGrid adds the grid to the volume under the name, last, taking out a grid the volume had of that name; no grid leaves the volume as it is.
func storeNamedGrid(x *gn.Exec) error {
	geo, err := x.Geometry("Volume")
	if err != nil {
		return err
	}
	name, err := x.Single("Name", gn.TString)
	if err != nil {
		return err
	}
	g, err := grid(x, "Grid")
	if err != nil {
		return err
	}
	if g == nil || name.S[0] == "" {
		x.Set("Volume", gn.GeometryValue(geo))
		return nil
	}
	v := &gn.Volume{}
	if geo.Volume != nil {
		v = geo.Volume.Copy()
	}
	v.Grids = slices.DeleteFunc(v.Grids, func(ng gn.NamedGrid) bool { return ng.Name == name.S[0] })
	v.Grids = append(v.Grids, gn.NamedGrid{Name: name.S[0], Grid: g})
	geo = geo.Copy()
	geo.Volume = v
	x.Set("Volume", gn.GeometryValue(geo))
	return nil
}

// gridInfo gives the grid's transform from index space and its background value.
func gridInfo(x *gn.Exec) error {
	t, err := dataType(x)
	if err != nil {
		return err
	}
	g, err := grid(x, "Grid")
	if err != nil {
		return err
	}
	if g == nil {
		x.SetField("Transform", gn.Single(gn.MatValue(gn.Identity)))
		x.SetField("Background Value", gn.Single(gn.Zero(t)))
		return nil
	}
	x.SetField("Transform", gn.Single(gn.MatValue(mat32(g.Transform))))
	bg := gn.NewArray(t, 1)
	gn.SetGridValue(bg, 0, t, g.Background)
	x.SetField("Background Value", gn.Single(bg))
	return nil
}

func mat32(m [16]float64) gn.Mat4 {
	var out gn.Mat4
	for i, v := range m {
		out[i] = float32(v)
	}
	return out
}

// gridToPoints makes a point of each active tile and voxel, in Blender's order, at the centre of its first voxel, with its value, index, whether it is a tile and how many voxels a side it covers. No grid, or one with nothing active, makes a point cloud of no points.
func gridToPoints(x *gn.Exec) error {
	t, err := dataType(x)
	if err != nil {
		return err
	}
	g, err := grid(x, "Grid")
	if err != nil {
		return err
	}
	names := map[string]string{}
	types := map[string]gn.Type{"Value": t, "X": gn.TInt, "Y": gn.TInt, "Z": gn.TInt, "Is Tile": gn.TBool, "Extent": gn.TInt}
	for _, k := range []string{"Value", "X", "Y", "Z", "Is Tile", "Extent"} {
		names[k] = gn.NewAnonymous(k)
		x.SetField(k, gn.FromInput(types[k], gn.NamedInput{Name: names[k], Type: types[k]}))
	}
	var items []gn.GridItem
	if g != nil {
		items = g.Active()
	}
	n := len(items)
	pos := gn.NewArray(gn.TVector, n)
	arrays := map[string]*gn.Array{}
	for k, tt := range types {
		arrays[k] = gn.NewArray(tt, n)
	}
	for i, it := range items {
		p := g.IndexToObject([3]float64{float64(it.Coord[0]), float64(it.Coord[1]), float64(it.Coord[2])})
		pos.SetVec(i, gn.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		gn.SetGridValue(arrays["Value"], i, t, it.Value)
		arrays["X"].SetInt(i, it.Coord[0])
		arrays["Y"].SetInt(i, it.Coord[1])
		arrays["Z"].SetInt(i, it.Coord[2])
		arrays["Is Tile"].SetBool(i, it.Extent > 1)
		arrays["Extent"].SetInt(i, it.Extent)
	}
	pc := &gn.PointCloud{}
	pc.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: pos})
	for _, k := range []string{"Value", "X", "Y", "Z", "Is Tile", "Extent"} {
		pc.Set(&gn.Attribute{Name: names[k], Domain: gn.Point, DataType: gn.DataTypeOf(types[k]), Data: arrays[k]})
	}
	x.Set("Points", gn.GeometryValue(&gn.Geometry{Points: pc}))
	return nil
}

// The Sample Grid node's interpolations, as files saved from Blender 5.2 number them.
const (
	sampleNearest   = 0
	sampleTrilinear = 1
	sampleQuadratic = 2
)

// sampleGrid samples the grid at each position, in the grid's space: the nearest voxel's value, or the values around it interpolated trilinearly or triquadratically. Voxels the grid does not hold take its background.
func sampleGrid(x *gn.Exec) error {
	t, err := dataType(x)
	if err != nil {
		return err
	}
	g, err := grid(x, "Grid")
	if err != nil {
		return err
	}
	pos, err := x.Field("Position", gn.TVector)
	if err != nil {
		return err
	}
	mode, err := x.Single("Interpolation", gn.TMenu)
	if err != nil {
		return err
	}
	if g == nil {
		x.SetField("Value", gn.Single(gn.Zero(t)))
		return nil
	}
	toIndex, ok := g.ObjectToIndex()
	if !ok {
		x.SetField("Value", gn.Single(gn.Zero(t)))
		return nil
	}
	var sample func(p [3]float64) gn.GridValue
	switch mode.I[0] {
	case sampleNearest:
		sample = func(p [3]float64) gn.GridValue {
			v, _ := g.Get([3]int32{round(p[0]), round(p[1]), round(p[2])})
			return v
		}
	case sampleTrilinear:
		sample = func(p [3]float64) gn.GridValue { return trilinear(g, p) }
	case sampleQuadratic:
		sample = func(p [3]float64) gn.GridValue { return triquadratic(g, p) }
	default:
		return fmt.Errorf("its interpolation %d is not known", mode.I[0])
	}
	x.SetField("Value", gn.Map("Sample Grid", []*gn.Field{pos}, t, func(c *gn.Call, i int) {
		v := c.Vec(0, i)
		gn.SetGridValue(c.Out(0), i, t, sample(toIndex([3]float64{float64(v.X), float64(v.Y), float64(v.Z)})))
	}))
	return nil
}

func round(x float64) int32 { return int32(math.Floor(x + 0.5)) }

// trilinear interpolates the values at the eight voxel centres around index-space point p.
func trilinear(g *gn.Grid, p [3]float64) gn.GridValue {
	var base [3]int32
	var t [3]float64
	for a := range 3 {
		f := math.Floor(p[a])
		base[a], t[a] = int32(f), p[a]-f
	}
	var out gn.GridValue
	for n := range 8 {
		w := 1.0
		c := base
		for a := range 3 {
			if n>>a&1 == 1 {
				c[a]++
				w *= t[a]
			} else {
				w *= 1 - t[a]
			}
		}
		v, _ := g.Get(c)
		for k := range out {
			out[k] += w * v[k]
		}
	}
	return out
}

// triquadratic interpolates the values at the 27 voxel centres from the one below index-space point p back one along each axis, by the quadratic through each three along an axis, evaluated at p's offset from the middle one.
func triquadratic(g *gn.Grid, p [3]float64) gn.GridValue {
	var base [3]int32
	var w [3][3]float64
	for a := range 3 {
		f := math.Floor(p[a])
		base[a] = int32(f) - 1
		t := p[a] - f
		w[a] = [3]float64{0.5 * t * (t - 1), 1 - t*t, 0.5 * t * (t + 1)}
	}
	var out gn.GridValue
	for i := range 3 {
		for j := range 3 {
			for k := range 3 {
				v, _ := g.Get([3]int32{base[0] + int32(i), base[1] + int32(j), base[2] + int32(k)})
				wt := w[0][i] * w[1][j] * w[2][k]
				for c := range out {
					out[c] += wt * v[c]
				}
			}
		}
	}
	return out
}

// sampleGridIndex gives the value of voxel (X, Y, Z), the background for one the grid does not hold.
func sampleGridIndex(x *gn.Exec) error {
	t, err := dataType(x)
	if err != nil {
		return err
	}
	g, err := grid(x, "Grid")
	if err != nil {
		return err
	}
	idx, err := x.Fields(gn.TInt, "X", "Y", "Z")
	if err != nil {
		return err
	}
	if g == nil {
		x.SetField("Value", gn.Single(gn.Zero(t)))
		return nil
	}
	x.SetField("Value", gn.Map("Sample Grid Index", idx, t, func(c *gn.Call, i int) {
		v, _ := g.Get([3]int32{c.Int(0, i), c.Int(1, i), c.Int(2, i)})
		gn.SetGridValue(c.Out(0), i, t, v)
	}))
	return nil
}

// setGridBackground gives the grid a new background, which the inactive voxels and tiles that held the old one take too; with Update Inactive, every inactive voxel and tile takes it.
func setGridBackground(x *gn.Exec) error {
	t, err := dataType(x)
	if err != nil {
		return err
	}
	g, err := grid(x, "Grid")
	if err != nil {
		return err
	}
	bgIn, err := x.Single("Background", t)
	if err != nil {
		return err
	}
	update, err := x.Single("Update Inactive", gn.TBool)
	if err != nil {
		return err
	}
	if g == nil {
		setGrid(x, "Grid", t, nil)
		return nil
	}
	out := g.Copy()
	old, bg := g.Background, gn.GridValueOf(bgIn, 0)
	out.Background = bg
	all := update.B[0]
	out.Each(func(_ [3]int32, v *gn.GridValue, on bool) {
		if !on && (all || *v == old) {
			*v = bg
		}
	}, func(_ [3]int32, _ int32, v *gn.GridValue, on bool) {
		if !on && (all || *v == old) {
			*v = bg
		}
	})
	setGrid(x, "Grid", t, out)
	return nil
}

// setGridTransform gives the grid a new transform from index space; one that is not affine or has no inverse leaves the grid as it was, and Is Valid false.
func setGridTransform(x *gn.Exec) error {
	t, err := dataType(x)
	if err != nil {
		return err
	}
	g, err := grid(x, "Grid")
	if err != nil {
		return err
	}
	m, err := x.Single("Transform", gn.TMatrix)
	if err != nil {
		return err
	}
	var md [16]float64
	for i, v := range m.Mat(0) {
		md[i] = float64(v)
	}
	det, affine := gn.AffineDeterminant(md)
	valid := affine && det != 0 && !math.IsNaN(det)
	x.SetField("Is Valid", gn.Single(gn.BoolValue(valid && g != nil)))
	if g == nil || !valid {
		setGrid(x, "Grid", t, g)
		return nil
	}
	out := g.Copy()
	out.Transform = md
	setGrid(x, "Grid", t, out)
	return nil
}

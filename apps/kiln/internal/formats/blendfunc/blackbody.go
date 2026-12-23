package blendfunc

// The Blackbody node, ported from Cycles' svm/math_util.h and kernel/tables.h: a piecewise fit of a black body's Rec.709 colour, a/t + b*t + c for red and green and a cubic for blue, over seven temperature ranges.

var blackbodyR = [7][3]float32{
	{1.61919106e+03, -2.05010916e-03, 5.02995757e+00},
	{2.48845471e+03, -1.11330907e-03, 3.22621544e+00},
	{3.34143193e+03, -4.86551192e-04, 1.76486769e+00},
	{4.09461742e+03, -1.27446582e-04, 7.25731635e-01},
	{4.67028036e+03, 2.91258199e-05, 1.26703442e-01},
	{4.59509185e+03, 2.87495649e-05, 1.50345020e-01},
	{3.78717450e+03, 9.35907826e-06, 3.99075871e-01},
}

var blackbodyG = [7][3]float32{
	{-4.88999748e+02, 6.04330754e-04, -7.55807526e-02},
	{-7.55994277e+02, 3.16730098e-04, 4.78306139e-01},
	{-1.02363977e+03, 1.20223470e-04, 9.36662319e-01},
	{-1.26571316e+03, 4.87340896e-06, 1.27054498e+00},
	{-1.42529332e+03, -4.01150431e-05, 1.43972784e+00},
	{-1.17554822e+03, -2.16378048e-05, 1.30408023e+00},
	{-5.00799571e+02, -4.59832026e-06, 1.09098763e+00},
}

var blackbodyB = [7][4]float32{
	{5.96945309e-11, -4.85742887e-08, -9.70622247e-05, -4.07936148e-03},
	{2.40430366e-11, 5.55021075e-08, -1.98503712e-04, 2.89312858e-02},
	{-1.40949732e-11, 1.89878968e-07, -3.56632824e-04, 9.10767778e-02},
	{-3.61460868e-11, 2.84822009e-07, -4.93211319e-04, 1.56723440e-01},
	{-1.97075738e-11, 1.75359352e-07, -2.50542825e-04, -2.22783266e-02},
	{-1.61997957e-13, -1.64216008e-08, 3.86216271e-04, -7.38077418e-01},
	{6.72650283e-13, -2.73078809e-08, 4.24098264e-04, -7.52335691e-01},
}

// BlackbodyRec709 is a black body's colour at temperature t in kelvin, in Rec.709 primaries normalized to its luminance and unclamped; below 800 K it holds the 800 K colour and from 12000 K the 12000 K one.
func BlackbodyRec709(t float32) Vec3 {
	if t >= 12000 {
		return Vec3{0.8262954810464208, 0.9945080501520986, 1.566307710274283}
	}
	if t < 800 {
		return Vec3{5.413294490189271, -0.20319390035873933, -0.0822535242887164}
	}
	var i int
	switch {
	case t >= 6365:
		i = 6
	case t >= 3315:
		i = 5
	case t >= 1902:
		i = 4
	case t >= 1449:
		i = 3
	case t >= 1167:
		i = 2
	case t >= 965:
		i = 1
	}
	r, g, b := blackbodyR[i], blackbodyG[i], blackbodyB[i]
	tInv := 1 / t
	return Vec3{
		float32(r[0]*tInv) + float32(r[1]*t) + r[2],
		float32(g[0]*tInv) + float32(g[1]*t) + g[2],
		float32((float32((float32(b[0]*t)+b[1])*t)+b[2])*t) + b[3],
	}
}

// Blackbody is the Blackbody node: BlackbodyRec709 with negative channels clamped to zero, in Blender's default scene linear space (Rec.709).
func Blackbody(t float32) Vec3 {
	return BlackbodyRec709(t).Map(func(x float32) float32 { return maxf(x, 0) })
}

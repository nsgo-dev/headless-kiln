package bedrock

import "math"

func add(a, b Vec3) Vec3           { return Vec3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub(a, b Vec3) Vec3           { return Vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func scale(a Vec3, s float64) Vec3 { return Vec3{a[0] * s, a[1] * s, a[2] * s} }
func dot(a, b Vec3) float64        { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func cross(a, b Vec3) Vec3 {
	return Vec3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func length(a Vec3) float64 { return math.Sqrt(dot(a, a)) }

func qnorm(q Quat) Quat {
	n := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	if n == 0 {
		return Quat{0, 0, 0, 1}
	}
	return Quat{q[0] / n, q[1] / n, q[2] / n, q[3] / n}
}

func qconj(q Quat) Quat { return Quat{-q[0], -q[1], -q[2], q[3]} }

func qmul(a, b Quat) Quat {
	return Quat{
		a[3]*b[0] + a[0]*b[3] + a[1]*b[2] - a[2]*b[1],
		a[3]*b[1] - a[0]*b[2] + a[1]*b[3] + a[2]*b[0],
		a[3]*b[2] + a[0]*b[1] - a[1]*b[0] + a[2]*b[3],
		a[3]*b[3] - a[0]*b[0] - a[1]*b[1] - a[2]*b[2],
	}
}

func qrot(q Quat, v Vec3) Vec3 {
	u := Vec3{q[0], q[1], q[2]}
	t := scale(cross(u, v), 2)
	return add(add(v, scale(t, q[3])), cross(u, t))
}

func qmat(q Quat) [3][3]float64 {
	x, y, z, w := q[0], q[1], q[2], q[3]
	return [3][3]float64{
		{1 - 2*(y*y+z*z), 2 * (x*y - z*w), 2 * (x*z + y*w)},
		{2 * (x*y + z*w), 1 - 2*(x*x+z*z), 2 * (y*z - x*w)},
		{2 * (x*z - y*w), 2 * (y*z + x*w), 1 - 2*(x*x+y*y)},
	}
}

// eulerZYX returns the angles, in radians, of q as Rz(e[2]) Ry(e[1]) Rx(e[0]), the order Blockbench and Bedrock rotate bones in.
func eulerZYX(q Quat) Vec3 {
	m := qmat(qnorm(q))
	y := math.Asin(-math.Max(-1, math.Min(1, m[2][0])))
	if math.Abs(m[2][0]) < 0.9999999 {
		return Vec3{math.Atan2(m[2][1], m[2][2]), y, math.Atan2(m[1][0], m[0][0])}
	}
	return Vec3{0, y, math.Atan2(-m[0][1], m[1][1])}
}

// quatZYX is the rotation Rz(e[2]) Ry(e[1]) Rx(e[0]) of angles in radians.
func quatZYX(e Vec3) Quat {
	ax := Quat{math.Sin(e[0] / 2), 0, 0, math.Cos(e[0] / 2)}
	ay := Quat{0, math.Sin(e[1] / 2), 0, math.Cos(e[1] / 2)}
	az := Quat{0, 0, math.Sin(e[2] / 2), math.Cos(e[2] / 2)}
	return qmul(az, qmul(ay, ax))
}

// eulerNear returns q's ZYX angles closest to prev, among its two solutions and their turns by whole revolutions, so keyed angles change smoothly instead of jumping by 360 degrees.
func eulerNear(q Quat, prev Vec3) Vec3 {
	e := eulerZYX(q)
	alt := Vec3{e[0] + math.Pi, math.Pi - e[1], e[2] + math.Pi}
	best, bestD := Vec3{}, math.Inf(1)
	for _, c := range []Vec3{e, alt} {
		var d float64
		for i := range 3 {
			c[i] += 2 * math.Pi * math.Round((prev[i]-c[i])/(2*math.Pi))
			d += (c[i] - prev[i]) * (c[i] - prev[i])
		}
		if d < bestD-1e-12 {
			best, bestD = c, d
		}
	}
	return best
}

func degrees(e Vec3) Vec3 { return scale(e, 180/math.Pi) }

// round4 rounds to four decimals, the precision Bedrock's files are written at, without negative zero.
func round4(v float64) float64 {
	r := math.Round(v*1e4) / 1e4
	if r == 0 {
		return 0
	}
	return r
}

func round4v(v Vec3) Vec3 { return Vec3{round4(v[0]), round4(v[1]), round4(v[2])} }

// Frames. A glTF asset is right-handed, +Y up, and "the front of a glTF asset faces +Z" with -X its right (glTF 2.0, section 3.4, https://registry.khronos.org/glTF/specs/2.0/glTF-2.0.html#coordinate-system-and-units). A Bedrock entity's front is north: the geometry schema names the face looking along -Z north (https://learn.microsoft.com/en-us/minecraft/creator/reference/content/schemasreference/schemas/minecraftschema_geometry_1.21.0), and the vanilla player (geometry.humanoid.custom in Mojang's bedrock-samples, resource_pack/models/entity/humanoid.custom.geo.json) hangs its cape behind the body at +Z, puts rightArm at -X and leftArm at +X of the file, and lays its head cube's box UV [0, 0] out so the skin's face, texels 8..16 by 8..16, is the north face (Blockbench's box UV, js/outliner/types/cube.js updateUV, puts north at [dz, dz] and east, the head's right side, at [0, dz]). Blockbench (https://github.com/JannisX11/blockbench) shows that file right-handed by negating X: js/formats/bedrock/bedrock.js reads a bone pivot or cube as X negated and a rotation as its X and Y negated, keeping face names, and js/formats/bedrock/bedrock_animation.js reads rotation keys with X and Y negated and position keys with X negated.
//
// So the geometry is built in Blockbench's frame, Kiln's turned half a turn about Y so that a glTF front at +Z becomes the entity's front at -Z (north) and its right at -X becomes east, as the player's right is; the turn is a rotation, so handedness, winding and every face's texture orientation stay as they were. The Bedrock files then take Blockbench's frame with X mirrored, which leaves them Kiln's frame with Z mirrored.

// turn takes a point or direction from Kiln's frame to Blockbench's: half a turn about Y.
func turn(v Vec3) Vec3 { return Vec3{-v[0], v[1], -v[2]} }

// turnQ is turn for a rotation, q conjugated by the half turn about Y: about X and Z it turns the other way, about Y the same.
func turnQ(q Quat) Quat { return Quat{-q[0], q[1], -q[2], q[3]} }

// mirror takes a point or direction between Blockbench's frame and Bedrock's, whose X axis is mirrored.
func mirror(v Vec3) Vec3 { return Vec3{-v[0], v[1], v[2]} }

// mirrorRot takes ZYX angles in Blockbench's frame to Bedrock's: Blockbench reads a Bedrock rotation with its X and Y negated.
func mirrorRot(e Vec3) Vec3 { return Vec3{-e[0], -e[1], e[2]} }

// closestOnTri returns the barycentric weights of the point of triangle abc closest to p.
func closestOnTri(p, a, b, c Vec3) [3]float64 {
	ab, ac, ap := sub(b, a), sub(c, a), sub(p, a)
	d1, d2 := dot(ab, ap), dot(ac, ap)
	if d1 <= 0 && d2 <= 0 {
		return [3]float64{1, 0, 0}
	}
	bp := sub(p, b)
	d3, d4 := dot(ab, bp), dot(ac, bp)
	if d3 >= 0 && d4 <= d3 {
		return [3]float64{0, 1, 0}
	}
	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		v := d1 / (d1 - d3)
		return [3]float64{1 - v, v, 0}
	}
	cp := sub(p, c)
	d5, d6 := dot(ab, cp), dot(ac, cp)
	if d6 >= 0 && d5 <= d6 {
		return [3]float64{0, 0, 1}
	}
	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		w := d2 / (d2 - d6)
		return [3]float64{1 - w, 0, w}
	}
	va := d3*d6 - d5*d4
	if va <= 0 && d4-d3 >= 0 && d5-d6 >= 0 {
		w := (d4 - d3) / ((d4 - d3) + (d5 - d6))
		return [3]float64{0, 1 - w, w}
	}
	den := 1 / (va + vb + vc)
	v, w := vb*den, vc*den
	return [3]float64{1 - v - w, v, w}
}

func baryPoint(t *[3]Vec3, w [3]float64) Vec3 {
	return add(add(scale(t[0], w[0]), scale(t[1], w[1])), scale(t[2], w[2]))
}

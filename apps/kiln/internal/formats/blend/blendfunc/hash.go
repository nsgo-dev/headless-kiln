package blendfunc

import "math"

// Bob Jenkins' lookup3 hash (public domain, http://burtleburtle.net/bob/c/lookup3.c), with the seeds Blender uses for one to four 32-bit keys.

func rot(x uint32, k uint) uint32 { return x<<k | x>>(32-k) }

func lookup3Mix(a, b, c uint32) (uint32, uint32, uint32) {
	a -= c
	a ^= rot(c, 4)
	c += b
	b -= a
	b ^= rot(a, 6)
	a += c
	c -= b
	c ^= rot(b, 8)
	b += a
	a -= c
	a ^= rot(c, 16)
	c += b
	b -= a
	b ^= rot(a, 19)
	a += c
	c -= b
	c ^= rot(b, 4)
	b += a
	return a, b, c
}

func lookup3Final(a, b, c uint32) uint32 {
	c ^= b
	c -= rot(b, 14)
	a ^= c
	a -= rot(c, 11)
	b ^= a
	b -= rot(a, 25)
	c ^= b
	c -= rot(b, 16)
	a ^= c
	a -= rot(c, 4)
	b ^= a
	b -= rot(a, 14)
	c ^= b
	c -= rot(b, 24)
	return c
}

// HashUint hashes one key like Blender's hash_uint.
func HashUint(kx uint32) uint32 {
	a := uint32(0xdeadbeef + (1 << 2) + 13)
	b, c := a, a
	a += kx
	return lookup3Final(a, b, c)
}

// HashUint2 hashes two keys like Blender's hash_uint2.
func HashUint2(kx, ky uint32) uint32 {
	a := uint32(0xdeadbeef + (2 << 2) + 13)
	b, c := a, a
	b += ky
	a += kx
	return lookup3Final(a, b, c)
}

// HashUint3 hashes three keys like Blender's hash_uint3.
func HashUint3(kx, ky, kz uint32) uint32 {
	a := uint32(0xdeadbeef + (3 << 2) + 13)
	b, c := a, a
	c += kz
	b += ky
	a += kx
	return lookup3Final(a, b, c)
}

// HashUint4 hashes four keys like Blender's hash_uint4.
func HashUint4(kx, ky, kz, kw uint32) uint32 {
	a := uint32(0xdeadbeef + (4 << 2) + 13)
	b, c := a, a
	a += kx
	b += ky
	c += kz
	a, b, c = lookup3Mix(a, b, c)
	a += kw
	return lookup3Final(a, b, c)
}

// uintToFloatIncl maps a hash to [0, 1] as Cycles does: n * (1 / 0xFFFFFFFF) in float32.
func uintToFloatIncl(n uint32) float32 { return float32(n) / float32(0xFFFFFFFF) }

func fbits(f float32) uint32 { return math.Float32bits(f) }

// HashFloatToFloat hashes a float's bits to [0, 1].
func HashFloatToFloat(k float32) float32 { return uintToFloatIncl(HashUint(fbits(k))) }

// HashFloat2ToFloat hashes two floats' bits to [0, 1].
func HashFloat2ToFloat(x, y float32) float32 { return uintToFloatIncl(HashUint2(fbits(x), fbits(y))) }

// HashFloat3ToFloat hashes three floats' bits to [0, 1].
func HashFloat3ToFloat(k Vec3) float32 {
	return uintToFloatIncl(HashUint3(fbits(k.X), fbits(k.Y), fbits(k.Z)))
}

// HashFloat4ToFloat hashes four floats' bits to [0, 1].
func HashFloat4ToFloat(k Vec4) float32 {
	return uintToFloatIncl(HashUint4(fbits(k.X), fbits(k.Y), fbits(k.Z), fbits(k.W)))
}

// HashFloat2ToFloat2 is Blender's hash_float2_to_float2.
func HashFloat2ToFloat2(k Vec2) Vec2 {
	return Vec2{HashFloat2ToFloat(k.X, k.Y), HashFloat3ToFloat(Vec3{k.X, k.Y, 1})}
}

// HashFloat3ToFloat3 is Blender's hash_float3_to_float3.
func HashFloat3ToFloat3(k Vec3) Vec3 {
	return Vec3{
		HashFloat3ToFloat(k),
		HashFloat4ToFloat(Vec4{k.X, k.Y, k.Z, 1}),
		HashFloat4ToFloat(Vec4{k.X, k.Y, k.Z, 2}),
	}
}

// HashFloat4ToFloat4 is Blender's hash_float4_to_float4.
func HashFloat4ToFloat4(k Vec4) Vec4 {
	return Vec4{
		HashFloat4ToFloat(k),
		HashFloat4ToFloat(Vec4{k.W, k.X, k.Y, k.Z}),
		HashFloat4ToFloat(Vec4{k.Z, k.W, k.X, k.Y}),
		HashFloat4ToFloat(Vec4{k.Y, k.Z, k.W, k.X}),
	}
}

// HashFloatToFloat3 is Blender's hash_float_to_float3.
func HashFloatToFloat3(k float32) Vec3 {
	return Vec3{HashFloatToFloat(k), HashFloat2ToFloat(k, 1), HashFloat2ToFloat(k, 2)}
}

// HashFloat2ToFloat3 is Blender's hash_float2_to_float3.
func HashFloat2ToFloat3(k Vec2) Vec3 {
	return Vec3{HashFloat2ToFloat(k.X, k.Y), HashFloat3ToFloat(Vec3{k.X, k.Y, 1}), HashFloat3ToFloat(Vec3{k.X, k.Y, 2})}
}

// HashFloat4ToFloat3 is Blender's hash_float4_to_float3.
func HashFloat4ToFloat3(k Vec4) Vec3 {
	return Vec3{
		HashFloat4ToFloat(k),
		HashFloat4ToFloat(Vec4{k.Z, k.X, k.W, k.Y}),
		HashFloat4ToFloat(Vec4{k.W, k.Z, k.Y, k.X}),
	}
}

// HashFloatToFloat2 is Blender's hash_float_to_float2.
func HashFloatToFloat2(k float32) Vec2 { return Vec2{HashFloatToFloat(k), HashFloat2ToFloat(k, 1)} }

// HashFloat3ToFloat2 is Blender's hash_float3_to_float2.
func HashFloat3ToFloat2(k Vec3) Vec2 {
	return Vec2{HashFloat3ToFloat(k), HashFloat3ToFloat(Vec3{k.Z, k.X, k.Y})}
}

// HashFloat4ToFloat2 is Blender's hash_float4_to_float2.
func HashFloat4ToFloat2(k Vec4) Vec2 {
	return Vec2{HashFloat4ToFloat(k), HashFloat4ToFloat(Vec4{k.Z, k.X, k.W, k.Y})}
}

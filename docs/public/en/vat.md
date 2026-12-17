---
title: Vertex animation textures
description: Bake skinned, morph and rigid-body animation into textures a game shader plays back, and decode them from vat.json.
group: Guides
order: 45
---

`kiln vat` turns an animation into a Vertex Animation Texture bundle: a static rest-pose `mesh.glb`, one or two textures holding every frame, and `vat.json`. A game draws the mesh with a vertex shader that reads the textures, so a crowd, a collapse or a shattering prop plays on the GPU without a skeleton or a physics engine. Every bundle's `vat.json` carries a `decode` block that spells out the lookup and the maths below for that bundle's mode and format.

## Soft and rigid

`-mode soft`, the default, stores one texel per vertex per frame: the position in `pos` and the normal in `norm`. It handles anything that deforms, from skinned characters to morph targets and cloth.

`-mode rigid` stores one texel per piece per frame: where the piece's pivot is in `pos` and how it has turned from its rest pose, as a quaternion, in `rot`. A piece is one drawable whose vertices all move with its node, such as a shard from `kiln fracture` or `kiln destruct` or a body that `kiln rigidbody` simulated. The texture is as wide as the number of pieces rather than the number of vertices, so a 200-shard collapse of 40,000 vertices needs a 200-texel-wide texture. A skinned or morphing drawable, or a piece whose scale changes during the clip, is refused; bake those with soft mode.

```sh
kiln fracture vase.glb -o shards.glb
kiln rigidbody shards.glb -ground -o fall.glb
kiln vat fall.glb -mode rigid -out-dir vase-vat
```

## Clips

`-clips idle,walk,run` stacks several clips into one texture, each starting on the row after the previous one ends. `vat.json`'s `clips` table gives each clip's `startRow`, `frameCount`, `fps`, `duration` and `loop`. `loop` is true when the clip's end pose matches its first frame, so the shader wraps from the last frame to the first instead of holding it. All clips share one set of bounds and one mesh.

## Formats

| `-format` | Texel values | Use |
| --- | --- | --- |
| `png16` (default) | 16-bit, remapped into `boundsMin`..`boundsMax` | most engines; small error over the bounds |
| `png8` | 8-bit, remapped | mobile, short or small motions |
| `exr-half` | raw half floats | HDR import without remapping |
| `exr-float` | raw 32-bit floats | exact positions over large distances |

Import every texture as linear data, not sRGB, with point filtering and no mipmaps or compression; in a PNG rotation texture the alpha channel holds the quaternion's `w`, so it must not be premultiplied.

## Layout

The texture is `texWidth` texels wide. Element `i` (a vertex in soft mode, a piece in rigid mode) sits in column `i % texWidth` and row `i / texWidth` of its frame, so a mesh wider than `-max-width` spends `rowsPerFrame` rows on each frame. Frame `f` of a clip starts at row `clip.startRow + f * rowsPerFrame`, and row 0 is the top of the image.

In soft mode, `TEXCOORD_1` (UV2) holds each vertex's texel centre in the first frame, so the shader adds only the frame's row offset. In rigid mode, `TEXCOORD_1` (UV2) holds `(pieceIndex, pivot.x)` and `TEXCOORD_2` (UV3) holds `(pivot.y, pivot.z)`, where the pivot is the centre of the piece's rest-pose bounds in the space of `POSITION`. `TEXCOORD_0` keeps the model's own UVs.

## Decoding

```glsl
vec3 rotate(vec4 q, vec3 v) { return v + 2.0 * cross(q.xyz, cross(q.xyz, v) + q.w * v); }

// frame: wrap with mod() when clip.loop, else clamp to clip.frameCount - 1
float row = clip.startRow + frame * rowsPerFrame;

// soft
vec2 uv = uv2 + vec2(0.0, row / texHeight);
vec3 p = texture(posTex, uv).rgb;                // EXR: raw
p = boundsMin + p * (boundsMax - boundsMin);     // PNG only
// -delta bundles: p += position;
vec3 n = texture(normTex, uv).rgb;               // EXR: raw
n = normalize(n * 2.0 - 1.0);                    // PNG; EXR: normalize(n)

// rigid
float i = uv2.x;
vec3 pivot = vec3(uv2.y, uv3.x, uv3.y);
vec2 uvr = vec2((mod(i, texWidth) + 0.5) / texWidth, (row + floor(i / texWidth) + 0.5) / texHeight);
vec3 pivotPos = texture(posTex, uvr).rgb;        // EXR: raw
pivotPos = boundsMin + pivotPos * (boundsMax - boundsMin); // PNG only
vec4 q = texture(rotTex, uvr);
q = normalize(q * 2.0 - 1.0);                    // PNG; EXR: normalize(q)
vec3 p = pivotPos + rotate(q, position - pivot);
vec3 n = rotate(q, normal);
```

To blend between frames, decode both and interpolate: positions linearly, and in rigid mode the quaternions with a normalized lerp, which is safe because each piece's quaternions stay on one hemisphere from frame to frame.

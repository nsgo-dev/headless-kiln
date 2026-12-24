---
title: Vertex animation textures
description: Bake skinned, morph, rigid-body and bone animation into textures a game shader plays back, and decode them from vat.json.
group: Guides
order: 45
---

`kiln vat` turns an animation into a Vertex Animation Texture bundle: a static rest-pose `mesh.glb`, one or two textures holding every frame, and `vat.json`. A game draws the mesh with a vertex shader that reads the textures, so a crowd, a collapse or a shattering prop plays on the GPU without an animation system or a physics engine. Every bundle's `vat.json` carries a `decode` block that spells out the lookup and the maths below for that bundle's mode and format.

## Modes

`-mode soft`, the default, stores one texel per vertex per frame: the position in `pos` and the normal in `norm`. It handles anything that deforms, from skinned characters to morph targets and cloth.

`-mode rigid` stores one texel per piece per frame: where the piece's pivot is in `pos` and how it has turned from its rest pose, as a quaternion, in `rot`. A piece is one drawable whose vertices all move with its node, such as a chunk from `kiln destruct` or a body that `kiln rigidbody` simulated. The texture is as wide as the number of pieces rather than the number of vertices, so a 200-shard collapse of 40,000 vertices needs a 200-texel-wide texture. A skinned or morphing drawable, or a piece whose scale changes during the clip, is refused; bake those with soft mode.

```sh
kiln destruct vase.glb -out-dir vase-kit
kiln rigidbody vase-kit/fractured.glb -ground -o fall.glb
kiln vat fall.glb -mode rigid -out-dir vase-vat
```

`-mode bones` stores each bone's skinning matrix per frame in a `bones` texture, like Unreal's AnimToTexture bone mode and Unity's GPU skinning bakers: three texels per bone per frame, so the texture grows with bones × frames however many vertices the mesh has, and every mesh skinned to the same skeleton shares it. `mesh.glb` keeps the bind-space mesh with `JOINTS_0` and `WEIGHTS_0`, four influences renormalized to sum to 1, and the shader skins it as the engine would. `vat.json`'s `bones` lists the bones in texture order, which is what `JOINTS_0` indexes. A part no skin moves, such as a hat parented to a joint, becomes a bone of its own. Morph targets are refused; bake those with soft mode.

```sh
kiln vat knight.glb -mode bones -clips idle,walk,run -out-dir knight-vat
```

The texels hold the rows of each matrix rather than a quaternion and translation, so joint and bind scales, uniform or not, play back exactly and the result matches linear blend skinning vertex for vertex. Matrix entries are signed and unbounded, so bones mode writes `exr-float` (default), `exr-half` or `png16` and refuses `png8`; half floats keep about three significant digits, enough for small or distant characters. A `png16` texture remaps each texel's rgb, the row's first three entries, by `vat.json`'s `boneRange.scale` and its alpha, the row's translation, into `boneRange.translationMin`..`translationMax` for that row, which keeps positions within about 1e-4 of a model a few metres across.

## Clips

`-clips idle,walk,run` stacks several clips into one texture, each starting on the row after the previous one ends. `vat.json`'s `clips` table gives each clip's `startRow`, `frameCount`, `fps`, `duration` and `loop`. `loop` is true when the clip's end pose matches its first frame, so the shader wraps from the last frame to the first instead of holding it. All clips share one set of bounds and one mesh.

## Formats

| `-format` | Texel values | Use |
| --- | --- | --- |
| `png16` (default) | 16-bit, remapped into `boundsMin`..`boundsMax` | most engines; small error over the bounds |
| `png8` | 8-bit, remapped | mobile, short or small motions |
| `exr-half` | raw half floats | HDR import without remapping |
| `exr-float` | raw 32-bit floats | exact positions over large distances |

Import every texture as linear data, not sRGB, with point filtering and no mipmaps or compression; in a PNG rotation texture the alpha channel holds the quaternion's `w`, so it must not be premultiplied. Bones mode takes `png16` and the two EXR formats.

## Layout

The texture is `texWidth` texels wide. Element `i` (a vertex in soft mode, a piece in rigid mode) sits in column `i % texWidth` and row `i / texWidth` of its frame, so a mesh wider than `-max-width` spends `rowsPerFrame` rows on each frame. Frame `f` of a clip starts at row `clip.startRow + f * rowsPerFrame`, and row 0 is the top of the image.

In bones mode, bone `b` takes three neighbouring texels, one per matrix row, starting at column `3 * (b % bonesPerRow)` of row `b / bonesPerRow`, with `bonesPerRow = texWidth / 3`; a bone never straddles two rows.

In soft mode, `TEXCOORD_1` (UV2) holds each vertex's texel centre in the first frame, so the shader adds only the frame's row offset. In rigid mode, `TEXCOORD_1` (UV2) holds `(pieceIndex, pivot.x)` and `TEXCOORD_2` (UV3) holds `(pivot.y, pivot.z)`, where the pivot is the centre of the piece's rest-pose bounds in the space of `POSITION`. Bones mode needs no lookup UVs: `mesh.glb` binds `JOINTS_0` and `WEIGHTS_0` to a skin of identity joints only so that importers keep them. `TEXCOORD_0` keeps the model's own UVs.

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

// bones: rows of the world-space matrix joint world * inverse bind
mat4 bone(float b, float row) {
    float perRow = texWidth / 3.0;
    float x = 3.0 * mod(b, perRow), y = row + floor(b / perRow);
    vec4 r0 = texelFetch(boneTex, ivec2(x, y), 0);
    vec4 r1 = texelFetch(boneTex, ivec2(x + 1.0, y), 0);
    vec4 r2 = texelFetch(boneTex, ivec2(x + 2.0, y), 0);
    // png16 only, for each row ri = r0, r1, r2 (i = 0, 1, 2):
    // ri = vec4((ri.xyz * 2.0 - 1.0) * scale, mix(translationMin[i], translationMax[i], ri.w));
    return transpose(mat4(r0, r1, r2, vec4(0.0, 0.0, 0.0, 1.0)));
}
mat4 m = weights.x * bone(joints.x, row) + weights.y * bone(joints.y, row)
       + weights.z * bone(joints.z, row) + weights.w * bone(joints.w, row);
vec3 p = (m * vec4(position, 1.0)).xyz;          // world space
vec3 n = normalize(mat3(m) * normal);
```

To blend between frames, decode both and interpolate: positions linearly, and in rigid mode the quaternions with a normalized lerp, which is safe because each piece's quaternions stay on one hemisphere from frame to frame. In bones mode, blend the skinned positions, or the two frames' matrices, which is close enough for neighbouring frames.

## NSGo Game

`-nsgo` adds a player for NSGo Game. It writes a custom WGSL shader for the bundle's mode, `nsgo/kiln_vat.wgsl`, `kiln_vat_rigid.wgsl` or `kiln_vat_bones.wgsl`; `nsgo/<name>.material.yaml`, which binds the bundle's textures and holds the first clip's `vat.json` constants as params; and `nsgo/<name>.glb`. Beside `vat.json` it writes `<name>.scene.yaml`, which places the mesh with that material under a camera. NSGo Game names these files by their paths from the project root, which is the nearest directory at or above `-out-dir` that holds `game.yaml`. Inside a project, pass `kiln render` the project root with `-asset-root`.

```sh
kiln vat knight.glb -clip walk -nsgo -nsgo-time 0.4 -out-dir knight-vat
kiln render knight-vat/knight.scene.yaml -device cpu -o walk.png
```

`<name>.glb` holds the mesh as one primitive. In soft mode it is the rest pose in texel order, since the shader finds each vertex's texel from its vertex index. In rigid mode it is the rest pose with each vertex's piece pivot and index in the `_VAT_PIECE` attribute, and in bones mode the bind-space mesh with its bone indices and weights in `_VAT_JOINTS` and `_VAT_WEIGHTS`; the material reads them through `vertexInputs`, and the shader skins the mesh itself. `-nsgo` takes PNG textures, which the shader decodes within `vat.json`'s ranges, and defaults bones mode to `png16`; a `png16` material asks NSGo Game to upload them as floats (`texturePrecision`), so they keep all 16 bits.

The clip plays at the scene time plus the `vat_time` param, in seconds, so it runs as the game seeks the scene. `-nsgo-time` sets `vat_time`, which is the pose `kiln render` shows. To play another stacked clip, set `vat_start_row`, `vat_frame_count`, `vat_fps` and `vat_loop` from that clip's row in the `clips` table, in the material or in an object's `shaderParams`. The shader lights `vat_color` with the scene's lights, shadows and fog, and casts the shadow of the animated shape; the written scene has a key light and a hemisphere light. Its cull bounds grow until they hold every frame.

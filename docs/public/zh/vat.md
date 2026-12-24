---
title: 顶点动画贴图
description: 把蒙皮、形变、刚体和骨骼动画烘焙成游戏着色器可以回放的贴图，并按 vat.json 解码。
group: 指南
order: 45
---

`kiln vat` 把一段动画变成顶点动画贴图（VAT）资源包：一个静止姿态的 `mesh.glb`，一到两张存放每一帧的贴图，以及 `vat.json`。游戏用读取这些贴图的顶点着色器绘制网格，于是人群、倒塌或碎裂的道具都在 GPU 上播放，不需要动画系统，也不需要物理引擎。每个资源包的 `vat.json` 都带有一个 `decode` 块，按该包的模式和格式写明下文的查找方式和数学。

## 模式

`-mode soft`（默认）每帧每个顶点存一个纹素：位置存在 `pos`，法线存在 `norm`。它适用于一切会变形的东西，从蒙皮角色到形变目标和布料。

`-mode rigid` 每帧每个碎块存一个纹素：碎块枢轴所在的位置存在 `pos`，它相对静止姿态转过的角度以四元数存在 `rot`。一个碎块是一个可绘制对象，它的所有顶点都随它的节点一起运动，例如 `kiln destruct` 产出的碎块，或 `kiln rigidbody` 模拟过的刚体。贴图的宽度等于碎块数而不是顶点数，所以一次 200 块、40,000 个顶点的倒塌只需要 200 个纹素宽的贴图。蒙皮或带形变的可绘制对象，以及在片段中缩放发生变化的碎块，会被拒绝；请用软体模式烘焙它们。

```sh
kiln destruct vase.glb -out-dir vase-kit
kiln rigidbody vase-kit/fractured.glb -ground -o fall.glb
kiln vat fall.glb -mode rigid -out-dir vase-vat
```

`-mode bones` 把每根骨骼每帧的蒙皮矩阵存进 `bones` 贴图，类似 Unreal AnimToTexture 的骨骼模式和 Unity 的 GPU 蒙皮烘焙器：每根骨骼每帧占三个纹素，所以贴图大小随骨骼数 × 帧数增长，与网格有多少顶点无关，蒙皮到同一套骨架的网格都共用它。`mesh.glb` 保留绑定空间的网格以及 `JOINTS_0` 和 `WEIGHTS_0`，影响数限制为四个并重新归一化为总和 1，着色器按引擎的方式对它蒙皮。`vat.json` 的 `bones` 按贴图顺序列出骨骼，也就是 `JOINTS_0` 索引的顺序。没有蒙皮驱动的部件，例如挂在关节上的帽子，自成一根骨骼。带形变目标的网格会被拒绝；请用软体模式烘焙它们。

```sh
kiln vat knight.glb -mode bones -clips idle,walk,run -out-dir knight-vat
```

纹素存的是矩阵的各行，而不是四元数加平移，所以关节和绑定的缩放（无论是否均匀）都能精确回放，结果与线性混合蒙皮逐顶点一致。矩阵元素有正负且没有上下界，所以骨骼模式写 `exr-float`（默认）、`exr-half` 或 `png16`，拒绝 `png8`；半精度浮点约保留三位有效数字，足够用于小型或远处的角色。`png16` 贴图把每个纹素的 rgb（这一行的前三个元素）按 `vat.json` 的 `boneRange.scale` 映射，把 alpha（这一行的平移）映射到这一行的 `boneRange.translationMin`..`translationMax`，对几米大小的模型能把位置误差控制在约 1e-4 以内。

## 片段

`-clips idle,walk,run` 把多个片段叠进同一张贴图，每个片段从上一个片段结束后的下一行开始。`vat.json` 的 `clips` 表给出每个片段的 `startRow`、`frameCount`、`fps`、`duration` 和 `loop`。当片段的结束姿态与第一帧一致时 `loop` 为 true，此时着色器从最后一帧绕回第一帧，而不是停在最后一帧。所有片段共用一组包围范围和一个网格。

## 格式

| `-format` | 纹素值 | 用途 |
| --- | --- | --- |
| `png16`（默认） | 16 位，映射到 `boundsMin`..`boundsMax` | 大多数引擎；相对包围范围误差很小 |
| `png8` | 8 位，映射 | 移动端，短小或幅度小的运动 |
| `exr-half` | 原始半精度浮点 | 无需映射的 HDR 导入 |
| `exr-float` | 原始 32 位浮点 | 大范围下的精确位置 |

每张贴图都要作为线性数据导入，不要当作 sRGB，使用点采样，不要 mipmap 或压缩；PNG 旋转贴图的 alpha 通道存的是四元数的 `w`，所以不能预乘。骨骼模式接受 `png16` 和两种 EXR 格式。

## 布局

贴图宽 `texWidth` 个纹素。元素 `i`（软体模式下是顶点，刚体模式下是碎块）位于其所在帧的第 `i % texWidth` 列、第 `i / texWidth` 行，所以比 `-max-width` 更宽的网格每帧占 `rowsPerFrame` 行。片段的第 `f` 帧从第 `clip.startRow + f * rowsPerFrame` 行开始，第 0 行是图像的顶端。

骨骼模式下，骨骼 `b` 占三个相邻纹素，每个存矩阵的一行，从第 `b / bonesPerRow` 行的第 `3 * (b % bonesPerRow)` 列开始，其中 `bonesPerRow = texWidth / 3`；一根骨骼不会跨两行。

软体模式下，`TEXCOORD_1`（UV2）存每个顶点在第一帧中的纹素中心，着色器只需加上该帧的行偏移。刚体模式下，`TEXCOORD_1`（UV2）存 `(pieceIndex, pivot.x)`，`TEXCOORD_2`（UV3）存 `(pivot.y, pivot.z)`，枢轴是碎块静止姿态包围盒的中心，与 `POSITION` 处于同一空间。骨骼模式不需要查找用的 UV：`mesh.glb` 把 `JOINTS_0` 和 `WEIGHTS_0` 绑定到一个由单位矩阵关节组成的蒙皮上，只是为了让导入器保留这两个属性。`TEXCOORD_0` 保留模型自己的 UV。

## 解码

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

要在帧之间混合，就把两帧都解码后插值：位置用线性插值，刚体模式下四元数用归一化线性插值（nlerp）；这样做是安全的，因为每个碎块的四元数在相邻帧之间始终位于同一半球。骨骼模式下，混合蒙皮后的位置，或混合两帧的矩阵；对相邻帧来说后者已足够接近。

## NSGo Game

`-nsgo` 会额外写出一个 NSGo Game 播放器。它按包的模式写出自定义 WGSL 着色器 `nsgo/kiln_vat.wgsl`、`kiln_vat_rigid.wgsl` 或 `kiln_vat_bones.wgsl`；写出 `nsgo/<name>.material.yaml`，其中绑定包的贴图，并把第一个片段在 `vat.json` 中的常量作为参数；还写出 `nsgo/<name>.glb`。它在 `vat.json` 旁边写出 `<name>.scene.yaml`，用这个材质摆放网格，并配一台相机。NSGo Game 按这些文件相对项目根目录的路径引用它们；项目根目录是 `-out-dir` 本身或其上层中最近一个含有 `game.yaml` 的目录。在项目内渲染时，用 `-asset-root` 把项目根目录传给 `kiln render`。

```sh
kiln vat knight.glb -clip walk -nsgo -nsgo-time 0.4 -out-dir knight-vat
kiln render knight-vat/knight.scene.yaml -device cpu -o walk.png
```

`<name>.glb` 把网格存成一个图元。软体模式下它是按纹素顺序排列的静止姿势，因为着色器根据顶点索引找到每个顶点的纹素。刚体模式下它是静止姿势，每个顶点所属碎块的枢轴和编号存在 `_VAT_PIECE` 属性里；骨骼模式下它是绑定空间的网格，骨骼编号和权重存在 `_VAT_JOINTS` 和 `_VAT_WEIGHTS` 里；材质通过 `vertexInputs` 读取它们，由着色器自己蒙皮。`-nsgo` 接受 PNG 纹理，着色器在 `vat.json` 的范围内解码它们，骨骼模式默认用 `png16`；`png16` 的材质让 NSGo Game 以浮点上传纹理（`texturePrecision`），因此保留全部 16 位。

片段在场景时间加上以秒为单位的 `vat_time` 参数处播放，所以游戏推进场景时它就会播放。`-nsgo-time` 设置 `vat_time`，也就是 `kiln render` 显示的姿势。要播放叠放的其他片段，就按 `clips` 表中那个片段的行，在材质或物体的 `shaderParams` 中设置 `vat_start_row`、`vat_frame_count`、`vat_fps` 和 `vat_loop`。着色器用场景的灯光、阴影和雾照亮 `vat_color`，并投射动画形状的阴影；写出的场景带一盏主光和一盏半球光。它的剔除包围盒会扩大到能容纳每一帧。

---
title: 纹理合成
description: 从照片样本生成任意尺寸的无缝贴图并保持 PBR 贴图对齐，以及写出保持直方图的随机平铺所需的数据和着色器。
group: 指南
order: 48
---

`kiln texseamless` 和 `kiln texwrap` 通过混合或镜像图像自身的边缘让它可平铺，这会在接缝附近留下重影，而且只能保持原图尺寸。`kiln texsynth` 则用样本的碎片拼出一张新贴图，特征保持完整，贴图也可以是任意尺寸。

## 拼贴一张贴图

```sh
kiln texsynth -in rocks.png -out rocks_tile.png -width 1024 -height 1024 \
  -companion normal=rocks_normal.png -companion roughness=rocks_rough.png
```

图像拼贴（Efros 和 Freeman 2001）把样本中相互重叠的块逐行铺开。每一块取自样本中与其重叠区里已铺像素颜色最吻合的位置，在误差不超过最优值 `-tolerance` 的位置中随机挑选，并沿重叠区里差异最小的路径切入相邻块。最后一列和最后一行越过贴图边缘与第一列、第一行重叠，也按同样方式切割，所以贴图回绕时没有自己的接缝。`-json` 报告给出跨回绕边缘的差异和其余所有相邻像素之间的差异，并附上样本自身回绕时的差异以作对比。

- `-patch` 应能容下样本中最大的特征，比如一块石头或一段木板端头；默认是样本短边的四分之一，`-overlap` 默认是块大小的六分之一。
- 每张伴随贴图都使用颜色贴图的块和切割，PBR 贴图组因此逐像素对齐；它写在贴图旁边，名为 `<tile>_<name>.png`，保持原有位深。
- 相同的输入和 `-seed` 在任何机器上都得到相同的字节。
- 拼贴只是重新排列样本：样本上的光照渐变会变成亮度不一的块，所以先对样本运行 `kiln texdelight`。

## 随机平铺

即使是无缝贴图，铺满一大片地面或山崖时也能看出重复。随机平铺（Heitz 和 Neyret 2018；面向 Unity 的 Deliot 和 Heitz 2019）在运行时隐藏这种重复：着色器在三角网格上以随机偏移读取三次贴图并混合。直接混合颜色会在网格顶点之间把颜色冲淡，所以先把贴图重映射到高斯分布，混合时保持该高斯分布的离散程度，再用查找表把结果映射回贴图自身的直方图。

```sh
kiln texsynth -mode stochastic -in rocks_tile.png -companion normal=rocks_tile_normal.png \
  -out-dir out/rocks -shader glsl,godot,unity-hlsl -preview out/rocks/preview.png
```

| 文件 | 内容 |
|---|---|
| `<map>_gauss.png` | T，即逐通道重映射到均值 0.5、标准差 1/6 的高斯分布的贴图。 |
| `<map>_lut.png` | 逆查找表，`-lut-width` × 1：某个纹素的第 k 通道保存第 k 通道在该高斯分位处的值。 |
| `stochastic.json` | 每张贴图的颜色空间（`origin` 和 `axes`）、查找表布局，以及完整写出的解码方式。 |
| `shaders/` | 每个 `-shader` 目标一个文件，文件头写明如何连接。 |

| `-shader` | 文件 | 用途 |
|---|---|---|
| `glsl` | `kiln_stochastic.glsl` | GLSL 函数，每张贴图一个，共用一个网格。 |
| `unity-hlsl` | `KilnStochastic.hlsl` | Shader Graph 的 Custom Function 文件，一张图可用于 URP、HDRP 和内置管线。 |
| `unreal-hlsl` | `KilnStochastic<Map>.hlsl`、`KilnStochasticUnreal.md` | 每张贴图一个 Custom 表达式的代码，以及需要连接的节点。 |
| `godot` | `kiln_stochastic.gdshader` | Godot 4 空间着色器，按贴图名填充 albedo、法线贴图、粗糙度、金属度、AO 或自发光。 |
| `wgsl` | `kiln_stochastic.wgsl` | NSGo Game 自定义材质着色器，以无光照方式绘制基础贴图。 |

- 输入应当已经可平铺：先拼贴它，或者先运行 `kiln texseamless`。
- 默认开启的 `-decorrelate` 会像论文那样沿每张贴图的主颜色轴重映射，这样各通道独立混合时不会产生贴图中从未有过的颜色。
- 以线性数据而非 sRGB 导入 T 和查找表：T 使用重复寻址并生成 mipmap，查找表不生成 mipmap。着色器会在查找之后解码 sRGB 基础贴图（`-srgb`）。
- 查找表没有像 Deliot 和 Heitz 那样按 mip 级别预滤波，所以远处贴图的对比度会向其中位颜色偏移。
- NSGo Game 以每通道 8 位上传贴图，所以即使来自 16 位 PNG，T 在那里也只有 256 级（[nsgo-game#4118](https://github.com/nsgo-dev/nsgo-game/issues/4118)）。
- 忽略 alpha 通道。

Kiln 的测试用 NSGo Game 编译 WGSL 着色器，并在安装了 glslang 时用它的 GLSL 和 HLSL 前端编译 GLSL、Godot 和 HLSL 代码；CI 中不会由 Unity、Unreal 和 Godot 本身编译它们。

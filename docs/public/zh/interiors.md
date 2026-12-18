---
title: 伪室内
description: 烘焙带家具的房间贴图集，并标记建筑的窗户，让游戏着色器在每扇窗后画出不同的房间。
group: 指南
order: 47
---

`kiln interiormap` 让城市建筑的窗后有房间，而不必为它们建模。`-atlas` 从房间敞开的正面外侧渲染带家具的盒子房间，每个房间是一张一点透视的图：后墙在中间，侧墙、地板和天花板在四周。这就是 Unreal 和 Unity 的伪室内材质以及《漫威蜘蛛侠》等游戏用来代替立方体贴图的二维房间贴图集。房间沿贴图集横向排列，变体纵向排列。`-facade` 找出建筑的窗户，把它们移进 `interior` 材质，告诉着色器每扇窗显示哪个房间。

```sh
kiln building -style modern -floors 6 -o out/block.glb
kiln interiormap -atlas out/rooms.png -rooms 4 -variants unlit,lit,lit+curtains,lit+occupied \
  -facade out/block.glb -o out/block-interior.glb -lit-ratio 0.35 -preview out/preview.png
```

| 输出 | 内容 |
|---|---|
| `rooms.png` | `-rooms` 列，每个变体一行，每格为 `-cell` 像素见方。 |
| `rooms.json` | 着色器需要的 `cols`、`rows`、`depth`、`backWall` 和各变体。 |
| 标记后的 `.glb` | 窗面使用 `interior` 材质。`TEXCOORD_0` 是窗户自己的 UV，在每扇窗上从 0 到 1；`TEXCOORD_1` 是 `(cell, lit)`，其中 cell 为 `variant * cols + room`。 |

变体用 `+` 连接修饰词：`lit` 或 `unlit`，`curtains` 或 `blinds`，`occupied`（一个剪影）或 `empty`，以及 `warm` 或 `cool` 灯光。窗户是朝外、宽高都至少 `-min-window` 米的玻璃面。`-seed` 把房间均匀地分给各扇窗，`-lit-ratio` 让这一比例的窗户使用亮灯的变体。

## 着色器

着色器把视线射进窗后一个深为宽 `depth` 倍的盒子，并找出烘焙图中它所击中墙面的位置：

```hlsl
// uv: TEXCOORD_0. dir: view direction in tangent space, pointing into the wall.
float2 KilnInteriorUV(float2 uv, float3 dir, float cell, float cols, float rows, float depth)
{
    dir.z /= depth;
    float3 t = (step(0, dir) - float3(uv, 0)) / dir;
    float3 p = float3(uv, 0) + min(min(t.x, t.y), t.z) * dir;
    float2 room = 0.5 + (p.xy - 0.5) / (1 + 2 * depth * p.z);
    return (float2(fmod(cell, cols), floor(cell / cols)) + room) / float2(cols, rows);
}
```

在该处采样贴图集并作为自发光输出，夜里亮灯的窗户更亮。`depth` 必须与烘焙时相同，因为后墙占一格的 `1 / (1 + 2 * depth)`。

- **Unreal**：一个 Custom 表达式，`uv` 来自 `TexCoord[0]`，`cell` 和 `lit` 来自 `TexCoord[1]`，`dir` 是取反的 `CameraVector` 经世界到切线空间的 Transform Vector，`cols`、`rows` 和 `depth` 为标量参数。
- **Unity（URP Shader Graph）**：一个 Custom Function 节点，输入 UV0、UV1，`dir` 为切线空间中取反的 View Direction 节点。Unity 的 glTF 导入器会翻转 V，所以 lit 读作 `1 - uv1.y`，贴图集的行从底部数起：`rows - 1 - floor(cell / cols)`。
- **Godot**：一个 spatial 着色器，带 `uniform sampler2D rooms : source_color` 和浮点 uniform `cols`、`rows`、`depth`，`uv` 来自 `UV`，`cell` 和 `lit` 来自 `UV2`，`dir = vec3(-dot(VIEW, TANGENT), dot(VIEW, BINORMAL), dot(VIEW, NORMAL))`。

以 sRGB 导入贴图集且不生成 mipmap，否则会混合相邻的房间。家具被烘焙在墙面上，所以它随墙面滑动，而不是立在房间里；这是该技术本身的局限。

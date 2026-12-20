---
title: 室内
description: 烘焙带家具的房间贴图集，让游戏着色器在每扇窗后画出不同的房间；或生成带房间、门洞和楼梯的可行走室内。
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
- **NSGo Game**：加 `-engine nsgo`（同时给 `-atlas` 和 `-facade`），kiln 会写出着色器 `kiln_interior.wgsl`、绑定图集及其网格的 `<name>.interior.material.yaml`，以及 `<name>.scene.yaml`：它绘制去掉窗户的外立面 `<name>.shell.glb`，并用该材质绘制 `<name>.windows.glb`。NSGo Game 的自定义着色器只读 `TEXCOORD_0`，所以 `<name>.windows.glb` 里每扇窗的 u 平移了 `2 * cell`。房间按烘焙结果不打光绘制，在开启 `environment.glow` 的场景里会被编码两次（[nsgo-game#4242](https://github.com/nsgo-dev/nsgo-game/issues/4242)）。

以 sRGB 导入贴图集且不生成 mipmap，否则会混合相邻的房间。家具被烘焙在墙面上，所以它随墙面滑动，而不是立在房间里；这是该技术本身的局限。

## 可行走的室内

`kiln floorplan` 为玩家走进去的建筑建模出真正的房间。占地轮廓的每一层沿走廊分成房间，每个房间都有门洞，楼梯间贯穿所有楼层，并在楼板上开洞。窗户位于它所照亮房间的外墙内，所以玻璃后面不会有内墙碰到立面。

```sh
kiln floorplan -footprint l -floors 3 -furnish -o out/house.glb
kiln navmesh out/house.glb -o out/house-nav.json
```

`-footprint` 接受预设 `rect`、`l`、`u` 或 `t`，或任意边与坐标轴平行、角点在 0.5 米网格上的轮廓角点。相同的 `-seed` 生成相同的建筑。模型旁边的 `house.rooms.json` 是房间图：每个房间的楼层、类型、净空多边形、面积，以及其可行走地面上的一个 `anchor` 点；门洞是房间之间的边，入口是通往 `outside` 的边；还有把楼梯间从一层连到下一层的梯段。加上 `-furnish` 时，房间按类型靠墙摆放家具，避开门洞；需要穿过才能到达其他房间的房间会留出一条通道。

`-engine nsgo` 还会写出 `house.scene.yaml`，一个把关卡保留为可编辑 CSG 的 NSGo Game 场景，就像 Godot 的 CSG 白盒那样。每一层和屋顶都是一个带碰撞体的组合节点：墙是 box 图元，门洞和窗洞是 `subtract` 的 box，所以移动一扇门只需改一个 box；楼板和装饰件（窗框与玻璃、入口门框、楼梯栏杆）是在开洞之后并入的 box。图元引用带有模型颜色的 `house.<material>.material.yaml` 文件；楼梯和家具不是 box，来自 `house.props.glb`，每层一个节点。这个场景构建出的包围盒与 `house.glb` 相同，渲染结果也与之一致。

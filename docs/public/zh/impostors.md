---
title: 八面体替身
description: 把模型烘焙成八面体替身贴图集，并用生成的着色器在 Unity、Unreal、Godot 或 NSGo Game 中绘制；烘焙成不需要着色器的公告板云；或把它的片段烘焙成用于人群的动画替身。
group: 指南
order: 46
---

`kiln billboard -mode octahedral` 从覆盖模型上半球（默认，适合立在地面上的物体）或在 `-hemi=false` 时覆盖整个球面的一组方向渲染模型，把各帧打包成 `albedo.png`、`normal.png` 和 `depth.png`，并写出 `impostor.json`。游戏随后用一张朝向相机的卡片代替模型：它的着色器挑出离视线最近的三帧，沿视线在每一帧的深度中步进，找到视线与该帧所见表面的交点，再混合这些交点，使卡片在相机移动时保留视差。`-shader` 会写出这个着色器，并填好本次烘焙的常量：

```sh
kiln billboard -mode octahedral -grid 8 -mesh out/tree-impostor/card.glb -shader unity-hlsl,godot tree.glb
```

| `-shader` | 文件 | 用途 |
|---|---|---|
| `unity-hlsl` | `KilnImpostor.hlsl` | Shader Graph 的 Custom Function 文件，一张图可用于 URP、HDRP 和内置管线：顶点函数接 Vertex Position，片元函数输出 Base Color、Alpha、Alpha Clip Threshold 和物体空间法线。 |
| `unreal-hlsl` | `KilnImpostorVertex.hlsl`、`KilnImpostorPixel.hlsl`、`KilnImpostorUnreal.md` | 两个 Custom 表达式的代码，一个用于 World Position Offset，一个用于像素输出，以及需要连接的节点。 |
| `godot` | `kiln_impostor.gdshader` | Godot 4 空间着色器。 |
| `wgsl` | `kiln_impostor.wgsl` | NSGo Game 自定义材质着色器；其他 WGSL 渲染器绑定同名的相机、绘制和贴图即可使用。 |

文件写入 `<-o>/shaders`，除非 `-shader-out` 指定了其他目录；每个文件的开头都写明了需要连接什么。

## 在 NSGo Game 中

使用 `wgsl` 时，`kiln billboard` 还会在 `-o` 中写出 NSGo Game 绘制替身所需的文件：

- `impostor.material.yaml` 用 `kiln_impostor.wgsl` 绘制卡片，把贴图集绑定到它的 `impostor_albedo`、`impostor_normal` 和 `impostor_depth` 贴图，绘制双面，线性过滤、不用 mipmap 并钳制边缘。
- `model.glb` 是模型（`.glb` 输入原样复制，其他输入导出而来），`card.glb` 是卡片，除非 `-mesh` 指定了其他文件。
- `impostor.scene.yaml` 把两者都放在原点，并用 `visibilityRange` 按相机距离在两者间切换。模型绘制到 JSON 中的 `lodDistance` 为止，在这个距离上包围球在 1080 像素高、60° 的视野里不高于一个烘焙格子；更远处绘制卡片。两者在这个距离的最后十分之一内抖动过渡，卡片的着色器反转了 NSGo Game 的抖动阈值，使两者填满互补的像素（[nsgo-game#4086](https://github.com/nsgo-dev/nsgo-game/issues/4086)）。可以把这两个物体复制到关卡中，或修改它们的距离。
- 所有路径都相对于项目根目录，即 `-o` 所在或其上层最近的含有 `game.yaml` 的目录。`-shader-out` 在其外时，WGSL 会另复制一份到 `<-o>/shaders`；`-mesh` 在其外时，会另在 `-o` 中写出 `card.glb`。

## 绘制卡片

- 顶点阶段会把卡片重建为朝向相机、足以覆盖包围球的大小，所以任何四边形都可以，只用到它的 UV。把它放在模型原点所在的位置，等比缩放，并绘制双面。
- `albedo.png` 是带光照的渲染结果，所以请以无光照方式绘制；或者在平光下烘焙，再交给引擎重新打光。
- 导入贴图集时关闭 mipmap 并钳制边缘，`normal.png` 和 `depth.png` 作为线性数据导入，而不是法线贴图。各帧之间没有留边，mip 层级会混入相邻视角。
- 着色器按引擎的 glTF 导入器的方式把 Kiln 的坐标轴映射到引擎：Unity 镜像 X 轴，Unreal 交换 Y 和 Z 并把米换算成厘米。以其他方式导入的卡片需要修改那一行 `FromEngine` 坐标重排。

## 深度视差

- 有 `depth.png` 时，每个参与混合的帧都会让像素的视线从包围球近侧向远侧均匀步进 8 步，并把第一次穿到表面后方的那一步再二分细化 4 次。视线若从轮廓侧面进入、且比表面深出深度范围的 3% 以上，就是从该帧所见的东西后方穿过：这一帧随即退出混合，而不是把结果变淡。文件开头的 `KILN_MARCH_STEPS`、`KILN_REFINE_STEPS` 和 `KILN_SHELL` 控制这些数值。
- `depth.png` 存的是直通（非预乘）深度，alpha 沿用渲染结果的 alpha；轮廓旁的空像素填入相邻像素的深度，所以过滤时不会在那里读到零深度。贴图集和着色器要用同一版本的 Kiln 烘焙。
- 着色器还会给出表面在视线上的距离，让卡片在表面真正所在的位置与地面和其他几何体相交。Godot 在取消注释 `#define KILN_WRITE_DEPTH` 后写入 `DEPTH`。Unity 和 Unreal 的代码输出 `DepthOffset`，分别接 HDRP 的 Depth Offset 和 Unreal 的 Pixel Depth Offset（乘以物体缩放）。两者都只能把像素往远处推，所以位于卡片前方的表面仍保留卡片的深度。URP 和内置管线没有这样的输出。NSGo Game 目前不能写片元深度（[nsgo#5097](https://github.com/nsgo-dev/nsgo/issues/5097)），卡片保留自身的深度；WGSL 中的 `kiln_clip_depth` 为能写深度的渲染器给出这个值。

Kiln 的测试用 NSGo Game 编译 WGSL 着色器；在装有 glslang 的环境中，还用它的 HLSL 和 GLSL 前端编译 HLSL 与 Godot 的帧映射代码；CI 中不会用 Unity、Unreal 和 Godot 本身来编译它们。

## 公告板云

远景层级需要从各个方向看都站得住、又不想依赖运行时着色器时，`kiln billboard -mode cloud` 会把卡片贴合到模型自身的表面上，而不是让卡片交叉穿过模型中心，方法来自 Décoret 等人的 *Billboard Clouds for Extreme Model Simplification*（2003）。每张卡片代表与它距离在 `-cloud-error`（包围盒对角线的一个比例）以内的三角形，并显示这些三角形单独渲染的样子，所以结果是一个普通的 `.glb`，由透明度裁剪的四边形组成；从上方和卡片之间的角度看，它仍保留轮廓，而交叉卡片在这些角度会缩成一条线。`kiln lodgen -far-lod cloud` 会把它追加为层级链的最后一级。

```sh
kiln billboard -mode cloud -cloud-planes 12 -o out/tree-cloud.glb tree.glb
```

`-cloud-planes` 用完后仍没有卡片的三角形不会被绘制；JSON 里的 `cloud` 会统计它们，并给出顶点被移动的最大距离。提高卡片数直到这类三角形很少；如果树干这样的细长部分被拆成彼此分开的几张卡片，就调低误差。

## 动画替身

人群和远处的角色会动，静态替身不够用。`kiln animimpostor` 把蒙皮模型的 glTF 片段逐帧烘焙出来，视角可以是绕竖直轴的一圈偏航视角（`-layout yaw`，适合绕 Y 轴旋转的卡片上的直立角色），也可以是同样的八面体网格（`hemi` 或 `octa`），思路与 Unreal 的人群 LOD 和八面体替身一致，只是延伸到了时间上。

```sh
kiln animimpostor hero.glb -clips idle,walk -views 8 -frames 8 -size 64x128 -depth -o out/hero-crowd
```

- 所有格子共用同一个取景和同一个支点，即根节点静止位置在最低的脚处，所以卡片立在实体的位置上。根节点的位移会从格子中去掉，并按帧以 `rootMotion` 写进 `impostor.json`，由游戏据此移动实体；`-root-motion keep` 则把位移留在画面里。
- `impostor.json` 给出每个视角的方向和相机坐标轴、每个片段的帧、帧率和是否循环，以及每帧所在的页和偏移。着色器挑出离相机最近的视角（偏航视角下，即从角色看相机的方位角 `atan2(x, z)`，取整到 360° / `-views` 的倍数），按片段的时间选帧，再采样 `frames[f].uvOffset + views[v].uvOffset + uv * cell.uvScale`。
- `normal.png` 存放相机空间法线，用于给卡片重新打光；`-depth` 写出 `depth.png`，经由 `bounds` 中的球体，用于视差或深度偏移混合。`-ktx2` 会把每一页另存为 KTX2。
- `-shader` 为与 `kiln billboard` 相同的目标写出运行时着色器，并填好本次烘焙的视角、取景、页和片段。它挑出离相机最近的偏航视角，或混合最近的两个（`-shader-blend`，默认开启），网格布局则混合最近的三个视角；再在片段的帧范围内取第 `floor(t × fps)` 帧，循环片段回绕，不循环的停在最后一帧；然后采样格子，用 `normal.png` 重新打光，并像 `kiln billboard` 一样在 `depth.png` 中步进。

```sh
kiln animimpostor hero.glb -clips idle,walk -views 8 -depth -shader unity-hlsl,unreal-hlsl,godot,wgsl -o out/hero-crowd
```

每个实例在 `TimeOffset + Speed × Time` 秒处播放片段 `Clip`，所以一个材质就能驱动步调各异的人群：

| 引擎 | 时钟 | 逐实例参数 |
|---|---|---|
| Unity | Time 节点接到 `Time` 输入 | `Clip`、`TimeOffset`、`Speed`，来自 `MaterialPropertyBlock` 或实例化属性 |
| Unreal | Time 节点接到 `Time` 输入 | Instanced Static Mesh 的 `PerInstanceCustomData` 0、1、2，或 Custom Primitive Data |
| Godot | `TIME` | `instance uniform` `kiln_clip`、`kiln_time_offset`、`kiln_speed`，用 `set_instance_shader_parameter` 设置 |
| NSGo Game | 物体的 `tint` | 材质参数 `kiln_clip`、`kiln_time_offset`、`kiln_speed` |

- `impostor.scene.yaml` 在 NSGo Game 中为每个片段画一张卡片，经 `impostor.material.yaml` 使用 `shaders/kiln_anim_impostor.wgsl`。NSGo Game 不给自定义着色器提供时钟，材质参数在场景编译时就固定了（[nsgo-game#4130](https://github.com/nsgo-dev/nsgo-game/issues/4130)），所以由游戏把每张卡片的播放位置写进它的 `tint`：红色是片段序号，绿色 × 256 + 蓝色是以毫秒计的时间。白色的 `tint` 则在 `kiln_time` 处播放 `kiln_clip`。WGSL 把每一页绑定为单独的贴图，总共最多 16 张。
- `-scene-sprites` 改为写出旧的场景，以 `sprite3d` 播放 `strips/` 中每个片段的正面视角。它不需要游戏设置播放位置就能播放，但 `sprite3d` 不能按相机方向挑选格子（[nsgo-game#4127](https://github.com/nsgo-dev/nsgo-game/issues/4127)）。

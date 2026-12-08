# Kiln

[English](README.md) | **简体中文**

面向 agent 的无头 3D 建模、渲染与动画工具，基于 [NSGo Game](https://github.com/nsgo-dev/nsgo-game)。

![kiln 渲染的骑自行车的鹈鹕](docs/images/pelican.gif)

agent 用 NSGo Game 的场景文件描述场景，用 NSGo Game 的时间线过场动画（cutscene）及其播放的动画文件描述运动。Kiln 在 CPU 上把它们渲染成 PNG 逐帧图片、GIF 或 MP4，不需要窗口和 GPU，并报告构建出了什么、哪里看起来不对，附带文件、行号和修改建议，让 agent 能在“渲染、查看、修改”的循环里迭代。

## 命令

- `kiln init` 生成游戏资产起手项目：可直接渲染的 `character`、`prop` 或 `scene` 模板（包含材质，`character` 另含循环动画），或供 `kiln sculpt` 使用、只含一个 `*.sculpt.yaml` 的 `sculpt` 模板。
- `kiln check` 加载场景和过场动画，在 CPU 上摆出每一帧的姿态，并列出所有发现：单位写错、零件悬空或落在视野外、IK 目标够不着、循环首尾接不上，并支持游戏资产预算门禁（`-budget mobile|desktop|hero`、`-max-tris`、`-max-materials`、`-max-bones`、`-require-uv`、`-require-watertight`、`-require-grounded`）。有任何错误时退出码为 1。
- `kiln inspect` 以 JSON 报告构建结果：数量（顶点、三角形、骨骼）、包围盒、相机、灯光、烘焙光照贴图、相互接触的零件分组、像素拾取（`-pick`）、物体距离测量（`-measure`）、蒙皮及其关节与权重检查（`-skins`）、网格拓扑与 3D 打印检查（`-topology`）、可见性过滤（`-isolate`/`-hide`）、IK 伸展范围、根运动位移及轨迹峰值速度。
- `kiln render` 渲染一张静帧（或通过 `-all-cameras` 一次渲染全部相机），可以摆到动画的任意时间或帧，并支持 FXAA、色彩管理覆盖（`-exposure`、`-tonemap`、`-gamma`、`falsecolor`）、局部区域渲染（`-region`）、多通道 AOV（`-passes` 含 `ao`，`-format exr` 下自动打包为单文件多层 OpenEXR）、透明/16 位 PNG、背景合成（`-bg-color`、`-bg-image`）、线性 HDR/OpenEXR 输出、白模/面朝向/UV 棋盘/MatCap/AO 着色、视口叠加（`-wireframe`、`-grid`、`-bounds`、`-skeleton`、`-gizmos`、`-guides`、`-stamp`）、可见性覆盖（`-isolate`、`-hide`）、三点棚拍布光（`-studio`）、立体 3D（`-stereo`）、自由环绕/定点/焦距相机（`-orbit`、`-cam-pos`、`-look-at`、`-focal-length`）、运动模糊、360° 全景、运动路径叠加、标准视角（`-view`、`-frame-object`）及带保边降噪（`-denoise`）的离线 CPU 路径追踪。
- `kiln frames` 渲染动画的各帧，附带联系表和记录像素哈希的清单，并可选输出 GIF，以及借助 ffmpeg 输出 MP4。
- `kiln views` 渲染带标注的多视角拼图（`front`、`right`、`back`、`left`、`top`、`iso`），支持指定目标对象。
- `kiln turntable` 围绕场景或目标对象 360° 环绕渲染，无需编写过场动画即可生成帧序列、联系表、`manifest.json` 及可选无缝循环 GIF/MP4。
- `kiln sprite` 将静态或动画 3D 资产按 1/2/4/8/16 个均匀方向烘焙为透明底精灵表 PNG 和引擎可直接读取的 JSON 图集（含帧矩形、地面锚点与紧致裁剪框）。
- `kiln material` 在三点棚拍光照下对任意独立 `*.material.yaml` 文件渲染 Blender 风格的材质球预览（`sphere`、`box`、`torus`、`cylinder`、`capsule`、`plane`）。
- `kiln batch` 运行 YAML 渲染队列，在同一已加载场景上批量渲染多相机、视角、着色模式、布光或姿态。
- `kiln bake` 将静态光照贴图和光照探针烘焙到场景旁的 `<scene>.lightmaps.yaml`，`render`、`frames`、`inspect` 和 `check` 会自动加载。
- `kiln import` 将外部 `.glb`、`.gltf`、`.obj` 或 `.stl` 模型导入为可直接渲染的 `*.scene.yaml`，支持自动构图、落地、尺寸归一化及可选预览渲染。
- `kiln mesh` 运行几何修改器（Loop 细分、QEM 减面、一键 `-lods` 链与 `lods.json`、`-mirror` 镜像、Taubin `-smooth` 保体积平滑、`-taper`/`-twist`/`-bend` 变形、自动 UV 展开、居中、落地、尺寸归一化）并导出为 `.glb`（保留蒙皮、顶点色和 PBR 贴图），或导出为 `.obj`、`.stl` 并警告它们丢弃的内容。
- `kiln sculpt` 从声明式 SDF/Metaball 平滑融合 `*.sculpt.yaml` 文件（[格式说明](docs/authoring.md)）提取水密有机 3D 网格（支持图元旋转、沿样条扫掠的圆管与扁平带状图元（也可用一行起止点加粗细剖面书写，并可选透镜或椭圆截面，使叶片、羽毛、角与刀刃轮廓锐利）、将部件折叠进各自平滑场、或作为独立外壳按自身分辨率单独提取（使层叠的薄部件保持为互不粘连的独立表面）的融合组、按图元指定材质与平滑过渡的颜色（颜色边缘可独立于形状融合保持锐利，并可逐纹素烘焙为基础色贴图，蒙皮网格默认烘焙），只为形状内部表面上色而不改变表面的绘制图元，可将图元与圆管控制点吸附到其之前已融合实体表面上（或悬浮于表面外设定距离处）的表面吸附，可将单个图元展开为长度渐变、扇形排布并渐变颜色的一排副本的阵列重复，可嵌套的局部坐标系（让肢体、翅膀或车轮在各自坐标中书写）与可转动它们的命名姿势，可保持棱线与转角锐利的锐边图元，可限定在某个区域内、直接位移网格表面或逐纹素烘焙为切线空间法线贴图的 fbm、脊状或条纹表面细节层，可选骨骼与平滑自动权重以导出可由过场动画摆姿的蒙皮 `.glb`，最高 1024 的分辨率配合三角形预算可保留毫米级细节，以及平滑、减面、自动 UV 展开、落地与可显示法线贴图的 MatCap 预览）并导出为 `.glb`、`.obj` 或 `.stl`。
- `kiln export` 将构建好的 3D 场景（全部或 `-only` 选定对象、静止或 `-t`/`-frame` 姿态、glTF 蒙皮骨骼与完整 PBR 贴图，以及多条命名 `-anim name=file.cutscene.yaml` 动画片段）导出为 `.glb`、`.obj` 或二进制 `.stl` 文件。
- `kiln uv` 导出 2D `[0,1]` UV 线框布局图并审计 UV 覆盖率、重叠率、越界及零面积 UV 三角形。
- `kiln scopes` 分析 PNG、EXR 与 HDR 图像的曝光、亮度分位、高光/暗部裁切、饱和度及动态范围，并可选生成 RGB/亮度直方图。
- `kiln diff` 逐像素对比两张 PNG 渲染图，输出差异指标（`MAE`、`PSNR`、差异包围盒）及可选的 `A | B | DIFF` 可视化热力图。
- `kiln compare` 按 `*.reference.yaml` 文件（[格式说明](docs/authoring.md)）中声明的正交参考图衡量场景或雕刻：以参考图自身的比例与锚点取景、不自动构图，逐视图报告 IoU、面积、范围、各边以米计的超出量，以及多出与缺少区域的深度和所属的场景对象或雕刻图元，并输出带标注的叠加对比图。
- `kiln fit` 在你给定的范围内，用确定性的有界搜索调整你指定的雕刻数值（位置、半径、尺寸、旋转、圆管控制点），使其轮廓贴合同一参考文件中的参考图，将结果写回文件副本（其余字节保持不变），并报告补丁及每个视图拟合前后的 IoU。
- `kiln schema` 输出场景格式的 JSON Schema。

每个命令都支持 `-json`，此时 stdout 上恰好输出一个 JSON 文档，失败时也是如此。

## 安装

Kiln 是一个 Go 程序，需要 `apps/kiln/go.mod` 中声明的 Go 版本。在本仓库的克隆中运行：

```sh
cd apps/kiln
go install ./cmd/kiln
```

## 试用

在 `apps/kiln` 目录下，对上面的示例运行：

```sh
kiln check   examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop
kiln inspect examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop -track ankle_r,pedal_r_foot -json
kiln render  examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop -frame 7 -size 480x270
kiln frames  examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop -size 480x270 -ss 2 -gif
```

`check` 和 `inspect` 用时远不到一秒。渲染会用满所有核心，一帧的耗时既取决于像素，也同样取决于要画的三角形数：示例鹈鹕共 16,000 个三角形，480x270 下要几秒；合计 540,000 个三角形的雕刻网格场景约需一分钟，所以要频繁渲染的雕刻件先用 `triangles` 设定三角形预算。`-msaa 4` 平滑边缘只多花约 15%，`-ss 2`（2 倍超采样）的耗时是原来的四倍。同一场景、时间和尺寸，在同一架构的每台机器上得到完全相同的像素；`manifest.json` 记录了架构和每一帧的哈希。

## Go 库

外部 Go 应用可以直接导入 `github.com/nsgo-dev/kiln-app/apps/kiln/pkg/kiln` 嵌入 Kiln 的无头 3D 渲染器：

```go
sc, ds, err := kiln.LoadModel("model.glb", kiln.ModelOptions{NormalizeSize: 2.0, StudioLighting: true})
// Or load a scene from disk / fs.FS:
// sc, ds, err := kiln.LoadScene("scene.yaml", kiln.SceneOptions{BakeProbes: true})
// cs, cds, err := kiln.LoadCutscene("clip.cutscene.yaml", sc, kiln.CutsceneOptions{FPS: 24, Loop: true})

sess, err := kiln.NewSession(sc, kiln.SessionOptions{
    Width:       640,
    Height:      360,
    Transparent: true, // alpha-premultiplied *image.RGBA with alpha-0 background
    MSAA:        4,
})
defer sess.Close()

bounds, _, _ := sc.Bounds("")
cam := kiln.OrbitCamera(bounds, 35, 20, 0, 40, 640.0/360.0)
img, stats, err := sess.Render(cam)
```

`pkg/kiln` 不读写 `os.Stdout`/`os.Stderr`，也不调用 `os.Exit`，返回结构化的 `[]kiln.Diagnostic`，并在反复或乱序调用 `Cutscene.Seek(t)` 时保持确定性渲染。

## 文档

- [为 kiln 编写场景](docs/authoring.md)：单位与坐标轴、枢轴、CSG、用时间线过场动画制作动画、确定性，以及所有诊断代码。
- [命令参考](docs/cli-reference.md)：每个命令和参数。
- [鹈鹕示例](apps/kiln/examples/pelican/README.md)：演示场景是怎样搭建的。
- [架构](ARCHITECTURE.md)：各个包以及对上游问题的绕行方案。

## 开发

命令行是 `apps/kiln` 下的 Go 模块：

```sh
cd apps/kiln
go vet ./...
go test ./...
```

修改命令或参数后，用 `go test ./internal/cli -run TestReference -update` 重新生成命令参考。

---
title: 简介
description: Kiln 是什么、有哪些用法，以及从哪里开始。
group: 入门
order: 1
---

Kiln 是面向智能体的无头 3D 建模、渲染与动画工具，基于 [NSGo Game](https://github.com/nsgo-dev/nsgo-game) 构建。智能体用 NSGo Game 场景文件描述场景，用时间线过场动画描述运动。Kiln 无需窗口即可渲染静帧、GIF 或 MP4，并输出带文件、行号与修复建议的诊断信息，让智能体能在闭环中持续迭代。

![kiln 渲染的骑自行车的鹈鹕](../../images/pelican.gif)

## 能做什么

- **无头渲染**：支持抗锯齿、HDR 与 OpenEXR 多通道 AOV、叠加层、全景和运动模糊，用多核 `-fast` 光栅化快速预览 200k–1M 三角形的模型，或进行带降噪的离线路径追踪。
- **精确到行的诊断**：在渲染前捕获单位错误、零件悬空、IK 越界、循环断口和游戏资产预算超限。
- **雕刻与建模**：从 `*.sculpt.yaml` SDF 雕刻中提取水密网格，构建参数化 `*.cad.yaml` 零件和混合 `*.assembly.yaml` 资产。
- **对比与拟合**：对照参考图衡量轮廓，并通过有界的确定性搜索拟合雕刻或 CAD 参数。
- **制作游戏资产**：烘焙光照贴图、PBR 贴图和精灵表，合成程序化纹理，为人形、四足、鸟类、蛇类、六足与蜘蛛网格自动绑定骨骼、为人形与四足骨架生成动画片段，导入 `.glb`、`.obj`、`.stl`、`.ply`、`.fbx`、USD `.usda`、`.usdc` 与 `.usdz`、Collada `.dae`、Alembic `.abc` 缓存、`.3mf`、Blender `.blend` 和 MagicaVoxel `.vox`，并导出除 `.blend` 与 `.vox` 外的这些格式以及 `.step`，体素化的模型则可写成 `.vox` 或 NSGo Game 体素世界。
- **绘制 2D 场景**：渲染 NSGo Game 2D 场景，并把 3D 资产烘焙成 NSGo Game 可直接加载的精灵图集。
- **查找与生成素材**：下载免费的模型、材质和 HDRI 并记录其许可证与署名，或生成概念图和 3D 模型。

渲染命令默认 `-device auto`，有 GPU 时用本机 GPU 渲染。产出游戏资源的 `sprite` 和 `batch` 默认使用 `-device cpu`，同一 `GOARCH` 下逐位一致。

## kiln 命令

`kiln` 命令是主要入口，智能体和人都用它。除 `mcp`、`schema` 和 `spec` 外每个命令都支持 `-json`，并在 stdout 输出恰好一个 JSON 文档（失败时亦然）。`kiln preview` 在桌面窗口中打开智能体刚写好的内容供人查看，`kiln mcp` 为没有 shell 的智能体提供核心循环。[快速开始](getting-started.md)介绍如何安装并完成第一次渲染。

## Go 库

[`pkg/kiln`](../../../apps/kiln/pkg/kiln) 把 Kiln 的渲染器嵌入 Go 程序：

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

- 它从不写 `os.Stdout` 或 `os.Stderr`，也不调用 `os.Exit`，返回结构化的 `[]kiln.Diagnostic`。
- `kiln.Check`、`kiln.Spec`、`kiln.Schema` 和 `kiln.Build` 在进程内运行与 CLI 相同的创作循环，可读磁盘或 `fs.FS`，支持取消、草稿精度、依赖追踪和可选的限额缓存。
- 反复或乱序调用 `Cutscene.Seek(t)` 时姿态保持确定。
- 机器有 GPU 且程序用 `import _ "github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln/gpu"` 链接了 GPU 后端（NSGo 应用已自带）时，会话在 GPU 上渲染，否则在 CPU 上渲染；需要逐位一致的像素时设置 `Device: kiln.DeviceCPU`。
- [`pkg/kilncli`](../../../apps/kiln/pkg/kilncli) 让链接了 Kiln 的程序直接充当 `kiln` 命令，无需附带可执行文件，并带有讲解整套流程的智能体技能。

## NSGo 组件

[`pkg/modelview`](../../../apps/kiln/pkg/modelview) 把任意 Kiln 源文件作为可交互、透明合成的 3D 模型嵌入 NSGo 界面。模型静止时只显示静态渲染图，旋转或拖动前不创建 GPU 表面；它在后台先构建草稿再构建完整资产，在 UI 线程之外回退到 CPU 渲染，并可用 `RenderStill` 在无窗口时渲染静帧。[`examples/modelview`](../../../apps/kiln/examples/modelview) 演示了它在应用中的用法。

## 从哪里开始

1. [快速开始](getting-started.md)：安装 Kiln，渲染鹈鹕示例，连接智能体。
2. [编写场景](authoring.md)：kiln 读取的文件、约定、动画、确定性和全部诊断代码。
3. [免费 3D 素材](assets.md)：搜索和下载素材库中的素材，以及它们的许可证。
4. [生成式资产](generate.md)：由生成式服务产出的概念图、多视图和 3D 模型。
5. [顶点动画贴图](vat.md)：为游戏着色器烘焙的蒙皮、形变和刚体动画。
6. [八面体替身](impostors.md)：烘焙成替身贴图集的模型，以及绘制它们的着色器。
7. [室内](interiors.md)：房间贴图集和标记好的窗户，让建筑的每扇窗后都有一个房间；以及带房间、门洞和楼梯的可行走平面布局。
8. [纹理合成](texture-synthesis.md)：从样本生成的任意尺寸无缝贴图及其 PBR 贴图，以及随机平铺的数据和着色器。
9. [精灵形状](spriteshape.md)：带平铺填充、按坡度挑选的边缘精灵、转角和碰撞体的 2D 样条地形。
10. [由瓦片地图生成 3D 关卡](tilemap3d.md)：把 Tiled 和 LDtk 地图搭成分块的 3D 关卡，带方块、坡道、精灵、套件构件、碰撞体和对象节点。
11. [命令参考](cli-reference.md)：全部命令和参数。

示例 [`pelican`](../../../apps/kiln/examples/pelican/README.md) 和 [`hop`](../../../apps/kiln/examples/hop/README.md)（一个小型 2D 场景）完整演示了场景的写法。Kiln 以 [Apache-2.0 许可证](../../../LICENSE)开源。

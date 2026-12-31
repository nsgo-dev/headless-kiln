<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../../.github/banner/zh-dark.webp">
    <source media="(prefers-color-scheme: light)" srcset="../../.github/banner/zh-light.webp">
    <img alt="Kiln" src="../../.github/banner/zh-light.webp" width="100%">
  </picture>
</p>

<p align="center">
  <a href="../../README.md">English</a> |
  <strong>简体中文</strong>
</p>

<p align="center">
  <a href="../../LICENSE"><img alt="许可证" src="https://img.shields.io/badge/license-Apache--2.0-blue"></a>
</p>

<p align="center">
  面向 agent 的无头 3D 建模、渲染与动画工具，基于 <a href="https://github.com/nsgo-dev/nsgo-game">NSGo Game</a>。
</p>

<p align="center">
  <img src="../../docs/images/pelican.gif" alt="kiln 渲染的骑自行车的鹈鹕">
</p>

agent 用 NSGo Game 场景文件描述场景，用时间线过场动画描述运动。Kiln 无需窗口即可渲染静帧、GIF 或 MP4（有 GPU 时用 GPU，也可在 CPU 上逐位一致地渲染），并输出带文件、行号与修复建议的诊断信息，让 agent 能在闭环中持续迭代。

## 特性

- **无头渲染**：支持 MSAA、HDR 与 OpenEXR 多通道 AOV、着色模式、叠加、全景和运动模糊，用 `-fast` 快速预览百万三角形模型，或用带降噪的路径追踪渲染。
- **精确定位诊断**：在渲染前捕获单位错误、零件悬空、IK 越界、循环断口和游戏资产预算超限。
- **声明式建模**：从 `*.sculpt.yaml` 构建水密的 SDF 雕刻，从 `*.cad.yaml` 构建参数化零件，从 `*.assembly.yaml` 构建混合资产。
- **参考图拟合**：对照 `*.reference.yaml` 或参考图比较轮廓，并据此拟合雕刻或 CAD 参数。
- **资产管线**：烘焙光照贴图与 PBR 贴图，合成程序化纹理，运行网格修改器与 LOD，导入或导出 glTF、FBX、OBJ、STL、PLY、3MF、Collada、USD 和 Alembic 缓存，导入 Blender 文件，并导出 STEP。
- **绑定与动画**：为人形与各类生物自动绑定骨骼，生成移动、战斗与翻越片段，重定向动作捕捉并编辑片段。
- **2D 场景与游戏精灵**：渲染 NSGo Game 2D 场景，把 3D 资产烘焙为带 TexturePacker 图集的精灵表，可选像素风。
- **免费素材库**：搜索并下载 CC0、CC-BY 与公有领域的模型、材质和 HDRI，并记录许可证与署名。
- **可嵌入 Go 库与 NSGo 组件**：用 `pkg/kiln` 在进程内检查、构建和渲染资产，或用 `pkg/modelview` 在 NSGo 界面中嵌入交互式 3D 模型。

## 安装

从 [GitHub Releases](https://github.com/nsgo-dev/headless-kiln/releases) 下载对应系统的 `kiln` 压缩包；在精简版 Linux 上，`tar` 解压 `.tar.xz` 需要先装 `xz-utils`。有改动时每周一发布一个版本。也可以用 Go 安装发布版本，需要 `apps/kiln/go.mod` 中声明的 Go 版本：

```sh
go install github.com/nsgo-dev/headless-kiln/apps/kiln/cmd/kiln@latest
```

要构建当前的 `main`，在克隆仓库后运行：

```sh
cd apps/kiln
go install ./cmd/kiln
```

Claude Code、Codex 等智能体只从各自的技能目录加载技能，因此要把讲解 Kiln 工作流程的智能体技能安装到那里；每次升级后重新运行该命令，让技能与二进制保持一致：

```sh
kiln skill -install claude,codex
```

`agents` 安装到 `~/.agents/skills`，给出路径则安装到该技能目录。

`kiln preview` 在 `kiln-preview` 中显示模型与场景。它是基于 NSGo 的桌面查看器，需要显示器。下载同一版本的 `kiln-preview` 压缩包，把程序放到 `kiln` 旁边或 `PATH` 中；从克隆构建时，这样安装：

```sh
cd apps/preview
go install ./cmd/kiln-preview
```

## 使用

在 `apps/kiln` 目录下运行鹈鹕示例：

```sh
kiln check   examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop
kiln inspect examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop -track ankle_r,pedal_r_foot -json
kiln render  examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop -frame 7 -size 480x270
kiln frames  examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop -size 480x270 -ss 2 -gif
```

除 `mcp`、`schema`、`skill` 和 `spec` 外每个命令都支持 `-json`，并在 stdout 输出恰好一个 JSON 文档（失败时亦然）。运行 `kiln help` 查看各用途的核心命令，`kiln help -search "<任务>"` 查找适合某个任务的命令，`kiln help <命令>` 查看示例和常用参数，`kiln help <命令> -full` 或[命令参考](../../docs/public/en/cli-reference.md)查看完整参数。检查结果按种类归并，提示只计数；每个命令都支持的 `-full` 会逐条列出全部。

| 命令 | 用途 |
| --- | --- |
| `init` | 生成 `character`、`prop`、`scene`、`sculpt`、`skinned`、`cad` 或 `assembly` 起手项目。 |
| `check` | 校验场景、动画、游戏资产预算、间隙、壁厚以及 FDM、SLA 或 SLS 的 3D 打印可行性；有错误时退出码为 1。 |
| `inspect` | 以 JSON 输出场景、雕刻件、CAD 模型、组装件与导入模型的统计、包围盒、连通组、拾取、间隙、接触、截面、壁厚、打印可行性、蒙皮、拓扑审计和识别出的几何特征（平面、孔、凸台、对称面、亏格）。 |
| `render`、`frames` | 渲染场景或模型文件的静帧，或帧序列，支持 AOV、叠加层、路径追踪、GIF 与 MP4。 |
| `views`、`turntable`、`sprite` | 渲染多视角拼图（编辑时用 `views -draft` 几秒即可看到）、360° 环绕转盘或带 JSON 图集的多方向精灵表。 |
| `material`、`texture`、`batch`、`bake`、`bakemaps`、`multires`、`project` | 预览独立或程序化材质球、由预设或图层栈合成程序化 PBR 贴图、运行 YAML 渲染队列、烘焙光照贴图与探针、烘焙高模到低模 PBR 贴图、把雕刻细节存成低模笼体上的细分置换层级和矢量置换贴图，或把概念图投射烘焙到模型的 UV 图集上。 |
| `assets` | 搜索免费模型、材质与 HDRI 素材库，下载素材并记录其许可证与署名，管理部分素材库所需的 API 密钥。 |
| `gen`、`character` | 用约 1100 个程序化生成器之一制作网格、主题套件（如酒馆或地牢）或纹理（`kiln gen -search <关键词>` 查找，`kiln gen <家族> <种类>` 运行），通过 OpenAI 兼容的图像 API 生成概念图与角色多视图，通过腾讯混元 3D 生成 3D 模型，或把 `*.character.yaml` 从多视图一路做到模型、场景与转台动画。 |
| `tripo` | 通过 Tripo 从提示词、图片或多视图生成 3D 模型，并登录 Tripo。 |
| `import`、`convert`、`gsplat`、`mesh`、`export` | 导入模型、将 `.fbx`、`.usda`、`.usdc`、`.usdz`、`.dae`、`.abc`、`.3mf`、`.blend`、`.vox`、`.ply`、VRM `.vrm` 虚拟形象与 Quake/TrenchBroom `.map` 关卡转为 `.glb`、清理高斯泼溅（Gaussian splat）采集结果或将其转为网格、运行网格与 LOD 修改器，或导出 `.glb`、`.fbx`、`.dae`、`.obj`、`.stl`、`.ply`、`.3mf`、`.step`、`.usda`、`.usdc`、`.usdz`、`.abc` 与笔刷 `.map` 关卡。 |
| `sculpt`、`cad`、`assemble` | 构建有机 `*.sculpt.yaml` 网格、参数化 `*.cad.yaml` 硬表面零件，或混合 `*.assembly.yaml` 资产。 |
| `draw` | 输出带尺寸标注的 SVG 工程图：第三角投影视图、虚线隐藏线、孔与凸台标注和标题栏。 |
| `uv`、`scopes`、`texdiff` | 审计 UV 布局、分析曝光与直方图，或逐像素对比两张渲染图。 |
| `reference`、`compare`、`fit` | 将概念图或三视图转换为参考遮罩与 `*.reference.yaml`，对照它或直接 `-ref-*` 图片衡量轮廓偏差，并拟合雕刻或 CAD 参数。 |
| `preview` | 在 `kiln-preview` 桌面窗口中显示模型或场景，复用已打开的窗口。 |
| `mcp` | 通过 stdio 把 `check`、`inspect`、`build`、`render`、`views` 和 `compare` 作为 MCP 工具提供。 |
| `spec`、`schema` | 输出 kiln 读取的任一 YAML 格式（`kiln spec` 列出全部）的示例和键（`kiln spec scene`，用 `kiln spec scene light` 查看一部分，用 `-full` 查看全部）或 JSON Schema，例如 `cad`、`sculpt`、`assembly`、`texture`、`character`，或 NSGo Game 的 `scene`、`material`、`animation`。 |

`check` 和 `inspect` 用时远不到一秒。渲染耗时同时取决于三角形数和像素数，频繁渲染高面数雕刻件前建议先设置 `triangles` 预算。使用 `-device cpu` 时，同一 `GOARCH` 下输出像素完全一致，`manifest.json` 会记录架构与每帧哈希。

想让人查看 Agent 刚写好的资产时，`kiln preview` 会在 `kiln-preview` 窗口中打开它；若窗口已打开，则切换到该资产并把窗口提到最前。资产文件一有改动，窗口就会重新加载。`-new-window` 则另开一个窗口。

```sh
kiln preview examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml
```

没有 shell 的智能体可把 `kiln mcp` 加进客户端的 MCP 配置。它只提供编写、查看和与参考图比对的循环，其余命令只在 CLI 中提供。

- 每个工具接受文件路径 `path` 或内联 YAML `text`（`views` 和 `compare` 只接受 `path`），以 `dir` 解析相对路径，命令的其他参数放在 `args` 中，返回该命令的 `-json` 文档。
- `render`、`views` 和 `compare` 还能返回 PNG 图像，`build` 能返回预览图。
- `kiln skill` 输出的智能体技能以提示词 `kiln-workflow` 和资源 `kiln://skill/SKILL.md` 提供，服务器指令要求智能体在编写模型前先读它；各配方及其示例文件是 `kiln://skill/recipes/` 下的资源。
- 各格式的 `kiln spec` 与 `kiln schema` 以资源 `kiln://spec/<format>` 和 `kiln://schema/<format>` 提供。

```json
{
  "mcpServers": {
    "kiln": { "command": "kiln", "args": ["mcp"] }
  }
}
```

## Go 库

外部 Go 应用可直接导入 `github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln` 嵌入无头渲染器：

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

- `pkg/kiln` 不写 `os.Stdout`/`os.Stderr`，也不调用 `os.Exit`，返回结构化的 `[]kiln.Diagnostic`，并在反复或乱序调用 `Cutscene.Seek(t)` 时保持姿态确定。
- `kiln.Check`、`kiln.Spec`、`kiln.Schema` 和 `kiln.Build`（支持 `context.Context`、草稿精度与可选限额的 `CacheDir`）在进程内运行与 CLI 相同的创作闭环。
- 会话默认使用 `kiln.DeviceAuto`：机器有 GPU 且程序用 `import _ "github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln/gpu"` 链接了 GPU 后端（NSGo 应用已自带）时在 GPU 上渲染；需要逐位一致的像素时设置 `Device: kiln.DeviceCPU`。
- `github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/modelview` 在 NSGo 界面中嵌入任意 Kiln 资产，透明合成，静止时显示静态图，旋转或拖动时实时渲染（见 `apps/kiln/examples/modelview`）。
- `github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kilncli` 让链接了 Kiln 的程序直接充当 `kiln` 命令，只需在 `main` 第一行调用 `kilncli.Dispatch()`；GPU 后端由程序自行链接。

## 文档

文档发布在 [nsgo.dev/kiln/docs](https://nsgo.dev/kiln/docs/)，源文件位于 [docs/public](../../docs/public/en/index.md)。

- [编写场景](../../docs/public/en/authoring.md)：场景规范、雕刻与参考图格式、动画、确定性与全部诊断代码。
- [命令参考](../../docs/public/en/cli-reference.md)：自动生成的全部命令与参数说明。
- [免费 3D 素材](../../docs/public/en/assets.md)：搜索、下载和使用素材库中的素材，以及它们的许可证与 API 密钥。
- [生成式资产](../../docs/public/en/generate.md)：由生成式服务产出的概念图、多视图与 3D 模型，以及它们的费用、缓存与来源记录。
- [顶点动画贴图](../../docs/public/en/vat.md)：软体与刚体 VAT 资源包、叠放的片段、PNG 与 EXR 格式、着色器解码数学，以及 NSGo Game 播放器。
- [八面体替身](../../docs/public/en/impostors.md)：替身贴图集、生成的用于绘制它们的 Unity、Unreal、Godot 和 WGSL 着色器，以及无需着色器的公告板云。
- [室内](../../docs/public/en/interiors.md)：带家具的房间贴图集、每扇窗标记一个房间的建筑立面、用于 Unreal、Unity 和 Godot 的室内映射着色器，以及带房间图的可行走平面布局。
- [精灵形状](../../docs/public/en/spriteshape.md)：世界空间平铺的填充、按法线角度挑选的边缘精灵、转角精灵与碰撞体组成的 2D 样条地形，输出到 NSGo Game、Godot 和 Unity。
- [由瓦片地图生成 3D 关卡](../../docs/public/en/tilemap3d.md)：把 Tiled 和 LDtk 地图变成由贴图方块、坡道、精灵和套件构件组成的分块 3D 关卡，带合并的碰撞体，地图中的对象成为场景节点。
- [纹理合成](../../docs/public/en/texture-synthesis.md)：从样本拼贴出的任意尺寸无缝贴图及对齐的 PBR 贴图，以及隐藏重复的随机平铺数据和 GLSL、Unity、Unreal、Godot 与 WGSL 着色器。
- [鹈鹕示例](../../apps/kiln/examples/pelican/README.md)：演示场景搭建说明。
- [Hop 示例](../../apps/kiln/examples/hop/README.md)：带精灵图集与时间线过场动画的小型 2D 场景。
- [架构](../../ARCHITECTURE.md)：代码地图、边界、核心流程与设计主题。
- [Agent 指南](../../AGENTS.md)：仓库规范与验证流程。

## 开发

命令行与 Go 库位于 `apps/kiln`，桌面查看器位于独立模块 `apps/preview`，同样的命令在两处都适用：

```sh
cd apps/kiln
gofmt -l .
go vet ./...
go test ./...
```

修改命令或参数后，用 `go test ./internal/cli/clitests8 -run TestReference -update` 重新生成[命令参考](../../docs/public/en/cli-reference.md)的各页 `docs/public/en/cli-reference*.md`。改动代码前请先阅读 [ARCHITECTURE.md](../../ARCHITECTURE.md) 与 [AGENTS.md](../../AGENTS.md)。

## 赞助

<a href="https://blacksmith.sh"><img src="../../.github/sponsors/blacksmith-powered-wob.png" alt="CI powered by Blacksmith" width="300"></a>
<a href="https://getmac.io"><img alt="Builds Powered by GetMac" src="https://getmac.io/badge.svg"></a>

## 许可证

基于 [Apache-2.0 许可证](../../LICENSE) 开源。

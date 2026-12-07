# Kiln

[English](README.md) | **简体中文**

面向 agent 的无头 3D 建模、渲染与动画工具，基于 [NSGo Game](https://github.com/nsgo-dev/nsgo-game)。

![kiln 渲染的骑自行车的鹈鹕](docs/images/pelican.gif)

agent 用 NSGo Game 的场景文件描述场景，用 NSGo Game 的时间线过场动画（cutscene）及其播放的动画文件描述运动。Kiln 在 CPU 上把它们渲染成 PNG 逐帧图片、GIF 或 MP4，不需要窗口和 GPU，并报告构建出了什么、哪里看起来不对，附带文件、行号和修改建议，让 agent 能在“渲染、查看、修改”的循环里迭代。

## 命令

- `kiln check` 加载场景和过场动画，在 CPU 上摆出每一帧的姿态，并列出所有发现：单位写错、零件悬空或落在视野外、IK 目标够不着、循环首尾接不上。有任何错误时退出码为 1。
- `kiln inspect` 以 JSON 报告构建结果：数量、包围盒、相机、灯光、烘焙光照贴图、相互接触的零件分组、整段动画中的 IK 伸展范围，以及所跟踪对象的世界坐标轨迹。
- `kiln render` 渲染一张静帧，可以摆到动画的任意时间或帧，并支持 FXAA、透明背景或 16 位 PNG 输出、运动模糊、360° 全景、运动路径叠加、诊断着色模式（`lit`、`unlit`、`depth`、`normal`、`id`）以及离线 CPU 路径追踪。
- `kiln frames` 渲染动画的各帧，附带联系表和记录像素哈希的清单，并可选输出 GIF，以及借助 ffmpeg 输出 MP4。
- `kiln bake` 将静态光照贴图和光照探针烘焙到场景旁的 `<scene>.lightmaps.yaml`，`render`、`frames`、`inspect` 和 `check` 会自动加载。
- `kiln export` 将构建好的 3D 场景（及可选时间线过场动画）导出为二进制 glTF 2.0（`.glb`）文件。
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

`check` 和 `inspect` 用时远不到一秒。渲染会用满所有核心，在 12 核上每像素约 8 微秒：960x540 的一帧约 4 秒，480x270 约 1 秒，`-msaa 4` 平滑边缘只多花约 15%，`-ss 2`（2 倍超采样）的耗时是原来的四倍。同一场景、时间和尺寸，在同一架构的每台机器上得到完全相同的像素；`manifest.json` 记录了架构和每一帧的哈希。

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

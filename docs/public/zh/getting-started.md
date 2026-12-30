---
title: 快速开始
description: 安装 kiln 及其智能体技能，渲染鹈鹕示例，在窗口中预览，并通过 MCP 连接智能体。
group: 入门
order: 10
---

Kiln 需要 [`apps/kiln/go.mod`](../../../apps/kiln/go.mod) 中声明的 Go 版本。在克隆仓库后运行：

```sh
cd apps/kiln
go install ./cmd/kiln
```

## 安装智能体技能

Claude Code、Codex 等智能体只从各自的技能目录加载技能，所以 PATH 上有 `kiln` 并不能让它们学会 Kiln 的工作流程。为两者安装技能：

```sh
kiln skill -install claude,codex
```

- 它把技能写成 `~/.claude/skills` 和 `~/.codex/skills` 中名为 `kiln` 的目录；设置了 `$CLAUDE_CONFIG_DIR` 和 `$CODEX_HOME` 时改写到它们下面，并打印写入的文件。
- `agents` 安装到 `~/.agents/skills`，给出路径则安装到该技能目录。
- 升级 Kiln 后重新运行：它整体替换旧副本，使技能始终与 PATH 上二进制的命令一致。不是 Kiln 技能的 `kiln` 目录不会被替换。
- `kiln skill` 打印同一份 `SKILL.md`，不安装。它为每类任务指明一份配方：`kiln skill character` 打印该配方，`kiln skill character/hero.sculpt.yaml > hero.sculpt.yaml` 复制其中一个完成的示例文件作为起点。

## 安装预览窗口

`kiln preview` 在 `kiln-preview` 中显示模型与场景。它是基于 NSGo 的桌面查看器，需要显示器。在同一个克隆中把它安装到 `kiln` 旁边：

```sh
cd apps/preview
go install ./cmd/kiln-preview
```

## 渲染鹈鹕

在 `apps/kiln` 目录下检查示例、读取跟踪的关节，再渲染一张静帧和一个 GIF：

```sh
kiln check   examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop
kiln inspect examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop -track ankle_r,pedal_r_foot -json
kiln render  examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop -frame 7 -size 480x270
kiln frames  examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml -loop -size 480x270 -ss 2 -gif
```

- `check` 和 `inspect` 用时远不到一秒；`check` 有错误时退出码为 1。
- 渲染耗时同时取决于三角形数和像素数，频繁渲染高面数雕刻件前建议先设置 `triangles` 预算。
- 使用 `-device cpu` 时，同一 `GOARCH` 下输出逐位一致，`manifest.json` 会记录架构与每帧哈希。
- 运行 `kiln help` 查看各用途的核心命令，`kiln help -search "<任务>"` 查找适合某个任务的命令（中文英文都可以）；运行 `kiln help <命令>` 查看示例和常用参数，`kiln help <命令> shadows` 查看某个主题的参数，`kiln help <命令> -full` 或[命令参考](cli-reference.md)查看全部参数。[鹈鹕示例](../../../apps/kiln/examples/pelican/README.md)逐步讲解了这个场景。

## 在窗口中查看

想让人查看智能体刚写好的资产时，`kiln preview` 会在 `kiln-preview` 窗口中打开它；若窗口已打开，则切换到该资产并把窗口提到最前。资产文件一有改动，窗口就会重新加载；`-new-window` 则另开一个窗口。

```sh
kiln preview examples/pelican/pelican.scene.yaml -anim examples/pelican/pelican.cutscene.yaml
```

## 通过 MCP 连接智能体

没有 shell 的智能体可把 `kiln mcp` 加进客户端的 MCP 配置：

```json
{
  "mcpServers": {
    "kiln": { "command": "kiln", "args": ["mcp"] }
  }
}
```

- 它提供 `check`、`inspect`、`build`、`render`、`views` 和 `compare`，即编写、查看和比对的循环；其余命令只在 CLI 中提供。
- 每个工具接受文件路径 `path` 或内联 YAML `text`，以 `dir` 作为解析相对路径的工作目录，命令的其他参数放在 `args` 中。`views` 和 `compare` 只接受 `path`，不接受 `text`。
- 每个工具返回该命令的 `-json` 文档；`render`、`views` 和 `compare` 还能返回 PNG 图像，`build` 能返回预览图。
- `kiln skill` 输出的智能体技能以提示词 `kiln-workflow` 和资源 `kiln://skill/SKILL.md` 提供，服务器指令要求智能体在编写模型前先读它；各配方及其示例文件是 `kiln://skill/recipes/` 下的资源。
- 各格式的 `kiln spec` 与 `kiln schema` 以资源 `kiln://spec/<format>` 和 `kiln://schema/<format>` 提供。

## 下一步

阅读[编写场景](authoring.md)来编写自己的场景、雕刻和动画，或阅读[简介](index.md#go-库)了解如何在 Go 中使用 Kiln。

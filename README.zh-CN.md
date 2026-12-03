# Kiln

[English](README.md) | **简体中文**

面向 agent 的无头 3D 建模、渲染与动画工具，基于 [NSGo Game](https://github.com/nsgo-dev/nsgo-game)。

agent 用 NSGo Game 的场景文件描述场景，Kiln 在 CPU 上把它渲染成 PNG 图片或逐帧序列，不需要窗口和 GPU，并报告构建出的内容，让 agent 能在“渲染、查看、修改”的循环里迭代。

## 状态

Kiln 刚起步：仓库结构已经搭好，第一版命令行正在开发中，目前还不能使用。

## 开发

命令行是 `apps/kiln` 下的 Go 模块：

```sh
cd apps/kiln
go vet ./...
go test ./...
```

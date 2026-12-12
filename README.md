<div align="center">

<img src="resources/icon.png" width="128" alt="Cloudy Lite 图标">

# Cloudy Lite

**面向老旧核显与低内存电脑的轻量网易云音乐客户端**

![平台](https://img.shields.io/badge/Windows-10%2B-555)
[![许可证](https://img.shields.io/badge/license-AGPL--3.0-555)](LICENSE)

</div>

Cloudy Lite 是从 [Cloudy](https://github.com/nya-owo/cloudy) 与
[egoist/mygo-cloudmusic](https://github.com/egoist/mygo-cloudmusic) 裁剪出的
Windows 专用分支，用 Go 和 [MyGo](https://github.com/egoist/mygo) 编写。
它面向 Intel HD 4000 ~ UHD 620、4~8 GB 内存的电脑，优先保证操作立即响应、
播放时接近 0 fps、内存占用尽量低。

## 与原版的取舍

Cloudy Lite 刻意删除了所有高负载视觉能力：

- 没有自定义 GPU 着色器、实时模糊、毛玻璃或 Mica/Acrylic 窗口材质
- 没有弹簧、飞行、缩放、旋转封面、主题揭示、液态透镜等重动效
- 没有动态播放页背景、舞台歌词、逐字扫光、音频分析、FFT 或本地 AI 模型
- 没有 Mini 悬浮窗、macOS 灵动岛、歌单拖拽排序或上游自动更新
- 列表封面只做 GPU 解码；只有当前播放封面按需取极小主色
- 播放页是为封面主色生成的双色线性渐变，歌词按行高亮

界面全部为纯色 2D 绘制，浮层使用 `a.pal` 纯色与 1px 细边框。页面、菜单、
弹窗和正在播放均为瞬切，仅保留按钮/列表项的颜色反馈与歌词切行定位。

## 功能

- 网易云账号登录、每日推荐、歌单、专辑、歌手、播客、私人 FM、搜索
- 播放队列、进度/音量、歌词与翻译、桌面歌词
- 下载歌曲（写入标签、封面与歌词）、云盘上传、本地音乐
- 最近播放、听歌记录、评论、一起听、私信
- 托盘、任务栏进度、系统媒体控制、全局快捷键
- 明暗主题、主题色、字体与界面缩放
- `cloudy-dev` 自动化调试通道（`%TEMP%\cloudy-lite-automation.sock`）

## 数据与身份

应用身份、配置目录与用户数据独立为 `Cloudy Lite` / `cloudy-lite`。
不读取、不迁移旧版 Cloudy 的 `settings.json`，也不会向上游
`nya-owo/cloudy` 发起任何更新请求。

## 构建

需要 Go 1.27+ 与 Windows 10/11。

```powershell
go build .
go run .
```

生成安装包：

```powershell
go tool mygo build -platform windows/amd64
```

## 验证

```powershell
go vet ./internal/...
go test ./internal/app -run 'TestLite'
go run ./scripts/testshard
```

`internal/app/perf_test.go` 包含 Lite 零帧预算和静态防回退检查：仓库中一旦
重新出现 `shader.MustCompile`、`BackdropBlur`、`glass.Paint`、`.Blur(` 或
系统半透明窗口材质，测试会失败。

## 协议与致谢

本项目是 [nya-owo/cloudy](https://github.com/nya-owo/cloudy) 的修改版
Lite 分支，并包含来自
[egoist/mygo-cloudmusic](https://github.com/egoist/mygo-cloudmusic) 的代码。
完整对应源码发布在
[aliveyang/cloudy-lite](https://github.com/aliveyang/cloudy-lite)。

按 AGPL-3.0 授权分发，许可证全文见 [LICENSE](LICENSE)，修改说明见
[NOTICE.md](NOTICE.md)。本项目与网易云音乐官方无关，音乐版权归各权利人所有。

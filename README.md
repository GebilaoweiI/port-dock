# Port Dock

Windows 11 桌面上的「应用服务端口」悬浮监测小窗。自动发现本机正在 TCP 监听的应用服务，自动排除系统进程，贴屏幕边缘自动收起，鼠标靠近再滑出——不用打开浏览器，也不用手动录端口。

单个 exe、零运行时依赖、约 3 MB、不联网。

<p>
  <img src="docs/assets/main.png" width="330" alt="Port Dock 主界面（搜索 java）" />
  &nbsp;&nbsp;
  <img src="docs/assets/events.png" width="330" alt="上下线事件" />
</p>
<p>
  <img src="docs/assets/rail.png" width="28" alt="收起后的贴边细条" />
  &nbsp;
  <sub>收起后贴在屏幕边的细条，悬停即滑出</sub>
</p>

## 功能

- **自动发现**：每 2 秒通过 Win32 `GetExtendedTcpTable` 枚举本机 TCP 监听端口，关联进程的端口、PID、进程名、exe 路径、命令行、启动时间/运行时长、内存。无需录入任何端口。
- **自动排除系统进程**：按 exe 路径位于 `%SystemRoot%`、PID 0/4、`NT AUTHORITY\*` 账户、系统内核进程名等规则过滤 `svchost` 等系统监听；`mysqld`、`java`、`node`、`redis` 等应用服务正常显示。
- **贴边悬浮窗**：无边框、置顶；默认贴右侧，可拖到任意屏幕边并自动吸附；鼠标离开 1.5 秒自动收成贴边细条（12×72），悬停或点击滑出（170ms 缓出动画）；支持固定展开。
- **上下线事件**：端口新出现/消失记为上线/下线事件，带时间戳，保存到 `history.jsonl`，重启后仍可查看。
- **搜索与忽略**：按端口、进程名、PID、路径实时过滤；在服务详情里点「忽略此进程」可隐藏微信、Steam 等噪声，设置页可随时恢复。
- **单实例**：重复启动会唤醒已有窗口并退出新进程；关闭按钮退出并保存窗口位置。

## 快速开始

1. 从 Releases 下载 `port-dock-<version>-windows-amd64.zip`（或自行构建，见下）。
2. 解压到任意可写目录，双击 `port-dock.exe`。
3. 窗口会出现在屏幕右侧；鼠标移开后自动收起为贴边细条，悬停又滑出。

> 仅支持 Windows 11 x64。exe 未做代码签名，首次运行如出现 SmartScreen 提示，选择「更多信息 → 仍要运行」。
>
> 图文详细说明见 **[docs/使用手册.md](docs/使用手册.md)**（发行 zip 内同样附带 `使用手册.md` 与 `assets/` 截图）。

## 使用说明

| 操作 | 效果 |
|---|---|
| 悬停贴边细条 / 点击细条 | 滑出面板 |
| 鼠标移开面板 1.5 秒 | 自动收起（固定后不收起） |
| 标题栏图钉按钮 | 固定 / 取消固定展开 |
| 拖动标题栏 | 移动窗口，松手后吸附到最近的屏幕边（上 / 下 / 左 / 右） |
| 点击服务行 | 展开详情：exe 路径、命令行、监听地址、启动时间，以及「忽略此进程」 |
| 搜索框 / 直接键入 | 实时过滤端口、进程、PID；`Esc` 清空并退出，`Enter` 保留过滤词 |
| 服务 / 事件 页签 | 切换服务列表与上下线时间线 |
| 齿轮按钮 | 设置页：查看并恢复已忽略的进程、数据目录、版本 |
| 刷新按钮 / `F5` | 立即重新采集 |
| 右上角 × | 退出并保存窗口位置与设置 |

其它细节：

- 同一进程的 IPv4/IPv6 双栈监听（如 `0.0.0.0:8080` 与 `[::]:8080`）会合并为一行，监听地址在详情里列出。
- 退出后才出现/消失的端口才会产生上下线事件；首次启动只建立基线，不产生事件。
- 忽略某一进程后，它已有的端口不会产生下线事件，新端口也不会产生上线事件。

## 数据文件与配置

所有数据保存在 **exe 同目录**（便携）；如果该目录不可写，则自动回落到 `%LOCALAPPDATA%\port-dock\`。也可以用环境变量 `PORTDOCK_DATA_DIR` 指定数据目录。

| 文件 | 内容 |
|---|---|
| `settings.json` | 忽略名单、固定状态、贴边方向与位置、刷新间隔 |
| `history.jsonl` | 上下线事件历史（每行一条 JSON 事件） |

`settings.json` 字段：

| 字段 | 默认 | 说明 |
|---|---|---|
| `ignored` | `[]` | 忽略名单，进程名（带不带 `.exe` 均可）或 exe 完整路径，大小写不敏感 |
| `pinned` | `false` | 是否固定展开（不自动收起） |
| `side` | `"right"` | 贴边方向：`left` / `right` / `top` / `bottom` |
| `pos` | `0.35` | 沿边位置比例 `0`–`1` |
| `refreshSeconds` | `2` | 采集间隔（1–60 秒） |

## 构建

环境：Windows + Go 1.26+（纯 Go 构建，**不需要 CGO / gcc / Node**）。

```powershell
# 直接编译（资源文件 rsrc_windows_amd64.syso 已随仓库提供：图标 + PerMonitorV2 清单）
go build -trimpath -ldflags "-s -w -H=windowsgui -X main.version=0.1.1" -o dist\port-dock.exe .

# 或一键测试 + 构建 + 打 zip
powershell -ExecutionPolicy Bypass -File scripts\build.ps1 -Version 0.1.1
```

重新生成图标资源（可选，需要 `github.com/akavel/rsrc`）：

```powershell
rsrc -arch amd64 -manifest build\app.manifest -ico build\icon.ico -o rsrc_windows_amd64.syso
```

推送形如 `v0.1.0` 的 tag 会触发 `.github/workflows/release.yml`，在 `windows-latest` 上测试、构建并上传 zip 到 Release。

## 项目结构

```
main.go                 入口：DPI 感知、单实例互斥体、消息循环
app.go                  应用状态、交互、吸附、事件处理
win32.go                Win32 窗口/消息/GDI 文字/双缓冲封装
gdiplus.go              GDI+ 抗锯齿形状（圆角、圆形、渐变）
frame.go                布局与命中区域计算
paint.go                界面绘制
internal/model          公共数据结构
internal/discovery      GetExtendedTcpTable 监听表 + 原生进程信息采集
internal/filter         系统进程判定与忽略匹配
internal/monitor        快照合并、上下线 diff、事件生成
internal/store          settings.json / history.jsonl 持久化
internal/window         贴边几何计算、缓动函数
build/                  图标、清单、资源文件
docs/                   设计文档与 README 截图
```

## 实现说明

- 纯 Go + Win32 原生窗口 + GDI/GDI+ 自绘，无 WebView2、无 CGO、无运行时依赖；空闲内存约 20 MB，冷启动到窗口出现约 0.1 秒。
- 主 goroutine 用 `runtime.LockOSThread` 固定在创建窗口的线程上，消息循环始终在窗口所属线程运行；窗口动画在 UI 线程由定时器逐帧驱动，拖动使用系统窗口拖动，进入拖动前先停掉动画，避免二者互相干扰。
- 进程信息优先用 `PROCESS_QUERY_LIMITED_INFORMATION` 句柄读取；对 SYSTEM/服务账户进程打不开句柄时，用 `NtQuerySystemInformation(SystemProcessInformation)` 取映像名兜底，所以 `svchost` 也能被正确识别并过滤。

## 更新记录

**v0.1.1**
- 修复点击或拖动一段时间后窗口无响应的问题：消息循环线程固定（`LockOSThread`），拖动前取消动画并在拖动期间屏蔽动画定时器。

**v0.1.0**
- 首个版本：自动发现应用服务监听端口、系统进程过滤、贴边收起/悬停展开、拖动吸附、搜索、忽略名单、上下线事件、设置页、单实例。

## 隐私

- 只读取本机 TCP 监听表与相应进程的公开信息（名称、路径、命令行、启动时间、内存）。
- 不发送任何网络请求，不收集、不上传任何数据；不写注册表，不开机自启，不请求管理员权限。
- 数据只落在 exe 同目录（或 `%LOCALAPPDATA%\port-dock\`）的 `settings.json` / `history.jsonl`。

## License

[MIT](LICENSE)

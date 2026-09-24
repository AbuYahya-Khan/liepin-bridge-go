# liepin-bridge-go

猎聘诚猎通执行桥 —— 无依赖单文件 CLI 工具，通过 Chrome DevTools Protocol（CDP）控制已启动的 Edge 浏览器，完成候选人搜索、简历读取、开聊触达等原子动作。

## 设计理念

这是一个"被 AI 调用"的桥。它本身不做判断、不存储数据、不评估候选人——只负责把浏览器操作变成标准 JSON 输出。

```
AI 大脑（豆包/ChatGPT/任何 LLM）
        ↓ 命令行调用
猎聘桥.exe search --json '{"keyword":"Java"}'
        ↓ CDP WebSocket
独立 Edge（调试端口 9333，专用 profile）
        ↓
猎聘诚猎通网页
```

## 特性

- **单文件 10MB**，不需要安装 Python / Node / 任何运行时
- **裸 CDP WebSocket** 直连，不依赖 Selenium / Playwright / DrissionPage
- **标准 CLI 契约**：stdin 无参，stdout 一行 JSON，退出码 0/1/2
- **连接已有浏览器**，不自己启动浏览器，不管理登录态

## 快速开始

### 1. 启动 Edge（调试模式）

```bat
@echo off
start "" "C:\Program Files\Microsoft\Edge\Application\msedge.exe" ^
  --remote-debugging-port=9333 ^
  --user-data-dir="%cd%\data\profiles" ^
  "https://h.liepin.com"
```

首次使用需在浏览器里扫码登录猎聘诚猎通。

### 2. 调用

```powershell
# 探活
.\liepin-bridge.exe ping

# 查看所有能力
.\liepin-bridge.exe capabilities

# 搜索
.\liepin-bridge.exe search --json "{\"keyword\":\"Java\",\"page\":1}"

# 读简历
.\liepin-bridge.exe resume --json "{\"rid\":\"27位res_id\"}"

# 一步开聊（发话术→索要简历→索要微信）
.\liepin-bridge.exe engage --json "{\"rid\":\"xxx\",\"text\":\"你好，看了你的简历...\"}"
```

### 输出格式

```json
{"ok": true, "data": {"state": "ok", "tabs": ["https://h.liepin.com/..."]}}
```

退出码：
- `0` 成功
- `1` 执行失败（JSON 里有 error 字段）
- `2` 需要人工介入（验证码/登录过期）

## 编译

```bash
go build -o liepin-bridge.exe .
```

依赖：
- Go 1.21+
- [gobwas/ws](https://github.com/gobwas/ws) —— WebSocket 客户端（CDP 通信）

## 目录结构

```
main.go       CLI 入口（参数解析 + 能力路由）
browser.go    CDP WebSocket 连接 + tab 管理
guard.go      反封禁节奏（随机等待）
result.go     统一 JSON 输出
ops_search.go 搜索 + 列表提取
ops_resume.go 简历抓取
ops_im.go     开聊 + 索要简历/微信
```

## 能力列表

| 能力 | 参数 | 说明 |
|---|---|---|
| `ping` | 无 | 探活，返回 state 和当前 tab 列表 |
| `capabilities` | 无 | 自描述，列出所有能力 |
| `search` | `keyword` / `page` | 关键词搜索，返回候选人列表 |
| `resume` | `rid` | 打开简历页，抓取全文 |
| `engage` | `rid` / `text` | 幂等一步到位：开聊→发话术→索要简历→索要微信 |
| `run` | `steps` | 顺序执行动作序列 |

## 安全边界

本工具**不做**以下事情：
- 不索要手机号
- 不使用超级聊聊
- 不花猎币下载联系方式
- 不发 JD 图片
- 不自动回复职聊消息
- 不绕过验证码

遇到验证码或登录过期，退出码返回 2，交给人工处理。

## License

[MIT](LICENSE)

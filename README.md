# liepin-bridge-go

猎聘「诚猎通」执行桥（Go 版）。通过独立 Edge 的远程调试端口（CDP）驱动猎聘后台，
完成**搜索、读简历、开聊、索要简历/微信、回传简历收集**等动作。

- **裸 CDP，零浏览器驱动**：不依赖 chromedp / rod / playwright，全部 CDP 报文在
  [`github.com/gobwas/ws`](https://github.com/gobwas/ws) 之上手写。
- **单文件、零运行时**：编译产物约 11 MB 的单个 `.exe`，目标机器无需安装 Go、Python 或任何运行环境。
- **安全优先**：发送/索要前后按会话真实 `cid` 硬比对，不是目标人立即整批停止，杜绝发错窗口；
  不索要手机号，不操作平台付费权益相关功能。

> 本工具只负责「执行浏览器动作」，不做候选人评估与话术编排；调用方（数据中台 / 脚本）决定做什么。

## 重要声明（使用前请阅读）

1. **非官方项目**：本项目为个人开源工具，与猎聘及其关联公司无任何隶属、合作、授权或背书关系；「猎聘」「诚猎通」等名称与商标归其权利人所有。
2. **合法合规使用**：使用者应遵守平台用户协议及所在地法律法规，包括《个人信息保护法》《数据安全法》《网络安全法》等。简历与聊天记录包含候选人个人信息，仅可在具有合法依据的招聘场景中使用，不得出售、非法向他人提供或超范围留存。
3. **禁止滥用**：不得用于批量爬取、骚扰候选人、发送垃圾信息或规避平台规则。本工具不提供验证码破解、接口伪造或风控绕过能力；遇到登录失效或验证码时以退出码 2 提示人工处理并停止自动操作。
4. **风险自负**：自动化操作可能导致账号被平台限制或封禁，使用者应自行评估并控制使用频率。

## 安全与隐私提示

- 请使用**专用 Edge profile**（默认 `data/profiles/liepin-profile`），不要在该窗口登录其他个人账号或浏览无关网站。
- CDP 调试端口默认仅监听 `127.0.0.1:9333`，不要将该端口映射到局域网或公网；同机其他程序可连接该端口控制已登录会话，请在可信环境运行。
- 下载的简历 PDF、失败截图（`data/logs/*.png`）与状态文件均位于 `data/`，已被 `.gitignore` 忽略。这些文件包含候选人个人信息，**请勿提交到仓库**；在 Issue 中附截图前请打码。
- `data/local.settings.json` 仅用于本地配置覆盖，请勿提交包含个人路径或端口配置的文件。

---

## 工作原理

1. 用专用 Edge profile 启动浏览器并开放远程调试端口（默认 `9333`），长期登录猎聘诚猎通。
2. 桥通过 `http://127.0.0.1:9333/json` 系列 HTTP 接口管理标签页。
3. 对需要操作的标签页建立 WebSocket（CDP）连接，用 `Runtime.evaluate` 执行注入 JS、
   `Network` 域拦截接口、`Page` 域处理下载与截图。

后台读循环按命令 id 回收结果、支持并发命令与事件订阅（网络响应 / 下载事件）。

---

## 快速开始

```powershell
# 1) 启动带调试端口的独立 Edge（仅监听 127.0.0.1）
.\liepin-bridge.exe --launch-edge

# 2) 探活；退出码 2 表示需要登录 / 过验证码（交人工，勿硬闯）
.\liepin-bridge.exe ping

# 3) 查看全部能力与参数（自描述）
.\liepin-bridge.exe capabilities
```

调用某个能力（参数用 `--json` 内联或 `--json-file` 从文件读）：

```powershell
.\liepin-bridge.exe search --json '{"keyword":"Java","page":1}'
.\liepin-bridge.exe resume --json '{"rid":"xxxxxxxx"}'
.\liepin-bridge.exe engage --json-file params.json
```

stdout 恒为**唯一一行 JSON**（包括 `--launch-edge`）：

```json
{"ok":true,"data":{ ... }}
{"ok":false,"error":"错误说明","data":{"kind":"login"}}
```

| 退出码 | 含义 |
| --- | --- |
| `0` | 成功 |
| `1` | 失败（参数错误 / 页面结构变化 / **身份不符** 等） |
| `2` | 需人工处理（登录态丢失、验证码、页面被清空） |

---

## 能力一览（14 个）

| 能力 | 说明 | 主要参数 |
| --- | --- | --- |
| `ping` | 探活，返回 `state/url/tabs` | — |
| `capabilities` | 列出全部能力（自描述） | — |
| `controls` | 只读列出搜索页全部筛选控件与元素 id（默认先展开更多条件） | `expand` |
| `search` | 关键词 + 公司 + 完整筛选搜索，返回候选人列表 | `keyword/company/filters/page` |
| `resume` | 读取并抓取一份简历（含现居/期望城市） | `rid` |
| `resume_attach` | 下载简历详情页**附件 PDF**（默认存 `returned`） | `rid/dl_dir` |
| `chat_open` | 对候选人开聊（单简历标签，写当前目标） | `rid` |
| `chat_send` | 在当前聊天发送文本（默认按当前目标 cid 强校验，不符拒发） | `text/expected` |
| `ask` | 点平台按钮索要简历 / 微信（默认按当前目标 cid 强校验） | `which/expected` |
| `chat_close` | 关闭当前简历标签并清除当前目标（独立 IM 页保留） | `rid` |
| `discard` | 彻底收尾：关闭简历与独立聊天页标签、丢弃草稿，不发送消息 | — |
| `engage` | 幂等一步到位：确保会话 → 激活 → 发话术 → 索要简历 → 索要微信 | `rid/text` |
| `collect_returned` | 收集职聊**回传简历 PDF**（`name` 缺省扫描全部会话） | `name` |
| `run` | 在一次连接内顺序执行动作序列 | `steps/on_error` |

### 搜索筛选（`search` 的 `filters`）

支持：活跃度、隐藏已查看/已沟通、目前/期望城市、工作年限（标签或自定义数值区间）、
学历（含统招）、院校、语言、年龄、性别、跳槽频率、期望/目前年薪区间、当前/期望行业、
毕业院校、专业、当前/期望职位（自动补全）、求职状态、简历语言。
未传的条件不设置；无法命中的条件会列入返回的 `filters_failed`，不静默吞掉。

翻页顺序为**先翻到目标页再提取**，避免第 2 页起取到上一页数据。

---

## 身份硬校验（防发错人）

IM 单页承载多个会话，仅凭称呼前缀点选存在发错窗口的风险。本桥在发送/索要前后执行：

1. 读取聊天头部元素，向上回溯取 `data-tlg-scm`，正则解析出真实 `cid`；
2. 将 `cid` 与目标 `rid` 硬比对：无会话 / 读不到 `cid` / `cid ≠ rid` 一律判定为身份不符，
   **整批立即停止**，不发送任何内容；
3. 简历页**内嵌聊天窗**没有独立 IM 头部，其标签 URL 天然只含该候选人 `rid`，按 URL 隐式确认。

当前开聊目标持久化在 `data/state/current_chat.json`；跨进程的 `chat_send` / `ask`
默认用该身份校验，也可用 `expected` 显式指定，两者皆无则拒绝发送。

---

## 顺序执行（`run`）

在**一次连接内**顺序执行多个动作，标签页与登录态在步骤间保持，避免跨进程丢 tab：

```json
{
  "on_error": "stop",
  "steps": [
    {"cap": "search", "params": {"keyword": "Java"}},
    {"cap": "resume", "params": {"rid": "xxxxxxxx"}},
    {"cap": "engage", "params": {"rid": "xxxxxxxx", "text": "您好……"}}
  ]
}
```

`on_error` 取 `stop`（默认，出错即停）或 `continue`（跳过继续）。
登录失效 / 验证码（退出码 2）无论何种策略都会立即终止。`run` 不可嵌套。

---

## 配置与目录

默认值已内置，可用 `data/local.settings.json` 覆盖出现的字段，未出现的保留默认。

```
<exe 所在目录>/
├─ data/
│  ├─ local.settings.json      # 本地覆盖（可选）
│  ├─ state/current_chat.json  # 当前开聊目标
│  ├─ logs/                    # 失败截图 PNG
│  ├─ profiles/liepin-profile/ # 独立 Edge profile
│  └─ resumes/returned/        # 下载的简历 PDF
└─ liepin-bridge.exe
```

常用配置项：`browser.browser_path`（Edge 路径，找不到时自动探测）、`browser.debug_port`（默认 `9333`）、
`browser.profile_dir`、`browser.home_url`、`guard.*_wait`（各阶段随机等待区间，秒）、
`paths.data_dir`、`paths.resume_dir`。

各阶段等待均为随机区间，用于控制请求频率、贴近正常人工操作节奏；工具不提供绕过登录校验或验证码的能力。

---

## 从源码构建

需要 Go 1.22+（仅一个直接依赖 `gobwas/ws`）：

```powershell
$env:GOPROXY="https://goproxy.cn,direct"   # 国内网络建议
go mod tidy
go vet ./...
go test ./...
go build -o liepin-bridge.exe .
```

仓库已配置 GitHub Actions（`.github/workflows/ci.yml`），会在提交和 PR 时执行 `go vet`、`go test` 与构建检查。

---

## 与早期版本的关系

本仓库是早期 Python（DrissionPage）实现的 Go 重写与分发版本，能力对齐：
身份硬校验、完整筛选、公司定向、附件/回传简历下载、分步开聊、`run`、失败截图与状态文件。
区别在于 Go 版用裸 CDP 取代浏览器自动化库，产物单文件、零运行时，便于分发。

---

## 许可证

[MIT](LICENSE) © 2026 阿布叶海亚 (AbuYahya-Khan)

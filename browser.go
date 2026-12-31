package main

// browser.go：通过 Edge 调试端口的 HTTP 接口做 tab 管理，并在需要时建立 CDP 连接。

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// cdpTab /json 接口返回的目标信息。
type cdpTab struct {
	ID                   string `json:"id"`
	Type                 string `json:"type"`
	URL                  string `json:"url"`
	Title                string `json:"title"`
	WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
}

// Browser 调试端口句柄。
type Browser struct {
	port int
}

func connectBrowser(port int) *Browser {
	cl := &http.Client{Timeout: 3 * time.Second}
	resp, err := cl.Get(fmt.Sprintf("http://127.0.0.1:%d/json/version", port))
	if err != nil {
		needHuman("login", fmt.Sprintf("连不上 Edge 调试端口 %d：请先运行 liepin-bridge --launch-edge 启动浏览器", port))
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	return &Browser{port: port}
}

func (b *Browser) listTabs() []cdpTab {
	cl := &http.Client{Timeout: 5 * time.Second}
	resp, err := cl.Get(fmt.Sprintf("http://127.0.0.1:%d/json", b.port))
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var tabs []cdpTab
	json.Unmarshal(body, &tabs)
	var out []cdpTab
	for _, t := range tabs {
		if t.Type == "page" &&
			!strings.HasPrefix(t.URL, "devtools://") &&
			!strings.HasPrefix(t.URL, "edge://") {
			out = append(out, t)
		}
	}
	return out
}

func (b *Browser) findTab(urlPart string) *cdpTab {
	tabs := b.listTabs()
	for i := range tabs {
		if strings.Contains(tabs[i].URL, urlPart) {
			return &tabs[i]
		}
	}
	return nil
}

// attachFound 找到并连接包含 urlPart 的标签；找不到返回 nil。
func (b *Browser) attachFound(urlPart string) *Tab {
	if t := b.findTab(urlPart); t != nil {
		return dialTab(*t)
	}
	return nil
}

func (b *Browser) createOnce(method, targetURL string) {
	endpoint := fmt.Sprintf("http://127.0.0.1:%d/json/new?%s", b.port, targetURL)
	req, _ := http.NewRequest(method, endpoint, nil)
	cl := &http.Client{Timeout: 6 * time.Second}
	if resp, err := cl.Do(req); err == nil {
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}
}

func (b *Browser) pollTab(key string, within time.Duration) *cdpTab {
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		if t := b.findTab(key); t != nil {
			return t
		}
		time.Sleep(500 * time.Millisecond)
	}
	return nil
}

func (b *Browser) ready(t *cdpTab) *Tab {
	tab := dialTab(*t)
	tab.WaitFor(`return document.readyState==="complete" && !!document.body;`, 15*time.Second)
	return tab
}

// openTab 打开 targetURL；key 为该页稳定的 URL 子串（如 rid / "search/getConditionItem"）。
// 已存在则复用；GET 不生效时回退 PUT；最终兜底连接最后一个标签。
func (b *Browser) openTab(targetURL, key string) *Tab {
	if key == "" {
		key = targetURL
	}
	if t := b.findTab(key); t != nil {
		return b.ready(t)
	}
	b.createOnce("GET", targetURL)
	if t := b.pollTab(key, 8*time.Second); t != nil {
		return b.ready(t)
	}
	b.createOnce("PUT", targetURL)
	if t := b.pollTab(key, 8*time.Second); t != nil {
		return b.ready(t)
	}
	emit(false, nil, "无法打开标签: "+targetURL, 1)
	return nil
}

// closeTab 关闭指定 id 的标签。
func (b *Browser) closeTab(id string) {
	cl := &http.Client{Timeout: 5 * time.Second}
	resp, err := cl.Get(fmt.Sprintf("http://127.0.0.1:%d/json/close/%s", b.port, id))
	if err == nil {
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}
}

// ---------------- 状态判定

func checkState(u string) string {
	if strings.Contains(u, "safe.liepin.com") {
		return "captcha"
	}
	if strings.Contains(u, "login") {
		return "login"
	}
	if u == "" || u == "about:blank" {
		return "blank"
	}
	return "ok"
}

// requireState 校验标签当前状态，异常即按退出码 2 处理。
func requireState(t *Tab) {
	st := checkState(t.Url())
	switch st {
	case "captcha":
		needHuman("captcha", "跳到验证码页，需手动验证")
	case "login":
		needHuman("login", "登录态丢失，需重新登录")
	case "blank":
		needHuman("blank", "页面被清空，需重新导航")
	}
}

// ---------------- 出错截图

// screenshot 仅对猎聘页截图并写入 data/logs；找不到猎聘页或截图失败时返回空串。
func (b *Browser) screenshot(l *Layout, name string) string {
	var pick *cdpTab
	for _, t := range b.listTabs() {
		if strings.Contains(t.URL, "liepin.com") {
			tc := t
			pick = &tc
			break
		}
	}
	if pick == nil {
		return ""
	}
	tab := dialTab(*pick)
	fn := filepath.Join(l.Data("logs"), fmt.Sprintf("%s_%d.png", name, time.Now().Unix()))
	if err := tab.Screenshot(fn); err != nil {
		return ""
	}
	return fn
}

// ---------------- 启动 Edge

func edgePath() string {
	for _, p := range []string{
		`C:\Program Files\Microsoft\Edge\Application\msedge.exe`,
		`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
	} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return "msedge"
}

// browserExecutable 优先使用配置中存在的浏览器路径，否则回退到自动探测。
func browserExecutable(c *Cfg) string {
	if p := c.Browser.BrowserPath; p != "" {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return edgePath()
}

// launchEdge 按配置启动专用 Edge（仅监听 127.0.0.1 调试端口）并输出一行 JSON。
func launchEdge(c *Cfg, l *Layout) {
	port := c.Browser.DebugPort
	if port <= 0 {
		port = 9333
	}
	profileDir, err := filepath.Abs(l.Data(c.Browser.ProfileDir))
	if err != nil {
		emit(false, nil, "解析 Edge profile 目录失败: "+err.Error(), 1)
	}
	home := c.Browser.HomeURL
	if home == "" {
		home = "https://h.liepin.com"
	}
	browser := browserExecutable(c)
	cmd := exec.Command(browser,
		fmt.Sprintf("--remote-debugging-port=%d", port),
		"--remote-debugging-address=127.0.0.1",
		"--user-data-dir="+profileDir,
		"--no-first-run",
		"--no-default-browser-check",
		home)
	if err := cmd.Start(); err != nil {
		emit(false, nil, "启动 Edge 失败: "+err.Error(), 1)
	}
	_ = cmd.Process.Release()
	emit(true, map[string]interface{}{
		"launched":    true,
		"port":        port,
		"profile_dir": profileDir,
		"browser":     browser,
	}, "", 0)
}

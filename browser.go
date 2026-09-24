package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gobwas/ws"
	"github.com/gobwas/ws/wsutil"
)

const debugPort = 9333

type cdpTab struct {
	ID                   string `json:"id"`
	Type                 string `json:"type"`
	URL                  string `json:"url"`
	Title                string `json:"title"`
	WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
}

type Browser struct {
	mu sync.Mutex
}

type Tab struct {
	id   string
	ws   wsnetConn
	mu   sync.Mutex
	next int64
}

type wsnetConn struct {
	conn interface {
		io.ReadWriteCloser
		SetReadDeadline(t time.Time) error
	}
}

func connectBrowser() *Browser {
	// 简单探活
	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/json/version", debugPort))
	if err != nil {
		needHuman("login", "连不上 Edge 调试端口 9333：请先运行 启动浏览器.bat")
	}
	resp.Body.Close()
	return &Browser{}
}

func (b *Browser) listTabs() []cdpTab {
	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/json", debugPort))
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var tabs []cdpTab
	json.Unmarshal(body, &tabs)
	var out []cdpTab
	for _, t := range tabs {
		if t.Type == "page" && !strings.HasPrefix(t.URL, "devtools://") {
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

func (b *Browser) attachTab(t cdpTab) *Tab {
	conn, _, _, err := ws.Dial(context.Background(), t.WebSocketDebuggerURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[ws dial error] %s: %v\n", t.WebSocketDebuggerURL, err)
		emit(false, nil, "WebSocket 连接失败: "+err.Error(), 1)
	}
	return &Tab{id: t.ID, ws: wsnetConn{conn: conn}}
}

func (b *Browser) openTab(url string) *Tab {
	http.Get(fmt.Sprintf("http://127.0.0.1:%d/json/new?%s", debugPort, url))
	time.Sleep(4 * time.Second)
	for _, t := range b.listTabs() {
		if strings.Contains(t.URL, url[:25]) {
			return b.attachTab(t)
		}
	}
	tabs := b.listTabs()
	if n := len(tabs); n > 0 {
		return b.attachTab(tabs[n-1])
	}
	return nil
}

func (b *Browser) closeTab(id string) {
	http.Get(fmt.Sprintf("http://127.0.0.1:%d/json/close/%s", debugPort, id))
}

// cdpRequest / cdpResponse
type cdpReq struct {
	ID     int64       `json:"id"`
	Method string      `json:"method"`
	Params interface{} `json:"params,omitempty"`
}

type cdpResp struct {
	ID     int64           `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (t *Tab) call(method string, params interface{}) json.RawMessage {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.next++
	id := t.next
	req := cdpReq{ID: id, Method: method, Params: params}
	b, _ := json.Marshal(req)
	if err := wsutil.WriteClientText(t.ws.conn, b); err != nil {
		return json.RawMessage("null")
	}
	// 读响应（带超时）
	deadline := time.Now().Add(15 * time.Second)
	t.ws.conn.SetReadDeadline(deadline)
	for {
		msg, err := wsutil.ReadClientText(t.ws.conn)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[cdp read error] %v\n", err)
			return json.RawMessage("null")
		}
		var resp cdpResp
		if json.Unmarshal(msg, &resp) != nil {
			continue
		}
		if resp.ID == id {
			if resp.Error != nil {
				return json.RawMessage("null")
			}
			return resp.Result
		}
	}
}

func (t *Tab) eval(js string) json.RawMessage {
	fullJS := "(function(){" + js + "})();"
	params := map[string]interface{}{
		"expression":    fullJS,
		"returnByValue": true,
	}
	res := t.call("Runtime.evaluate", params)
	// CDP 返回: {"result":{"result":{"type":"...","value":...}}}
	var wrapped struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
	}
	json.Unmarshal(res, &wrapped)
	if wrapped.Result.Value != nil {
		return wrapped.Result.Value
	}
	return json.RawMessage("null")
}

func (t *Tab) evalStr(js string) string {
	raw := t.eval(js)
	var s string
	json.Unmarshal(raw, &s)
	return s
}

func (t *Tab) evalBool(js string) bool {
	raw := t.eval(js)
	var b bool
	json.Unmarshal(raw, &b)
	return b
}

func (t *Tab) tabID() string { return t.id }

func (t *Tab) url() string {
	raw := t.eval(`return location.href;`)
	var u string
	json.Unmarshal(raw, &u)
	return u
}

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

func requireState(t *Tab) {
	u := t.url()
	st := checkState(u)
	switch st {
	case "captcha":
		needHuman("captcha", "跳到验证码页，需手动验证")
	case "login":
		needHuman("login", "登录态丢失，需重新登录")
	case "blank":
		needHuman("blank", "页面被清空，需重新导航")
	}
}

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

func launchEdge() {
	profileDir := filepath.Join(".", "data", "profiles", "liepin-profile")
	os.MkdirAll(profileDir, 0755)
	cmd := exec.Command(edgePath(),
		"--remote-debugging-port=9333",
		"--user-data-dir="+profileDir,
		"--no-first-run",
		"--no-default-browser-check",
		"https://h.liepin.com")
	cmd.Start()
	fmt.Println("Edge started on port 9333")
}

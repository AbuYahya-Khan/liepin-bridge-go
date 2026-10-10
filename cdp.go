package main

// cdp.go：裸 CDP 客户端。在 gobwas/ws 之上实现：
//   - 后台读循环，按 id 回收命令结果，支持并发命令；
//   - 事件订阅（含 "*" 通配）；
//   - Runtime.evaluate 封装（Eval / Str / Bool / Obj / WaitFor）；
//   - 网络监听、下载行为、截图等高层原语。

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/gobwas/ws"
	"github.com/gobwas/ws/wsutil"
)

// ---------------- CDP 协议结构

type cdpReq struct {
	ID     int64       `json:"id"`
	Method string      `json:"method"`
	Params interface{} `json:"params,omitempty"`
}

type cdpErr struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *cdpErr) Error() string { return e.Message }

type cdpEvent struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type cdpResult struct {
	result json.RawMessage
	err    *cdpErr
}

// ErrCDPClosed 表示连接已关闭。
var ErrCDPClosed = errors.New("cdp connection closed")

// ---------------- Tab：单页面目标连接

// Tab 表示一个页面目标的 CDP 连接，支持并发请求与事件订阅。
type Tab struct {
	id   string
	conn net.Conn

	wmu sync.Mutex // 串行化写

	mu      sync.Mutex
	next    int64
	pending map[int64]chan cdpResult

	evMu sync.Mutex
	subs map[string][]chan cdpEvent

	closeOnce sync.Once
	dead      chan struct{}
}

func newTab(id string, conn net.Conn) *Tab {
	t := &Tab{
		id:      id,
		conn:    conn,
		pending: map[int64]chan cdpResult{},
		subs:    map[string][]chan cdpEvent{},
		dead:    make(chan struct{}),
	}
	go t.readLoop()
	return t
}

// ID 返回目标 id。
func (t *Tab) ID() string { return t.id }

func (t *Tab) readLoop() {
	for {
		payload, _, err := wsutil.ReadServerData(t.conn)
		if err != nil {
			t.failAll(err)
			return
		}
		var head struct {
			ID     int64           `json:"id"`
			Method string          `json:"method"`
			Result json.RawMessage `json:"result"`
			Error  *cdpErr         `json:"error"`
		}
		if json.Unmarshal(payload, &head) != nil {
			continue
		}
		if head.ID != 0 {
			t.mu.Lock()
			ch := t.pending[head.ID]
			delete(t.pending, head.ID)
			t.mu.Unlock()
			if ch != nil {
				select {
				case ch <- cdpResult{result: head.Result, err: head.Error}:
				default:
				}
			}
			continue
		}
		if head.Method != "" {
			var full struct {
				Params json.RawMessage `json:"params"`
			}
			json.Unmarshal(payload, &full)
			t.dispatch(cdpEvent{Method: head.Method, Params: full.Params})
		}
	}
}

func (t *Tab) dispatch(ev cdpEvent) {
	t.evMu.Lock()
	var chans []chan cdpEvent
	chans = append(chans, t.subs[ev.Method]...)
	chans = append(chans, t.subs["*"]...)
	t.evMu.Unlock()
	for _, c := range chans {
		select {
		case c <- ev:
		default:
		}
	}
}

func (t *Tab) failAll(err error) {
	t.closeOnce.Do(func() { close(t.dead) })
	t.mu.Lock()
	chs := t.pending
	t.pending = map[int64]chan cdpResult{}
	t.mu.Unlock()
	for _, ch := range chs {
		select {
		case ch <- cdpResult{err: &cdpErr{Code: -1, Message: "连接断开: " + err.Error()}}:
		default:
		}
	}
}

// Close 主动关闭连接。
func (t *Tab) Close() error {
	t.closeOnce.Do(func() { close(t.dead) })
	return t.conn.Close()
}

// Subscribe 订阅事件；method="*" 订阅全部事件。返回退订函数。
func (t *Tab) Subscribe(method string, buf int) (<-chan cdpEvent, func()) {
	ch := make(chan cdpEvent, buf)
	t.evMu.Lock()
	t.subs[method] = append(t.subs[method], ch)
	t.evMu.Unlock()
	unsub := func() {
		t.evMu.Lock()
		list := t.subs[method]
		out := list[:0]
		for _, c := range list {
			if c != ch {
				out = append(out, c)
			}
		}
		if len(out) == 0 {
			delete(t.subs, method)
		} else {
			t.subs[method] = out
		}
		t.evMu.Unlock()
	}
	return ch, unsub
}

// Call 发送一次 CDP 命令并返回 result 原始 JSON。
func (t *Tab) Call(method string, params interface{}) (json.RawMessage, error) {
	t.mu.Lock()
	t.next++
	id := t.next
	ch := make(chan cdpResult, 1)
	t.pending[id] = ch
	t.mu.Unlock()

	b, _ := json.Marshal(cdpReq{ID: id, Method: method, Params: params})
	t.wmu.Lock()
	werr := wsutil.WriteClientText(t.conn, b)
	t.wmu.Unlock()
	if werr != nil {
		t.mu.Lock()
		delete(t.pending, id)
		t.mu.Unlock()
		return nil, fmt.Errorf("cdp write %s: %w", method, werr)
	}

	select {
	case r := <-ch:
		if r.err != nil {
			return nil, fmt.Errorf("%s: %s", method, r.err.Message)
		}
		if r.result == nil {
			return json.RawMessage("{}"), nil
		}
		return r.result, nil
	case <-time.After(25 * time.Second):
		t.mu.Lock()
		delete(t.pending, id)
		t.mu.Unlock()
		return nil, fmt.Errorf("cdp timeout: %s", method)
	case <-t.dead:
		return nil, ErrCDPClosed
	}
}

// ---------------- Runtime.evaluate 封装

// Eval 执行 JS 函数体（内部用 return 返回值），取回结果原始 JSON。
// 返回 undefined / 无值时为 "null"。
func (t *Tab) Eval(js string) (json.RawMessage, error) {
	res, err := t.Call("Runtime.evaluate", map[string]interface{}{
		"expression":    "(function(){\n" + js + "\n})();",
		"returnByValue": true,
		"awaitPromise":  true,
		"userGesture":   true,
	})
	if err != nil {
		return json.RawMessage("null"), err
	}
	var w struct {
		Result struct {
			Type    string          `json:"type"`
			Subtype string          `json:"subtype"`
			Value   json.RawMessage `json:"value"`
		} `json:"result"`
		ExceptionDetails json.RawMessage `json:"exceptionDetails"`
	}
	if err := json.Unmarshal(res, &w); err != nil {
		return json.RawMessage("null"), err
	}
	if len(w.ExceptionDetails) > 0 {
		return json.RawMessage("null"), fmt.Errorf("js exception: %s", jsErrorText(w.ExceptionDetails))
	}
	if w.Result.Value != nil {
		return w.Result.Value, nil
	}
	return json.RawMessage("null"), nil
}

// Str 执行 JS 并取字符串；出错即按失败退出。
func (t *Tab) Str(js string) string {
	raw, err := t.Eval(js)
	if err != nil {
		emit(false, nil, err.Error(), 1)
	}
	var s string
	json.Unmarshal(raw, &s)
	return s
}

// Bool 执行 JS 并取布尔；出错即按失败退出。
func (t *Tab) Bool(js string) bool {
	raw, err := t.Eval(js)
	if err != nil {
		emit(false, nil, err.Error(), 1)
	}
	var b bool
	json.Unmarshal(raw, &b)
	return b
}

// Obj 执行 JS 并取对象到 map；出错即按失败退出。
func (t *Tab) Obj(js string) map[string]interface{} {
	raw, err := t.Eval(js)
	if err != nil {
		emit(false, nil, err.Error(), 1)
	}
	m := map[string]interface{}{}
	json.Unmarshal(raw, &m)
	return m
}

// WaitFor 轮询 JS 函数体直到返回 true 或超时。
func (t *Tab) WaitFor(js string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		raw, err := t.Eval(js)
		if err == nil {
			var v bool
			json.Unmarshal(raw, &v)
			if v {
				return true
			}
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(600 * time.Millisecond)
	}
}

// Url 返回当前 location.href。
func (t *Tab) Url() string {
	return t.Str(`return location.href || "";`)
}

// ---------------- 网络监听

// EnableNetwork 开启 Network 域（用于拦截 XHR / 取响应体）。
func (t *Tab) EnableNetwork() error {
	_, err := t.Call("Network.enable", nil)
	return err
}

// ResponseBody 取指定 requestId 的响应体。
func (t *Tab) ResponseBody(requestID string) (json.RawMessage, error) {
	return t.Call("Network.getResponseBody", map[string]interface{}{"requestId": requestID})
}

// ---------------- 下载

// SetDownloadPath 设置该标签的下载目录并开启下载事件。
func (t *Tab) SetDownloadPath(abs string) error {
	_, err := t.Call("Page.setDownloadBehavior", map[string]interface{}{
		"behavior":      "allow",
		"downloadPath":  filepath.ToSlash(abs),
		"eventsEnabled": true,
	})
	return err
}

// ---------------- 截图

// Screenshot 截图并写入 absPath（PNG）。
func (t *Tab) Screenshot(absPath string) error {
	res, err := t.Call("Page.captureScreenshot", map[string]interface{}{
		"format": "png",
	})
	if err != nil {
		return err
	}
	var d struct {
		Data string `json:"data"`
	}
	if err := json.Unmarshal(res, &d); err != nil {
		return err
	}
	b, err := base64.StdEncoding.DecodeString(d.Data)
	if err != nil {
		return err
	}
	return os.WriteFile(absPath, b, 0644)
}

// ---------------- 拨号

// dialTab 连接指定目标的 WebSocket，返回 Tab。
func dialTab(t cdpTab) *Tab {
	conn, _, _, err := ws.Dial(context.Background(), t.WebSocketDebuggerURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[ws dial error] %s: %v\n", t.WebSocketDebuggerURL, err)
		emit(false, nil, "WebSocket 连接失败: "+err.Error(), 1)
	}
	return newTab(t.ID, conn)
}

func jsErrorText(raw json.RawMessage) string {
	var ed struct {
		Text string `json:"text"`
		Exc  struct {
			Description string `json:"description"`
		} `json:"exception"`
	}
	if json.Unmarshal(raw, &ed) != nil {
		return "脚本执行异常"
	}
	if ed.Exc.Description != "" {
		return ed.Exc.Description
	}
	if ed.Text != "" {
		return ed.Text
	}
	return "脚本执行异常"
}

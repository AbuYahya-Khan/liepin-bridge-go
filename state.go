package main

// state.go：当前开聊目标状态（对应 Python 的 data/state/current_chat.json）。
// 用于跨进程记住当前正在触达的候选人，发送/索要必须能对上该身份。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// CurrentChat 当前开聊目标。
type CurrentChat struct {
	Rid      string `json:"rid"`
	Prefix   string `json:"prefix"`
	OpenedAt string `json:"opened_at"`
}

func statePath(l *Layout) string {
	return filepath.Join(l.Data("state"), "current_chat.json")
}

func saveCurrent(l *Layout, rid, prefix string) {
	c := CurrentChat{
		Rid:      rid,
		Prefix:   prefix,
		OpenedAt: time.Now().Format("2006-01-02 15:04:05"),
	}
	b, _ := json.Marshal(c)
	os.WriteFile(statePath(l), b, 0644)
}

func loadCurrent(l *Layout) *CurrentChat {
	b, err := os.ReadFile(statePath(l))
	if err != nil {
		return nil
	}
	c := &CurrentChat{}
	if json.Unmarshal(b, c) != nil {
		return nil
	}
	return c
}

func clearCurrent(l *Layout) {
	os.Remove(statePath(l))
}

// expectedIdentity 返回发送/索要必须使用的身份：
// 显式 expected 优先，否则用当前开聊目标；两者都没有即拒绝（禁止无身份校验发送）。
func expectedIdentity(l *Layout, p map[string]interface{}) map[string]string {
	if ex, ok := p["expected"].(map[string]interface{}); ok {
		rid, _ := ex["rid"].(string)
		name, _ := ex["name"].(string)
		tk, _ := ex["title_key"].(string)
		if rid != "" || name != "" {
			return map[string]string{"rid": rid, "name": name, "title_key": tk}
		}
	}
	if cur := loadCurrent(l); cur != nil && cur.Rid != "" {
		return map[string]string{"rid": cur.Rid, "name": cur.Prefix}
	}
	emit(false, nil, "没有已开聊目标，请先 chat_open；禁止无身份校验发送", 1)
	return nil
}

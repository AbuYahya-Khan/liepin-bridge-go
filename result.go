package main

// result.go：统一输出契约。stdout 唯一一行 JSON；退出码 0 成功 / 1 失败 / 2 需人工。

import (
	"encoding/json"
	"os"
)

// Result 与 Python 版契约一致。
type Result struct {
	OK    bool        `json:"ok"`
	Data  interface{} `json:"data,omitempty"`
	Error string      `json:"error,omitempty"`
}

// NeedHumanKind 退出码 2 的数据体。
type NeedHumanKind struct {
	Kind string `json:"kind"`
}

func emit(ok bool, data interface{}, errMsg string, code int) {
	b, _ := json.Marshal(Result{OK: ok, Data: data, Error: errMsg})
	os.Stdout.Write(b)
	os.Stdout.Write([]byte("\n"))
	os.Exit(code)
}

func needHuman(kind, msg string) {
	emit(false, NeedHumanKind{Kind: kind}, msg, 2)
}

// jsLit 把 Go 值编码为可直接嵌入 JS 的字面量（JSON 是 JS 的子集）。
func jsLit(v interface{}) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "null"
	}
	return string(b)
}

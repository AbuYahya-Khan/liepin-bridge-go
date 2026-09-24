package main

import (
	"encoding/json"
	"fmt"
	"os"
)

// Result 与 Python 版契约一致：stdout 唯一一行 JSON。
type Result struct {
	OK    bool        `json:"ok"`
	Data  interface{} `json:"data,omitempty"`
	Error string      `json:"error,omitempty"`
}

// NeedHumanKind 对应退出码 2（验证码/登录/人工接管）。
type NeedHumanKind struct {
	Kind string `json:"kind"`
}

// emit 输出一行 JSON 并按 code 退出：0 成功 / 1 失败 / 2 需人工。
func emit(ok bool, data interface{}, errMsg string, code int) {
	r := Result{OK: ok, Data: data, Error: errMsg}
	b, _ := json.Marshal(r)
	os.Stdout.Write(b)
	os.Stdout.Write([]byte("\n"))
	os.Exit(code)
}

func fatal(err error) {
	emit(false, nil, err.Error(), 1)
}

func needHuman(kind, msg string) {
	emit(false, NeedHumanKind{Kind: kind}, msg, 2)
}

func toJSON(v interface{}) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	return string(b)
}

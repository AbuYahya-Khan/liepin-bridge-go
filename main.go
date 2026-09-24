package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		emit(false, nil, "缺少能力名（用 capabilities 查看）", 1)
	}

	cap := os.Args[1]
	if cap == "--launch-edge" {
		launchEdge()
		return
	}
	if cap == "ping" && len(os.Args) == 2 {
		// ping 不连浏览器，只检查端口
		b := connectBrowser()
		tabs := b.listTabs()
		urls := []string{}
		for _, t := range tabs {
			urls = append(urls, t.URL)
		}
		state := "ok"
		if len(urls) > 0 {
			state = checkState(urls[0])
		}
		emit(true, map[string]interface{}{
			"state": state,
			"tabs":  urls,
		}, "", 0)
		return
	}

	// 解析 --json / --json-file
	fs := flag.NewFlagSet(cap, flag.ContinueOnError)
	jsonStr := fs.String("json", "", "参数 JSON")
	jsonFile := fs.String("json-file", "", "从文件读参数 JSON")
	fs.Parse(os.Args[2:])

	params := map[string]interface{}{}
	if *jsonFile != "" {
		data, err := os.ReadFile(*jsonFile)
		if err != nil {
			emit(false, nil, "读参数文件失败: "+err.Error(), 1)
		}
		*jsonStr = string(data)
	}
	if *jsonStr != "" {
		if err := json.Unmarshal([]byte(*jsonStr), &params); err != nil {
			emit(false, nil, "invalid json: "+err.Error(), 1)
		}
	}

	b := connectBrowser()
	g := NewGuard()

	switch cap {
	case "capabilities":
		runCapabilities(b, g)
	case "search":
		runSearch(b, g, params)
	case "resume":
		runResume(b, g, params)
	case "engage":
		runEngage(b, g, params)
	case "run":
		runSequence(b, g, params)
	default:
		emit(false, nil, fmt.Sprintf("未知能力: %s（用 capabilities 查看）", cap), 1)
	}
}

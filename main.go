package main

// liepin-bridge：猎聘诚猎通执行桥（裸 CDP，仅 gobwas/ws，零运行时）。
// 通过独立 Edge 的远程调试端口（默认 9333）执行搜索/读简历/开聊。

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
)

type handler func(b *Browser, g *Guard, l *Layout, c *Cfg, p map[string]interface{}) interface{}

func buildHandlers() map[string]handler {
	return map[string]handler{
		"capabilities":     runCapabilities,
		"controls":         runControls,
		"search":           runSearch,
		"resume":           runResume,
		"resume_attach":    runResumeAttach,
		"chat_open":        runChatOpen,
		"chat_send":        runChatSend,
		"ask":              runAsk,
		"chat_close":       runChatClose,
		"discard":          runDiscard,
		"engage":           runEngage,
		"collect_returned": runCollectReturned,
		"run":              runSequence,
	}
}

func main() {
	if len(os.Args) < 2 {
		emit(false, nil, "缺少能力名（用 capabilities 查看）", 1)
	}
	capName := os.Args[1]
	if capName == "--launch-edge" {
		cfg := loadCfg()
		launchEdge(cfg, NewLayout(cfg))
		return
	}

	cfg := loadCfg()
	layout := NewLayout(cfg)

	// ping：只连接不列能力、不需要参数。
	if capName == "ping" {
		b := connectBrowser(cfg.Browser.DebugPort)
		tabs := b.listTabs()
		urls := []string{}
		state := "blank"
		first := ""
		if len(tabs) > 0 {
			for _, t := range tabs {
				urls = append(urls, t.URL)
			}
			first = tabs[0].URL
			state = checkState(first)
		}
		emit(true, map[string]interface{}{
			"state": state, "url": first, "tabs": urls,
		}, "", 0)
	}

	fs := flag.NewFlagSet(capName, flag.ContinueOnError)
	jsonStr := fs.String("json", "", "参数 JSON")
	jsonFile := fs.String("json-file", "", "从文件读取参数 JSON")
	if err := fs.Parse(os.Args[2:]); err != nil {
		emit(false, nil, "参数解析失败: "+err.Error(), 1)
	}
	if *jsonFile != "" {
		data, err := os.ReadFile(*jsonFile)
		if err != nil {
			emit(false, nil, "读取参数文件失败: "+err.Error(), 1)
		}
		*jsonStr = string(data)
	}
	params := map[string]interface{}{}
	if *jsonStr != "" {
		if err := json.Unmarshal([]byte(*jsonStr), &params); err != nil {
			emit(false, nil, "参数 JSON 解析失败: "+err.Error(), 1)
		}
	}

	b := connectBrowser(cfg.Browser.DebugPort)
	g := NewGuard(cfg)
	h, ok := buildHandlers()[capName]
	if !ok {
		emit(false, nil, fmt.Sprintf("未知能力: %s（用 capabilities 查看）", capName), 1)
	}

	var data interface{}
	func() {
		defer func() {
			if r := recover(); r != nil {
				shot := b.screenshot(layout, "error")
				d := map[string]interface{}{}
				if shot != "" {
					d["screenshot"] = shot
				}
				emit(false, d, fmt.Sprint(r), 1)
			}
		}()
		data = h(b, g, layout, cfg, params)
	}()
	emit(true, data, "", 0)
}

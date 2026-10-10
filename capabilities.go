package main

// capabilities.go：能力自描述，移植自 Python build_registry。

// runCapabilities 返回全部能力的描述。
func runCapabilities(b *Browser, g *Guard, l *Layout, c *Cfg, p map[string]interface{}) interface{} {
	reg := func(desc string, params string) map[string]interface{} {
		m := map[string]interface{}{"desc": desc}
		if params != "" {
			m["params"] = params
		}
		return m
	}
	return map[string]interface{}{
		"ping":             reg("探活，返回 state/url/tabs", ""),
		"capabilities":     reg("列出全部能力（自描述）", ""),
		"controls":         reg("只读列出搜索页全部筛选控件与元素id（默认先展开更多条件）", "expand"),
		"search":           reg("关键词+公司+筛选搜索，返回候选人列表", "keyword/company/filters/page"),
		"resume":           reg("读取并抓取一份简历（含现居/期望城市）", "rid"),
		"resume_attach":    reg("下载简历详情页附件PDF（默认存 returned）", "rid/dl_dir"),
		"chat_open":        reg("对候选人开聊（单简历标签，写当前目标）", "rid"),
		"chat_send":        reg("在当前聊天发送文本（默认按当前目标 cid 强校验，不符拒发）", "text/expected"),
		"ask":              reg("点平台按钮索要简历/微信（默认按当前目标 cid 强校验）", "which/expected"),
		"chat_close":       reg("关闭当前简历标签并清除当前目标（独立IM页保留）", "rid"),
		"discard":          reg("彻底收尾：关闭简历与独立聊天页标签、丢弃草稿，不发送消息", ""),
		"engage":           reg("幂等一步到位：确保会话→激活→发话术→索要简历→索要微信", "rid/text"),
		"collect_returned": reg("收集职聊回传简历PDF（name缺省扫描全部会话）", "name"),
		"run":              reg("在一次连接内顺序执行动作序列", "steps/on_error"),
	}
}

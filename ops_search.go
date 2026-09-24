package main

import (
	"encoding/json"
	"fmt"
	"time"
)

func runCapabilities(b *Browser, g *Guard) {
	caps := map[string]interface{}{
		"ping": map[string]string{
			"desc": "探活，返回 state/url/tabs",
		},
		"capabilities": map[string]string{
			"desc": "列出全部能力（自描述）",
		},
		"search": map[string]interface{}{
			"desc":   "关键词+筛选搜索，返回候选人列表",
			"params": "keyword/filters/page",
		},
		"resume": map[string]interface{}{
			"desc":   "读取并抓取一份简历",
			"params": "rid",
		},
		"engage": map[string]interface{}{
			"desc":   "幂等一步到位：确保会话→发话术→索要简历→索要微信",
			"params": "rid/text",
		},
		"run": map[string]interface{}{
			"desc":   "顺序执行动作序列",
			"params": "steps/on_error",
		},
	}
	emit(true, caps, "", 0)
}

func resumeURL(rid string) string {
	return fmt.Sprintf(
		"https://h.liepin.com/resume/showresumedetail/?res_id_encode=%s&sfrom=RES_SEARCH",
		rid)
}

func runSearch(b *Browser, g *Guard, p map[string]interface{}) {
	st := b.findTab("search/getConditionItem")
	var tab *Tab
	if st == nil {
		tab = b.openTab("https://h.liepin.com/search/getConditionItem")
		g.PagePause()
	} else {
		tab = b.attachTab(*st)
	}
	requireState(tab)

	keyword, _ := p["keyword"].(string)
	if keyword != "" {
		tab.eval(`
			const el = document.querySelector("#rc_select_1");
			if (el) { el.click(); }
		`)
		g.InputPause()
		tab.eval(fmt.Sprintf(`
			const el = document.querySelector("#rc_select_1");
			if (!el) return;
			const s = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value").set;
			s.call(el, %q);
			el.dispatchEvent(new Event("input", {bubbles:true}));
			el.dispatchEvent(new Event("change", {bubbles:true}));
		`, keyword))
		g.InputPause()
		tab.eval(`
			const btns = [...document.querySelectorAll("button")];
			const btn = btns.find(b => /搜/.test(b.textContent||""));
			if (btn) btn.click();
		`)
		g.PagePause()
	}

	raw := tab.eval(`
		const rows = [...document.querySelectorAll("tr[data-tlg-ext]")];
		const out = [];
		for (const r of rows) {
			try {
				const info = JSON.parse(decodeURIComponent(r.getAttribute("data-tlg-ext")||"{}"));
				if (info.res_id) {
					out.push({rid: info.res_id, row_text: (r.innerText||"").trim(), tlg: info});
				}
			} catch(e){}
		}
		return out;
	`)
	var candidates []map[string]interface{}
	json.Unmarshal(raw, &candidates)
	if candidates == nil {
		candidates = []map[string]interface{}{}
	}

	pageNo := 1
	if p["page"] != nil {
		pageNo = int(p["page"].(float64))
	}
	for i := 1; i < pageNo; i++ {
		clicked := tab.evalBool(`
			const n = document.querySelector(".ant-pagination-next");
			if (n && !n.className.includes("disabled")) { n.click(); return true; }
			return false;
		`)
		if !clicked {
			break
		}
		g.PagePause()
		time.Sleep(1 * time.Second)
	}

	emit(true, map[string]interface{}{
		"keyword":    keyword,
		"page":       pageNo,
		"count":      len(candidates),
		"candidates": candidates,
	}, "", 0)
}

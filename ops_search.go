package main

// ops_search.go：搜索主流程、关键词、公司定向、列表提取、翻页、控件只读枚举。
// 完整筛选条件见 ops_filters.go。

import (
	"encoding/json"
	"fmt"
	"time"
)

const searchURL = "https://h.liepin.com/search/getConditionItem"

func resumeURL(rid string) string {
	return fmt.Sprintf(
		"https://h.liepin.com/resume/showresumedetail/?res_id_encode=%s&sfrom=RES_SEARCH",
		rid)
}

// ---------------- 搜索主流程

func runSearch(b *Browser, g *Guard, l *Layout, c *Cfg, p map[string]interface{}) interface{} {
	tab := b.attachFound("search/getConditionItem")
	if tab == nil {
		tab = b.openTab(searchURL, "search/getConditionItem")
		g.PagePause()
	}
	requireState(tab)

	keyword, _ := p["keyword"].(string)
	company, _ := p["company"].(string)
	var filters map[string]interface{}
	if f, ok := p["filters"].(map[string]interface{}); ok {
		filters = f
	}
	pageNo := toInt(p["page"], 1)

	failed := []string{}
	dbg := map[string]interface{}{}

	if company != "" {
		// 公司定向：先清空残留筛选，再让公司+关键词经蓝色搜索生效，标签筛选随后即时收窄。
		clearFilters(tab)
		setCompany(tab, company, g)
		if keyword != "" {
			setKeyword(tab, keyword, g)
		} else {
			tab.Bool(`
				const b=document.querySelector("button.search-btn");
				if(b){b.click();return true;}
				return false;
			`)
			time.Sleep(4 * time.Second)
		}
		if filters != nil {
			failed, dbg = applyFilters(tab, filters, g)
		}
	} else {
		// 整页重载到干净的搜索页，清除残留的公司输入与筛选条件，保证结果完整。
		tab = b.openTab(searchURL, "search/getConditionItem")
		requireState(tab)
		time.Sleep(1 * time.Second)
		if filters != nil {
			failed, dbg = applyFilters(tab, filters, g)
		}
		if keyword != "" {
			setKeyword(tab, keyword, g)
		}
	}

	// 先翻到目标页，再提取（顺序不可颠倒）。
	moved := 0
	for i := 0; i < pageNo-1; i++ {
		if !goNextPage(tab, g) {
			break
		}
		moved++
	}
	candidates := extractList(tab)

	return map[string]interface{}{
		"keyword":        keyword,
		"company":        company,
		"page":           pageNo,
		"moved":          moved,
		"filters_failed": failed,
		"filters_debug":  dbg,
		"count":          len(candidates),
		"candidates":     candidates,
	}
}

// ---------------- 关键词

func setKeyword(tab *Tab, keyword string, g *Guard) bool {
	ok := tab.Bool(fmt.Sprintf(`
		const el=document.querySelector("#rc_select_1");
		if(!el) return false;
		el.click();
		const proto=el.tagName==="TEXTAREA"
			?window.HTMLTextAreaElement.prototype:window.HTMLInputElement.prototype;
		const set=Object.getOwnPropertyDescriptor(proto,"value").set;
		set.call(el,%s);
		el.dispatchEvent(new Event("input",{bubbles:true}));
		el.dispatchEvent(new Event("change",{bubbles:true}));
		return !!el.value;
	`, jsLit(keyword)))
	if !ok {
		emit(false, nil, "关键词设值失败（找不到 #rc_select_1）", 1)
	}
	time.Sleep(600 * time.Millisecond)
	g.InputPause()
	clicked := tab.Bool(`
		const btn=document.querySelector("button.search-btn")
			||[...document.querySelectorAll("button")].find(b=>b.textContent.trim()==="搜索");
		if(btn){btn.click();return true;}
		return false;
	`)
	if !clicked {
		emit(false, nil, "找不到搜索按钮", 1)
	}
	time.Sleep(4 * time.Second)
	g.PagePause()
	return true
}

func clearFilters(tab *Tab) bool {
	return tab.Bool(`
		const el=document.querySelector(".search-clear");
		if(el){el.click();return true;}
		return false;
	`)
}

// ---------------- 公司定向

func setCompany(tab *Tab, company string, g *Guard) bool {
	if company == "" {
		return false
	}
	box := tab.Bool(fmt.Sprintf(`
		const el=document.querySelector("#rc_select_4");
		if(!el) return false;
		el.click();
		const proto=window.HTMLInputElement.prototype;
		const set=Object.getOwnPropertyDescriptor(proto,"value").set;
		set.call(el,%s);
		el.dispatchEvent(new Event("input",{bubbles:true}));
		return true;
	`, jsLit(company)))
	if !box {
		return false
	}
	time.Sleep(2600 * time.Millisecond)
	g.LightPause()
	picked := tab.Bool(fmt.Sprintf(`
		const opts=[...document.querySelectorAll(
			".simple-auto-select-dropdown .rc-virtual-list-holder-inner .ant-select-item-option")];
		const o=opts.find(x=>(x.textContent||"").trim()===%s);
		if(o){o.click();return true;}
		return false;
	`, jsLit(company)))
	if picked {
		time.Sleep(1200 * time.Millisecond)
	}
	return picked
}

// ---------------- 列表提取 / 翻页

func extractList(tab *Tab) []map[string]interface{} {
	raw := tab.Str(`
		const rows=[...document.querySelectorAll("tr[data-tlg-ext]")];
		const out=[];
		for(const r of rows){
			try{
				let raw=r.getAttribute("data-tlg-ext")||"{}";
				let info=null;
				try{info=JSON.parse(decodeURIComponent(raw));}
				catch(e){try{info=JSON.parse(raw);}catch(_){}}
				if(info&&info.res_id){
					out.push({rid:info.res_id,row_text:(r.innerText||"").trim(),tlg:info});
				}
			}catch(e){}
		}
		return out;
	`)
	var items []map[string]interface{}
	json.Unmarshal([]byte(raw), &items)
	if items == nil {
		items = []map[string]interface{}{}
	}
	return items
}

func goNextPage(tab *Tab, g *Guard) bool {
	clicked := tab.Bool(`
		const n=document.querySelector(".ant-pagination-next");
		if(n&&!(n.className||"").includes("disabled")){n.click();return true;}
		return false;
	`)
	if !clicked {
		return false
	}
	g.PagePause()
	return true
}

// ---------------- 控件只读枚举

func runControls(b *Browser, g *Guard, l *Layout, c *Cfg, p map[string]interface{}) interface{} {
	tab := b.attachFound("search/getConditionItem")
	if tab == nil {
		tab = b.openTab(searchURL, "search/getConditionItem")
		g.PagePause()
	}
	requireState(tab)
	expand := toBool(p["expand"], true)
	if expand {
		tab.Bool(`
			const b=[...document.querySelectorAll("*")].find(e=>
				(e.textContent||"").trim()==="展开更多条件");
			if(b){b.click();return true;}
			return false;
		`)
		time.Sleep(1500 * time.Millisecond)
	}
	out := tab.Obj(`
		const rows=[];
		for(const it of document.querySelectorAll(".search-item")){
			const t=it.querySelector(".search-item-title");
			const title=t?(t.textContent||"").trim():"";
			const inputs=[];
			for(const inp of it.querySelectorAll("input[id]")){
				inputs.push({id:inp.id,ph:inp.placeholder||"",readonly:inp.hasAttribute("readonly")});
			}
			const tags=[...it.querySelectorAll(".tag-item")].map(x=>(x.textContent||"").trim());
			const selects=[...it.querySelectorAll(".ant-select-selector")].map(x=>(x.textContent||"").trim());
			let html="";
			if(!inputs.length&&!tags.length&&!selects.length){html=(it.innerHTML||"").slice(0,800);}
			rows.push({title,inputs,tags,selects,html});
		}
		const top=[...document.querySelectorAll(
			".search-resume-shadow-box input[id],.linkage-auto-select input[id]")]
			.map(x=>({id:x.id,ph:x.placeholder||""}));
		return {top_inputs:top,rows};
	`)
	return out
}

// ---------------- 小工具

func toInt(v interface{}, def int) int {
	f, ok := v.(float64)
	if !ok {
		return def
	}
	return int(f)
}

func toBool(v interface{}, def bool) bool {
	b, ok := v.(bool)
	if !ok {
		return def
	}
	return b
}

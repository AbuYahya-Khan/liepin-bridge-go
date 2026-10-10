package main

// ops_filters.go：搜索页完整筛选条件，移植自 Python search.py 的 apply_filters。
// 尽力而为，返回失败项清单与调试信息；未传的条件不设置。

import (
	"fmt"
	"strings"
	"time"
)

// 通用 JS 辅助：定位筛选行。
const jsPrelude = `
function norm(s){return (s||'').replace(/\s+/g,'');}
function rowByTitle(k){
	k=norm(k);
	for(const it of document.querySelectorAll('.search-item')){
		const t=it.querySelector('.search-item-title');
		if(t && norm(t.textContent).includes(k)) return it;
	}
	return null;
}
function rowBySelect(k){
	for(const it of document.querySelectorAll('.search-item')){
		for(const s of it.querySelectorAll('.ant-select-selector')){
			if((s.textContent||'').includes(k)) return it;
		}
	}
	return null;
}
`

func applyFilters(tab *Tab, f map[string]interface{}, g *Guard) ([]string, map[string]interface{}) {
	failed := []string{}
	dbg := map[string]interface{}{}

	if v, ok := f["active_days"]; ok {
		if !setActiveDays(tab, toInt(v, 0)) {
			failed = append(failed, "活跃度")
		}
		g.LightPause()
	}
	if truthy(f["hide_viewed"]) && !clickLabel(tab, "隐藏已查看") {
		failed = append(failed, "隐藏已查看")
	}
	if truthy(f["hide_communicated"]) && !clickLabel(tab, "隐藏已沟通") {
		failed = append(failed, "隐藏已沟通")
	}
	g.LightPause()

	if v, ok := f["current_city"]; ok {
		if clickRowTags(tab, "目前城市", toStringList(v)) == 0 {
			failed = append(failed, "目前城市")
		}
	}
	if v, ok := f["expect_city"]; ok {
		if clickRowTags(tab, "期望城市", toStringList(v)) == 0 {
			failed = append(failed, "期望城市")
		}
	}

	if v, ok := f["years_tag"]; ok && toStringList(v) != nil {
		if clickRowTags(tab, "工作年限", toStringList(v)) == 0 {
			failed = append(failed, "年限")
		}
	} else if present(f, "years_low") || present(f, "years_high") {
		clickRowTags(tab, "工作年限", []string{"自定义"})
		time.Sleep(800 * time.Millisecond)
		if numberRange(tab, "workYearsLow", "workYearsHigh", f["years_low"], f["years_high"]) == 0 {
			failed = append(failed, "年限")
		}
	}
	g.LightPause()

	if v, ok := f["education"]; ok {
		if setEducation(tab, fmt.Sprint(v)) == 0 {
			failed = append(failed, "学历")
		}
	}
	if v, ok := f["tongzhao"]; ok {
		if !selectInRow(tab, "教育经历", fmt.Sprint(v), "", 0) {
			failed = append(failed, "统招")
		}
	}
	if v, ok := f["school"]; ok {
		if clickRowTags(tab, "院校要求", toStringList(v)) == 0 {
			failed = append(failed, "院校")
		}
	}
	g.LightPause()

	if v, ok := f["language"]; ok {
		if clickRowTags(tab, "语言", toStringList(v)) == 0 {
			failed = append(failed, "语言")
		}
	}
	if present(f, "age_low") || present(f, "age_high") {
		if numberRange(tab, "ageLow", "ageHigh", f["age_low"], f["age_high"]) == 0 {
			failed = append(failed, "年龄")
		}
	}
	if v, ok := f["gender"]; ok {
		if !selectInRow(tab, "性别", fmt.Sprint(v), "", 0) {
			failed = append(failed, "性别")
		}
	}
	if v, ok := f["job_hop"]; ok {
		if !selectInRow(tab, "", fmt.Sprint(v), "跳槽频率", 0) {
			failed = append(failed, "跳槽频率")
		}
	}
	g.LightPause()

	if present(f, "want_salary_low") || present(f, "want_salary_high") {
		if numberRange(tab, "wantSalaryLow", "wantSalaryHigh", f["want_salary_low"], f["want_salary_high"]) == 0 {
			failed = append(failed, "期望年薪")
		}
	}
	if present(f, "now_salary_low") || present(f, "now_salary_high") {
		if numberRange(tab, "nowSalaryLow", "nowSalaryHigh", f["now_salary_low"], f["now_salary_high"]) == 0 {
			failed = append(failed, "目前年薪")
		}
	}

	if v, ok := f["current_industry"]; ok {
		if !fillRC(tab, "rc_select_7", fmt.Sprint(v)) {
			failed = append(failed, "当前行业")
		}
	}
	if v, ok := f["expect_industry"]; ok {
		if !fillRC(tab, "rc_select_11", fmt.Sprint(v)) {
			failed = append(failed, "期望行业")
		}
	}
	if v, ok := f["school_name"]; ok {
		if !fillRC(tab, "rc_select_12", fmt.Sprint(v)) {
			failed = append(failed, "毕业院校")
		}
	}
	if v, ok := f["major"]; ok {
		if !fillRC(tab, "rc_select_13", fmt.Sprint(v)) {
			failed = append(failed, "专业")
		}
	}

	if v, ok := f["current_job"]; ok {
		rj := jobFilter(tab, "当前职位", toStringList(v))
		dbg["current_job"] = rj
		if !truthy(rj["ok"]) || len(toIfaces(rj["picked"])) == 0 {
			failed = append(failed, "当前职位")
		}
		g.LightPause()
	}
	if v, ok := f["expect_job"]; ok {
		rj := jobFilter(tab, "期望职位", toStringList(v))
		dbg["expect_job"] = rj
		if !truthy(rj["ok"]) || len(toIfaces(rj["picked"])) == 0 {
			failed = append(failed, "期望职位")
		}
		g.LightPause()
	}

	if v, ok := f["job_status"]; ok {
		if !selectInRow(tab, "其他", fmt.Sprint(v), "", 0) {
			failed = append(failed, "求职状态")
		}
	}
	if v, ok := f["resume_lang"]; ok {
		if !selectInRow(tab, "其他", fmt.Sprint(v), "", 1) {
			failed = append(failed, "简历语言")
		}
	}
	g.LightPause()
	return failed, dbg
}

// ---------------- 标签 / label

func clickRowTags(tab *Tab, title string, options []string) int {
	if len(options) == 0 {
		return 0
	}
	return toInt(tab.Obj(fmt.Sprintf(`
		%s
		const it=rowByTitle(%s);
		if(!it) return {v:0};
		let n=0;
		const opts=%s;
		for(const want of opts){
			const el=[...it.querySelectorAll('.tag-item')]
				.find(e=>norm(e.textContent)===norm(want));
			if(el){el.click();n++;}
		}
		return {v:n};
	`, jsPrelude, jsLit(title), jsLit(options)))["v"], 0)
}

func clickLabel(tab *Tab, text string) bool {
	return tab.Bool(fmt.Sprintf(`
		const l=[...document.querySelectorAll('label')]
			.find(e=>(e.textContent||'').includes(%s));
		if(l){l.click();return true;}
		return false;
	`, jsLit(text)))
}

// ---------------- 下拉

func selectInRow(tab *Tab, title, optionText, selTextKW string, selIndex int) bool {
	opened := tab.Bool(fmt.Sprintf(`
		%s
		let it = %s ? rowByTitle(%s) : null;
		if(!it) it = rowBySelect(%s);
		if(!it) return false;
		const sels=[...it.querySelectorAll('.ant-select-selector')];
		const idx=%d;
		if(!sels[idx]) return false;
		const s=sels[idx];
		s.dispatchEvent(new MouseEvent('mousedown',{bubbles:true}));
		s.dispatchEvent(new MouseEvent('mouseup',{bubbles:true}));
		s.dispatchEvent(new MouseEvent('click',{bubbles:true}));
		return true;
	`, jsPrelude, jsLit(title), jsLit(title), jsLit(selTextKW), selIndex))
	if !opened {
		return false
	}
	time.Sleep(1 * time.Second)
	return tab.Bool(fmt.Sprintf(`
		const opts=[...document.querySelectorAll('.ant-select-item-option')]
			.filter(e=>e.offsetParent!==null);
		const o=opts.find(e=>(e.textContent||'').includes(%s));
		if(o){o.click();return true;}
		return false;
	`, jsLit(optionText)))
}

// ---------------- 数值区间

func numberRange(tab *Tab, lowID, highID string, low, high interface{}) int {
	lowJS := "null"
	highJS := "null"
	idsJS := "null"
	if low != nil {
		lowJS = jsLit(low)
	}
	if high != nil {
		highJS = jsLit(high)
	}
	if low != nil || high != nil {
		idsJS = "1"
	}
	return toInt(tab.Obj(fmt.Sprintf(`
		function setOne(id,v){
			const el=document.getElementById(id);
			if(!el) return false;
			const set=Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set;
			set.call(el,String(v));
			el.dispatchEvent(new Event('input',{bubbles:true}));
			el.dispatchEvent(new Event('change',{bubbles:true}));
			return true;
		}
		let n=0;
		if(%s){
			if(%s!=='null' && setOne(%s,%s)) n++;
			if(%s!=='null' && setOne(%s,%s)) n++;
		}
		return {v:n};
	`, idsJS,
		lowJS, jsLit(lowID), lowJS,
		highJS, jsLit(highID), highJS))["v"], 0)
}

// ---------------- 联想搜索型 select（行业/院校/专业）

func fillRC(tab *Tab, rcID, text string) bool {
	typed := tab.Bool(fmt.Sprintf(`
		const inp=document.getElementById(%s);
		if(!inp) return false;
		inp.click();
		const set=Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set;
		set.call(inp,%s);
		inp.dispatchEvent(new Event('input',{bubbles:true}));
		return true;
	`, jsLit(rcID), jsLit(text)))
	if !typed {
		return false
	}
	time.Sleep(1500 * time.Millisecond)
	return tab.Bool(fmt.Sprintf(`
		const opts=[...document.querySelectorAll('.ant-select-item-option')]
			.filter(e=>e.offsetParent!==null);
		const o=opts.find(e=>(e.textContent||'').includes(%s));
		if(o){o.click();return true;}
		return false;
	`, jsLit(text)))
}

// ---------------- 活跃度 / 学历

func setActiveDays(tab *Tab, days int) bool {
	optText := map[int]string{
		1: "今天活跃", 3: "3天内活跃", 7: "7天内活跃",
		30: "30天内活跃", 90: "三月内活跃", 180: "半年内活跃",
	}[days]
	if optText == "" {
		return false
	}
	opened := tab.Bool(`
		const title=[...document.querySelectorAll('.search-item-title')]
			.find(e=>(e.textContent||'').includes('活跃度'));
		if(!title) return false;
		const it=title.closest('.search-item');
		const sel=it.querySelector('.ant-select-selector');
		if(!sel) return false;
		sel.dispatchEvent(new MouseEvent('mousedown',{bubbles:true}));
		sel.dispatchEvent(new MouseEvent('mouseup',{bubbles:true}));
		sel.dispatchEvent(new MouseEvent('click',{bubbles:true}));
		return true;
	`)
	if !opened {
		return false
	}
	time.Sleep(1 * time.Second)
	return tab.Bool(fmt.Sprintf(`
		const opts=[...document.querySelectorAll('.ant-select-item-option')]
			.filter(e=>e.offsetParent!==null);
		const o=opts.find(e=>(e.textContent||'').includes(%s));
		if(o){o.click();return true;}
		return false;
	`, jsLit(optText)))
}

func setEducation(tab *Tab, education string) int {
	var tags []string
	switch {
	case strings.Contains(education, "本科"):
		tags = []string{"本科", "硕士", "博士/博士后"}
	case strings.Contains(education, "硕士"):
		tags = []string{"硕士", "博士/博士后"}
	case strings.Contains(education, "博士"):
		tags = []string{"博士/博士后"}
	case strings.Contains(education, "大专"):
		tags = []string{"大专", "本科", "硕士", "博士/博士后"}
	default:
		return 0
	}
	return clickRowTags(tab, "教育经历", tags)
}

// ---------------- 当前/期望职位自动补全

func jobFilter(tab *Tab, title string, jobs []string) map[string]interface{} {
	picked := []interface{}{}
	missed := []interface{}{}
	var sample interface{}

	for _, job := range jobs {
		typed := tab.Bool(fmt.Sprintf(`
			%s
			const it=rowByTitle(%s);
			if(!it) return false;
			const inp=it.querySelector('.search-component-input');
			if(!inp) return false;
			inp.click();
			const set=Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set;
			set.call(inp,%s);
			inp.dispatchEvent(new Event('input',{bubbles:true}));
			return true;
		`, jsPrelude, jsLit(title), jsLit(job)))
		if !typed {
			missed = append(missed, job)
			continue
		}

		done := false
		deadline := time.Now().Add(7 * time.Second)
		for time.Now().Before(deadline) {
			r := tab.Obj(fmt.Sprintf(`
				const L=document.querySelector('.suggest-list');
				if(!L) return {ok:false,sample:[]};
				let hits=[...L.querySelectorAll('*')]
					.filter(e=>(e.textContent||'').split('\n')[0].trim()===%s);
				hits.sort((a,b)=>a.textContent.length-b.textContent.length);
				if(hits.length){hits[0].click();return {ok:true};}
				const sample=[...L.children]
					.map(e=>(e.textContent||'').split('\n')[0].trim()).filter(Boolean);
				return {ok:false,sample:sample.slice(0,12)};
			`, jsLit(job)))
			if truthy(r["ok"]) {
				picked = append(picked, job)
				done = true
				break
			}
			sample = r["sample"]
			time.Sleep(800 * time.Millisecond)
		}
		if !done {
			missed = append(missed, job)
		}
		time.Sleep(800 * time.Millisecond)
	}

	tags := []interface{}{}
	tr := tab.Obj(fmt.Sprintf(`
		%s
		const it=rowByTitle(%s);
		if(!it) return {tags:[]};
		const box=it.querySelector('.search-component-items');
		let t=[];
		if(box){t=[...box.querySelectorAll('*')].map(x=>(x.textContent||"").trim()).filter(Boolean);}
		return {tags:t};
	`, jsPrelude, jsLit(title)))
	if x, ok := tr["tags"].([]interface{}); ok {
		tags = x
	}

	return map[string]interface{}{
		"ok":     len(missed) == 0,
		"picked": picked,
		"missed": missed,
		"sample": sample,
		"tags":   tags,
	}
}

// ---------------- 小工具

func truthy(v interface{}) bool {
	b, ok := v.(bool)
	return ok && b
}

func present(f map[string]interface{}, k string) bool {
	x, ok := f[k]
	if !ok || x == nil {
		return false
	}
	if s, is := x.(string); is && s == "" {
		return false
	}
	return true
}

func toStringList(v interface{}) []string {
	switch t := v.(type) {
	case []interface{}:
		out := []string{}
		for _, x := range t {
			if s, ok := x.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	case string:
		if t == "" {
			return nil
		}
		parts := strings.FieldsFunc(t, func(r rune) bool {
			return r == ',' || r == '，' || r == '、'
		})
		out := []string{}
		for _, s := range parts {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

func toIfaces(v interface{}) []interface{} {
	if x, ok := v.([]interface{}); ok {
		return x
	}
	return nil
}

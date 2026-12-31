package main

// ops_resume.go：简历抓取（含现居/期望城市）与附件简历 PDF 下载。

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var sectionTitles = []string{
	"教育经历", "工作经历", "项目经历", "专业技能", "自我评价",
	"培训经历", "语言能力", "证书", "求职意向", "在校经历", "社交主页",
}

func runResume(b *Browser, g *Guard, l *Layout, c *Cfg, p map[string]interface{}) interface{} {
	rid, _ := p["rid"].(string)
	if rid == "" {
		emit(false, nil, "缺少 rid", 1)
	}
	tab := b.openTab(resumeURL(rid), rid)
	g.PagePause()
	requireState(tab)
	defer b.closeTab(tab.ID())

	return grabResume(tab, g)
}

// grabResume 分段滚动阅读后抓取简历，返回字段 map。
func grabResume(tab *Tab, g *Guard) map[string]interface{} {
	simulateReading(tab, g)
	fullText := tab.Str(`return document.body.innerText || "";`)

	edu := section(fullText, "教育经历")
	work := section(fullText, "工作经历")
	intent := section(fullText, "求职意向")
	top := fullText
	if r := []rune(top); len(r) > 900 {
		top = string(r[:900])
	}

	name := tab.Str(`
		const sels=['h4.name','.name-box h4.name','h4.name.ellipsis',
			'.new-resume-personal-name em','.resume-name'];
		for(const s of sels){
			const e=document.querySelector(s);
			if(e && (e.textContent||"").trim()) return e.textContent.trim();
		}
		return "";
	`)
	if name == "" {
		re := regexp.MustCompile(`(?:\d+天内活跃|今日活跃|半年内活跃)\s*\n([^\n]{2,8})\n`)
		if m := re.FindStringSubmatch(top); len(m) > 1 {
			name = strings.TrimSpace(m[1])
		}
	}

	genderAge := ""
	if gm := regexp.MustCompile(`(男|女)\s*(\d{1,2})\s*岁`).FindStringSubmatch(top); len(gm) > 2 {
		genderAge = gm[1] + gm[2] + "岁"
	}

	currentCity := ""
	ccRe := regexp.MustCompile(
		`(?:男|女)\s*\d{1,2}岁\s*([一-龥]{2,}?(?:[-－][一-龥]{1,3})?)` +
			`(?=博士|硕士|研究生|本科|学士|大专|专科|学历|工作\d)`)
	if cm := ccRe.FindStringSubmatch(top); len(cm) > 1 {
		currentCity = cm[1]
	}

	expectSalary := tab.Str(`
		const s=document.querySelector("span.salary")||document.querySelector(".salary");
		return s ? (s.textContent||"").trim() : "";
	`)

	expectCity := ""
	leaves := []string{}
	if raw, err := tab.Eval(`
		const b=document.querySelector(".resume-detail-job-expectancy-info-wrap")
			||document.querySelector(".job-expectancy-info-container");
		if(!b) return null;
		return [...b.querySelectorAll("*")]
			.filter(e=>e.children.length===0)
			.map(e=>(e.innerText||"").trim()).filter(Boolean);
	`); err == nil {
		json.Unmarshal(raw, &leaves)
	}
	for _, t := range leaves {
		isCity := strings.Contains(t, "-") || strings.Contains(t, "、") ||
			regexp.MustCompile(`[省市区县盟旗]`).MatchString(t)
		if isCity && !strings.ContainsAny(t, "薪行业求职意向") {
			expectCity = t
			break
		}
	}
	if expectSalary == "" {
		for _, t := range leaves {
			if strings.Contains(t, "薪") || regexp.MustCompile(`\d+\s*[kKwW万]`).MatchString(t) {
				expectSalary = t
				break
			}
		}
	}

	return map[string]interface{}{
		"name":           name,
		"current_city":   currentCity,
		"expect_city":    expectCity,
		"expect_salary":  expectSalary,
		"gender_age":     genderAge,
		"education_text": edu,
		"work_text":      work,
		"intent_text":    intent,
		"full_text":      fullText,
	}
}

func simulateReading(tab *Tab, g *Guard) {
	for i := 0; i < 3+rand.Intn(3); i++ {
		tab.Str(fmt.Sprintf("window.scrollBy(0,%d);", 220+rand.Intn(200)))
		g.Custom(0.4, 1.3)
	}
	tab.Str("window.scrollTo(0,0);")
	g.LightPause()
}

func section(text, title string) string {
	idx := strings.Index(text, title)
	if idx < 0 {
		return ""
	}
	start := idx + len(title)
	end := len(text)
	for _, nt := range sectionTitles {
		if nt == title {
			continue
		}
		if j := strings.Index(text[start:], nt); j >= 0 {
			if abs := start + j; abs < end {
				end = abs
			}
		}
	}
	return strings.TrimSpace(text[idx:end])
}

// ---------------- 附件简历下载（resume_attach）

func runResumeAttach(b *Browser, g *Guard, l *Layout, c *Cfg, p map[string]interface{}) interface{} {
	rid, _ := p["rid"].(string)
	if rid == "" {
		emit(false, nil, "缺少 rid", 1)
	}
	dlDir, _ := p["dl_dir"].(string)
	if dlDir == "" {
		dlDir = l.ResumeDir(c)
	}
	os.MkdirAll(dlDir, 0755)

	tab := b.openTab(resumeURL(rid), rid)
	g.PagePause()
	requireState(tab)
	defer b.closeTab(tab.ID())

	events, unsub := tab.Subscribe("Network.responseReceived", 24)
	defer unsub()
	if err := tab.EnableNetwork(); err != nil {
		emit(false, nil, "开启网络监听失败: "+err.Error(), 1)
	}
	if err := tab.SetDownloadPath(dlDir); err != nil {
		emit(false, nil, "设置下载目录失败: "+err.Error(), 1)
	}

	has := tab.Bool(`
		const w=document.querySelector('.accessory-resume-wrap');
		return !!(w && w.offsetParent!==null);
	`)
	if !has {
		emit(false, nil, "无附件简历", 1)
	}

	before := fileSet(dlDir)
	clicked := tab.Bool(`
		const w=document.querySelector('.accessory-resume-wrap');
		if(!w) return false;
		const el=[...w.querySelectorAll('a,button,span')]
			.find(e=>e.offsetParent!==null && (e.textContent||"").trim()==='下载');
		if(el){el.click();return true;}
		return false;
	`)
	if !clicked {
		emit(false, nil, "附件区无下载按钮", 1)
	}

	// 等 get-resume-attachment 响应。
	var requestID string
	deadline := time.Now().Add(16 * time.Second)
loop:
	for time.Now().Before(deadline) {
		select {
		case ev := <-events:
			var pr struct {
				RequestID string `json:"requestId"`
				Response  struct {
					URL string `json:"url"`
				} `json:"response"`
			}
			json.Unmarshal(ev.Params, &pr)
			if strings.Contains(pr.Response.URL, "get-resume-attachment") {
				requestID = pr.RequestID
				break loop
			}
		case <-time.After(16 * time.Second):
			break loop
		}
	}
	if requestID == "" {
		emit(false, nil, "附件接口无有效响应", 1)
	}

	body, err := tab.ResponseBody(requestID)
	if err != nil {
		emit(false, nil, "读取附件接口响应失败: "+err.Error(), 1)
	}
	var rb struct {
		Body      string `json:"body"`
		Base64Enc bool   `json:"base64Encoded"`
	}
	json.Unmarshal(body, &rb)
	var payload []byte
	if rb.Base64Enc {
		payload, _ = base64.StdEncoding.DecodeString(rb.Body)
	} else {
		payload = []byte(rb.Body)
	}
	var api struct {
		Flag int `json:"flag"`
		Data struct {
			AccessPath string `json:"accessPath"`
			FileName   string `json:"fileName"`
		} `json:"data"`
	}
	json.Unmarshal(payload, &api)
	access := api.Data.AccessPath
	fname := api.Data.FileName
	if fname == "" {
		fname = "附件简历.pdf"
	}
	if access == "" {
		emit(false, nil, "响应无 accessPath", 1)
	}

	target, err := safeDownloadPath(dlDir, fname)
	if err != nil {
		emit(false, nil, "附件文件名非法: "+err.Error(), 1)
	}
	fname = filepath.Base(target)
	if fi, err := os.Stat(target); err == nil && fi.Size() > 0 {
		return map[string]interface{}{
			"name": fname, "size": fi.Size(), "cached": true,
		}
	}

	// 在同一标签导航到直链触发下载（下载行为已设置）。
	tab.Str(fmt.Sprintf("location.href=%s;", jsLit(access)))
	saved := waitNewFile(dlDir, before, 25)
	if saved == "" {
		emit(false, nil, "下载超时: "+fname, 1)
	}
	finalizeDownload(saved, target)
	fi, _ := os.Stat(target)
	return map[string]interface{}{
		"name": fname, "size": fi.Size(), "cached": false,
	}
}

// ---------------- 下载辅助

func fileSet(dir string) map[string]bool {
	m := map[string]bool{}
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			m[e.Name()] = true
		}
	}
	return m
}

func waitNewFile(dir string, before map[string]bool, secs int) string {
	deadline := time.Now().Add(time.Duration(secs) * time.Second)
	for time.Now().Before(deadline) {
		entries, err := os.ReadDir(dir)
		if err == nil {
			for _, e := range entries {
				n := e.Name()
				if !before[n] && !strings.HasSuffix(n, ".crdownload") {
					return filepath.Join(dir, n)
				}
			}
		}
		time.Sleep(1 * time.Second)
	}
	return ""
}

func finalizeDownload(saved, target string) {
	if saved == target {
		return
	}
	if _, err := os.Stat(target); err == nil {
		os.Remove(target)
	}
	os.Rename(saved, target)
}

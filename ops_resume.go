package main

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"regexp"
)

func runResume(b *Browser, g *Guard, p map[string]interface{}) {
	rid, _ := p["rid"].(string)
	if rid == "" {
		emit(false, nil, "缺少 rid", 1)
	}
	tab := b.openTab(resumeURL(rid))
	g.PagePause()
	requireState(tab)
	defer b.closeTab(tab.tabID())

	for i := 0; i < 3+rand.Intn(3); i++ {
		d := 220 + rand.Intn(200)
		tab.eval(fmt.Sprintf("window.scrollBy(0,%d)", d))
		g.Custom(0.4, 1.3)
	}
	tab.eval("window.scrollTo(0,0)")
	g.LightPause()

	fullText := tab.evalStr(`return document.body.innerText || "";`)

	name := tab.evalStr(`
		const sels = ["h4.name",".name-box h4.name","h4.name.ellipsis",
			".new-resume-personal-name em",".resume-name"];
		for (const s of sels) {
			const e = document.querySelector(s);
			if (e && e.textContent.trim()) return e.textContent.trim();
		}
		return "";
	`)
	if name == "" {
		re := regexp.MustCompile(`(?:\d+天内活跃|今日活跃|半年内活跃)\s*\n([^\n]{2,8})\n`)
		m := re.FindStringSubmatch(fullText[:min(900, len(fullText))])
		if len(m) > 1 {
			name = m[1]
		}
	}

	ga := ""
	gaRe := regexp.MustCompile(`(男|女)\s*(\d{1,2})\s*岁`)
	m := gaRe.FindStringSubmatch(fullText[:min(900, len(fullText))])
	if len(m) > 2 {
		ga = m[1] + m[2] + "岁"
	}

	edu := section(fullText, "教育经历")
	work := section(fullText, "工作经历")
	intent := section(fullText, "求职意向")

	expectSalary := tab.evalStr(`
		const s = document.querySelector("span.salary") || document.querySelector(".salary");
		return s ? s.textContent.trim() : "";
	`)

	emit(true, map[string]interface{}{
		"name":          name,
		"gender_age":    ga,
		"expect_salary": expectSalary,
		"education_text": edu,
		"work_text":      work,
		"intent_text":    intent,
		"full_text":      fullText,
	}, "", 0)
}

var sectionTitles = []string{
	"教育经历", "工作经历", "项目经历", "专业技能", "自我评价",
	"培训经历", "语言能力", "证书", "求职意向", "在校经历", "社交主页",
}

func section(text, title string) string {
	idx := indexOf(text, title)
	if idx < 0 {
		return ""
	}
	end := len(text)
	for _, nt := range sectionTitles {
		if nt == title {
			continue
		}
		j := indexFrom(text, nt, idx+len(title))
		if j >= 0 && j < end {
			end = j
		}
	}
	return text[idx:end]
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func indexFrom(s, sub string, from int) int {
	if from < 0 {
		from = 0
	}
	for i := from; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

var _ = json.Unmarshal

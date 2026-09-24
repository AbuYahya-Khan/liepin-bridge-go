package main

import (
	"encoding/json"
	"fmt"
	"time"
)

func runEngage(b *Browser, g *Guard, p map[string]interface{}) {
	rid, _ := p["rid"].(string)
	text, _ := p["text"].(string)
	if rid == "" {
		emit(false, nil, "缺少 rid", 1)
	}

	var resumeTab *Tab
	for _, t := range b.listTabs() {
		if contains(t.URL, rid) {
			resumeTab = b.attachTab(t)
			break
		}
	}
	if resumeTab == nil {
		resumeTab = b.openTab(resumeURL(rid))
		g.PagePause()
	}
	requireState(resumeTab)

	prefix := resumeTab.evalStr(`
		const ne = document.querySelector('.new-resume-personal-name em')
			|| document.querySelector('.new-resume-personal-name');
		let nm = ne ? ne.textContent.trim() : '';
		nm = nm.replace(/\*+/g, '');
		const m = (document.body.innerText||'').match(/(男|女)\s*\d{1,2}\s*岁/);
		const g = m ? m[1] : '';
		const suf = g==='男' ? '先生' : g==='女' ? '女士' : '';
		return (nm.charAt(0)||'') + suf;
	`)

	var im *Tab
	imTab := b.findTab("im/showmsgnewpage")
	if imTab != nil {
		im = b.attachTab(*imTab)
	} else {
		resumeTab.eval(`
			const btn = document.querySelector('.chat-btn');
			if (btn) btn.click();
		`)
		g.LightPause()
		resumeTab.eval(`
			const cands = [...document.querySelectorAll(".directly-open-chat-btn,button,a")]
				.filter(e => e.offsetParent !== null &&
					((e.className||"").toString().includes("directly-open-chat-btn") ||
					/不选择职位开聊/.test(e.textContent||"")));
			const el = cands[cands.length-1];
			if (el) { el.scrollIntoView({block:"center"}); el.click(); }
		`)
		g.PagePause()
		for i := 0; i < 8; i++ {
			st := b.findTab("im/showmsgnewpage")
			if st != nil {
				im = b.attachTab(*st)
				break
			}
			time.Sleep(1 * time.Second)
		}
		if im == nil {
			emit(false, nil, "未能打开 IM 页", 1)
		}
	}

	im.eval(fmt.Sprintf(`
		const cand = [...document.querySelectorAll("li,[class*=item]")].filter(e =>
			e.offsetParent !== null &&
			(e.innerText||"").replace(/\s+/g," ").trim().startsWith(%q) &&
			(e.innerText||"").length < 40);
		const el = cand[cand.length-1] || cand[0];
		if (el) {
			el.scrollIntoView();
			el.dispatchEvent(new MouseEvent("click",{bubbles:true}));
			el.dispatchEvent(new MouseEvent("dblclick",{bubbles:true}));
		}
	`, prefix))
	time.Sleep(1500 * time.Millisecond)
	g.LightPause()

	if text != "" {
		frag := text[:min(12, len(text))]
		already := im.eval(fmt.Sprintf(`
			const el = document.body.innerText || "";
			return el.includes(%q);
		`, frag))
		var hasText bool
		json.Unmarshal(already, &hasText)
		if !hasText {
			im.eval(fmt.Sprintf(`
				const els = [...document.querySelectorAll("textarea.ant-im-input")]
					.filter(e => e.offsetParent !== null && !e.disabled);
				const el = els[els.length-1];
				if (!el) return false;
				const s = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype,"value").set;
				s.call(el, %q);
				el.dispatchEvent(new Event("input",{bubbles:true}));
				el.dispatchEvent(new Event("change",{bubbles:true}));
				return true;
			`, text))
			g.InputPause()
			im.eval(`
				const btn = document.querySelector(".ant-im-btn-send")
					|| [...document.querySelectorAll("button")].find(b => b.textContent.trim() === "发送");
				if (btn) btn.click();
			`)
			for i := 0; i < 8; i++ {
				g.CommPause()
				chk := im.eval(fmt.Sprintf(`
					const el = document.body.innerText || "";
					return el.includes(%q);
				`, frag))
				var ok bool
				json.Unmarshal(chk, &ok)
				if ok {
					break
				}
				time.Sleep(1 * time.Second)
			}
		}
	}

	resumeAsked := askResume(im, g)
	wechatAsked := askWechat(im, g)

	b.closeTab(resumeTab.tabID())

	emit(true, map[string]interface{}{
		"prefix":     prefix,
		"pitch_sent": text != "",
		"resume":     resumeAsked,
		"wechat":     wechatAsked,
	}, "", 0)
}

func askResume(im *Tab, g *Guard) bool {
	before := im.eval(`
		const els = [...document.querySelectorAll(".action-resume")].filter(e => e.offsetParent !== null);
		const el = els[els.length-1];
		if (!el) return JSON.stringify({found:false});
		return JSON.stringify({found:true, disabled:/disabled/.test(el.className||"")});
	`)
	var st map[string]interface{}
	json.Unmarshal(before, &st)
	if st["found"] != true {
		return false
	}
	if st["disabled"] == true {
		return true
	}
	im.eval(`
		const els = [...document.querySelectorAll(".action-resume")].filter(e => e.offsetParent !== null);
		const el = els[els.length-1];
		if (el) el.click();
	`)
	g.CommPause()
	im.eval(`
		const yes = document.querySelector(".ant-im-modal-confirm-btns .ant-im-btn-primary");
		if (yes) yes.click();
	`)
	g.CommPause()
	return true
}

func askWechat(im *Tab, g *Guard) bool {
	before := im.eval(`
		const els = [...document.querySelectorAll(".action-wechat")].filter(e => e.offsetParent !== null);
		const el = els[els.length-1];
		if (!el) return JSON.stringify({found:false});
		return JSON.stringify({found:true, disabled:/disabled/.test(el.className||"")});
	`)
	var st map[string]interface{}
	json.Unmarshal(before, &st)
	if st["found"] != true {
		return false
	}
	if st["disabled"] == true {
		return true
	}
	im.eval(`
		const els = [...document.querySelectorAll(".action-wechat")].filter(e => e.offsetParent !== null);
		const el = els[els.length-1];
		if (el) el.click();
	`)
	g.CommPause()
	im.eval(`
		const yes = document.querySelector(".ant-im-modal-confirm-btns .ant-im-btn-primary");
		if (yes) yes.click();
	`)
	g.CommPause()
	return true
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func runSequence(b *Browser, g *Guard, p map[string]interface{}) {
	emit(false, nil, "run 序列请单步调用 engage", 1)
}

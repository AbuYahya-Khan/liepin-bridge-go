package main

// ops_im.go：IM 职聊原子动作，移植自 Python im.py。
// 关键：发送/索要前后按会话真实 cid 硬比对，不是目标人立即停止，杜绝发错窗口。

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// IdentityMismatch 会话身份与目标不一致；为防止发错窗口必须立即停止。
type IdentityMismatch struct{ msg string }

func (e *IdentityMismatch) Error() string { return e.msg }

func identityErr(f string, a ...interface{}) *IdentityMismatch {
	return &IdentityMismatch{msg: fmt.Sprintf(f, a...)}
}

// ---------------- 称呼 / 会话

func parsePrefix(tab *Tab) string {
	return tab.Str(`
		const ne=document.querySelector('h4.name')
			||document.querySelector('.name-box h4.name')
			||document.querySelector('h4.name.ellipsis')
			||document.querySelector('.new-resume-personal-name em')
			||document.querySelector('.resume-name')
			||document.querySelector('.new-resume-personal');
		let nm=ne?(ne.textContent||"").trim():'';
		nm=nm.replace(/\*+/g,'');
		const mm=(document.body.innerText||'').match(/(男|女)\s*\d{1,2}\s*岁/);
		const g=mm?mm[1]:'';
		const suf=g==='男'?'先生':g==='女'?'女士':'';
		return (nm.charAt(0)||'')+suf;
	`)
}

func hasSession(tab *Tab, prefix string) bool {
	if prefix == "" {
		return false
	}
	return tab.Bool(fmt.Sprintf(`
		return [...document.querySelectorAll('li,[class*=item]')].some(e=>
			e.offsetParent!==null &&
			(e.innerText||'').replace(/\s+/g,' ').trim().startsWith(%s)
			&& (e.innerText||'').length<40);
	`, jsLit(prefix)))
}

func activateSession(tab *Tab, prefix string) bool {
	if prefix == "" {
		return false
	}
	for tries := 0; tries < 8; tries++ {
		tab.Bool(fmt.Sprintf(`
			const cand=[...document.querySelectorAll('li,[class*=item]')].filter(e=>
				e.offsetParent!==null &&
				(e.innerText||'').replace(/\s+/g,' ').trim().startsWith(%s)
				&& (e.innerText||'').length<40);
			const el=cand[cand.length-1]||cand[0];
			if(!el)return false;
			el.scrollIntoView();
			el.dispatchEvent(new MouseEvent('click',{bubbles:true}));
			el.dispatchEvent(new MouseEvent('dblclick',{bubbles:true}));
			return true;
		`, jsLit(prefix)))
		time.Sleep(1200 * time.Millisecond)
		ok := tab.Bool(fmt.Sprintf(`
			const k=%s;
			return [...document.querySelectorAll('*')].some(e=>{
				if(e.offsetParent===null)return false;
				const t=(e.innerText||'').replace(/\s+/g,'');
				return t.startsWith(k) && /活跃/.test(t) && t.length<70;
			});
		`, jsLit(prefix)))
		if ok {
			return true
		}
	}
	return false
}

// ---------------- 开聊

func directPresent(tab *Tab) bool {
	return tab.Bool(`
		const d=document.querySelector('.directly-open-chat-btn');
		return !!(d && d.offsetParent!==null);
	`)
}

func clickDirectOpen(tab *Tab) bool {
	return tab.Bool(`
		const cand=[...document.querySelectorAll('.directly-open-chat-btn,button,a')]
			.filter(e=>e.offsetParent!==null &&
				((e.className||'').toString().includes('directly-open-chat-btn') ||
				/不选择职位开聊/.test(e.textContent||'')));
		const el=cand[cand.length-1];
		if(el){el.scrollIntoView({block:'center'});el.click();return true;}
		return false;
	`)
}

func embeddedOpen(tab *Tab) bool {
	return tab.Bool(`
		return [...document.querySelectorAll('textarea.ant-im-input')]
			.some(e=>e.offsetParent!==null && !e.disabled);
	`)
}

// waitChat 等待聊天窗：内嵌窗打开即目标；独立 IM 标签须 cid==rid，中途重载一次。
func waitChat(b *Browser, resume *Tab, rid string, timeout time.Duration) *Tab {
	deadline := time.Now().Add(timeout)
	reloaded := false
	for time.Now().Before(deadline) {
		if embeddedOpen(resume) {
			return resume
		}
		im := b.attachFound("im/showmsgnewpage")
		if im != nil && rid != "" {
			cid, _ := currentIdentity(im)["cid"].(string)
			if cid == rid {
				return im
			}
			if !reloaded && time.Until(deadline) < timeout-6*time.Second {
				reloaded = true
				im.Str(fmt.Sprintf("location.href=%s;", jsLit(im.Url())))
				time.Sleep(2500 * time.Millisecond)
			}
		} else if im != nil && rid == "" {
			return im
		}
		time.Sleep(1 * time.Second)
	}
	return nil
}

func startChat(b *Browser, tab *Tab, rid string) *Tab {
	clicked := tab.Bool(`
		const b=document.querySelector('.chat-btn');
		if(b){b.click();return true;}
		return false;
	`)
	if !clicked {
		emit(false, nil, "简历页找不到“立即沟通” .chat-btn", 1)
	}

	if tab.WaitFor(`
		const d=document.querySelector('.directly-open-chat-btn');
		return !!(d && d.offsetParent!==null);
	`, 8*time.Second) {
		// 首次开聊弹窗
		time.Sleep(500 * time.Millisecond)
		clickDirectOpen(tab)
		// 等弹窗消失
		tab.WaitFor(`
			const d=document.querySelector('.directly-open-chat-btn');
			return !(d && d.offsetParent!==null);
		`, 6*time.Second)
	} else if waitChat(b, tab, rid, 6*time.Second) == nil {
		emit(false, nil, "点“立即沟通”后既无开聊弹窗、也未打开聊天窗（需人工看）", 1)
	}

	im := waitChat(b, tab, rid, 20*time.Second)
	if im == nil {
		emit(false, nil, "聊天页未打开（独立标签、内嵌窗均无）", 1)
	}
	return im
}

// ---------------- 消息区 / 身份

func messageAreaText(tab *Tab) string {
	return tab.Str(`
		const sels=['[class*=message-list]','[class*=messages]',
			'[class*=chat-content]','[class*=message-content]'];
		for(const s of sels){
			const e=document.querySelector(s);
			if(e && e.offsetParent!==null && (e.innerText||'').length>20)
				return e.innerText;
		}
		const c=document.body.cloneNode(true);
		c.querySelectorAll('textarea,input,[contenteditable]').forEach(e=>e.remove());
		return c.innerText||'';
	`)
}

func currentIdentity(tab *Tab) map[string]interface{} {
	return tab.Obj(`
		const nameEl=document.querySelector(
			'.im-ui-pro-chat-header-name, .im-ui-basic-chat-header-name');
		if(!nameEl) return {none:true};
		let scm='', n=nameEl;
		for(let i=0;i<8 && n;i++){
			const v=n.getAttribute && n.getAttribute('data-tlg-scm');
			if(v){scm=v;break;}
			n=n.parentElement;
		}
		if(!scm){
			const sc=[...document.querySelectorAll('[data-tlg-scm]')].filter(e=>{
				if(e.offsetParent===null) return false;
				if(!/cid=/.test(e.getAttribute('data-tlg-scm')||'')) return false;
				if(e.closest('[class*="contact-list"],[class*="session-list"],[class*="chat-list"]')) return false;
				return true;
			});
			if(sc.length) scm=sc[0].getAttribute('data-tlg-scm');
		}
		const m=scm.match(/cid=([^&]+)/);
		let title='';
		const rc=document.querySelector(
			'.im-ui-pro-chat-header-resume-content, .im-ui-basic-chat-header-resume-content, [class*="chat-header-resume"]');
		if(rc) title=(rc.innerText||'').replace(/\s+/g,' ').slice(0,140);
		return {name:(nameEl.textContent||'').trim(),
			cid:m?decodeURIComponent(m[1]):'',title:title};
	`)
}

// assertIdentity 硬校验当前会话身份；embedded 时该简历标签天然只有该候选人，按 URL 中 rid 认定。
func assertIdentity(tab *Tab, expected map[string]string, embedded bool) map[string]interface{} {
	if embedded {
		u := tab.Url()
		rid := expected["rid"]
		if rid != "" && !strings.Contains(u, rid) {
			panic(identityErr("内嵌会话 URL 不含目标 rid=%s", rid))
		}
		return map[string]interface{}{"cid": rid, "embedded": true}
	}

	cur := currentIdentity(tab)
	if truthy(cur["none"]) {
		panic(identityErr("右侧未打开任何会话（无候选人头部）"))
	}
	rid := expected["rid"]
	if rid != "" {
		cid, _ := cur["cid"].(string)
		if cid == "" {
			panic(identityErr("读不到当前会话 cid，无法确认身份，停止（目标 rid=%s）", rid))
		}
		if cid != rid {
			panic(identityErr("会话身份不符：目标 rid=%s，当前 rid=%s（%s）",
				rid, cid, cur["name"]))
		}
	}
	name := expected["name"]
	if name != "" && rid == "" {
		cn := strings.Replace(fmt.Sprint(cur["name"]), "*", "", -1)
		ok := cn != "" && cn == name
		if !ok && cn != "" && cn[0] == name[0] {
			if tk := expected["title_key"]; tk != "" {
				ok = strings.Contains(fmt.Sprint(cur["title"]), tk)
			}
		}
		if !ok {
			panic(identityErr("会话身份不符：目标 %s，当前 %s", name, cur["name"]))
		}
	}
	return cur
}

// ---------------- 发文本

func sendText(tab *Tab, text string, expected map[string]string, embedded bool) bool {
	assertIdentity(tab, expected, embedded)
	if !tab.WaitFor(`
		return [...document.querySelectorAll("textarea.ant-im-input")]
			.some(e=>e.offsetParent!==null && !e.disabled);
	`, 10*time.Second) {
		emit(false, nil, "聊天输入框 textarea.ant-im-input 未出现（会话可能未激活）", 1)
	}
	tab.Bool(`
		const el=[...document.querySelectorAll("textarea.ant-im-input")]
			.filter(e=>e.offsetParent!==null && !e.disabled).slice(-1)[0];
		if(el){el.click();return true;}
		return false;
	`)
	tab.Bool(fmt.Sprintf(`
		const els=[...document.querySelectorAll("textarea.ant-im-input")]
			.filter(e=>e.offsetParent!==null && !e.disabled);
		const el=els[els.length-1];
		if(!el) return false;
		const s=Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype,"value").set;
		s.call(el,%s);
		el.dispatchEvent(new Event("input",{bubbles:true}));
		el.dispatchEvent(new Event("change",{bubbles:true}));
		return true;
	`, jsLit(text)))
	tab.Bool(`
		const btn=document.querySelector(".ant-im-btn-send")
			||[...document.querySelectorAll("button")].find(b=>b.textContent.trim()==="发送");
		if(btn){btn.click();return true;}
		return false;
	`)
	frag := text
	if len([]rune(frag)) > 12 {
		frag = string([]rune(frag)[:12])
	}
	for i := 0; i < 8; i++ {
		if strings.Contains(messageAreaText(tab), frag) {
			assertIdentity(tab, expected, embedded)
			return true
		}
		time.Sleep(1200 * time.Millisecond)
	}
	return false
}

// ---------------- 索要按钮

func actionState(tab *Tab, selector string) map[string]interface{} {
	return tab.Obj(fmt.Sprintf(`
		const els=[...document.querySelectorAll(%s)].filter(e=>e.offsetParent!==null);
		const el=els[els.length-1];
		if(!el) return {found:false};
		const t=el.querySelector(".im-ui-action-button-title");
		return {found:true,
			disabled:/disabled/.test(el.className||""),
			title:(t?(t.textContent||""):"").trim()};
	`, jsLit(selector)))
}

func confirmModal(tab *Tab) bool {
	return tab.Bool(`
		const y=document.querySelector('.ant-im-modal-confirm-btns .ant-im-btn-primary');
		if(y){y.click();return true;}
		const all=[...document.querySelectorAll('button,[class*=btn],a,span')];
		let t=null;
		for(const b of all){
			const r=b.getBoundingClientRect();
			if(r.width<50||r.height<28||b.offsetParent===null) continue;
			let box=b,ok=false;
			for(let i=0;i<8&&box;i++){
				if(/向对方索要/.test(box.textContent||'')||
					/modal|confirm|primary/.test((box.className||'').toString())){ok=true;break;}
				box=box.parentElement;
			}
			if(ok){t=b;break;}
		}
		if(t){t.click();return true;}
		return false;
	`)
}

func askAction(tab *Tab, which string, expected map[string]string, embedded bool) (bool, string) {
	assertIdentity(tab, expected, embedded)
	var selector, label string
	switch which {
	case "resume":
		selector, label = ".action-resume", "简历"
	case "wechat":
		selector, label = ".action-wechat", "微信"
	default:
		return false, "不支持的索要类型（永不索要手机）"
	}
	_ = label

	before := actionState(tab, selector)
	if !truthy(before["found"]) {
		return false, "未找到按钮（页面结构变化/会话未激活）"
	}
	if truthy(before["disabled"]) {
		return true, "已在索要中（跳过，不重复）"
	}
	baseTitle, _ := before["title"].(string)

	tab.Bool(fmt.Sprintf(`
		const els=[...document.querySelectorAll(%s)].filter(e=>e.offsetParent!==null);
		const el=els[els.length-1];
		if(el){el.click();return true;}
		return false;
	`, jsLit(selector)))
	confirmed := confirmModal(tab)

	positive := []string{"索要中", "等待", "已"}
	for i := 0; i < 8; i++ {
		s := actionState(tab, selector)
		if truthy(s["found"]) {
			if truthy(s["disabled"]) {
				return true, "已确认，索要中（按钮变灰）"
			}
			tt, _ := s["title"].(string)
			if tt != "" && tt != baseTitle {
				for _, k := range positive {
					if strings.Contains(tt, k) {
						return true, "已确认，索要中（文案变为“" + tt + "”）"
					}
				}
			}
		}
		sysmsg := tab.Bool(`
			const t=document.body.innerText||"";
			return /已向(对方|TA|其|候选人)?(索要|发送)|
				(简历|微信)请求已发送|已成功(索要|发送)|
				方便联系|微信号发我|这是我的简历|
				发我.{0,3}简历|发.{0,3}简历.{0,6}吗/.test(t);
		`)
		if sysmsg {
			return true, "已确认，索要中（系统提示）"
		}
		time.Sleep(1200 * time.Millisecond)
	}
	if confirmed {
		return false, "已点确定但未变索要中，需人工看"
	}
	return false, "无确认弹窗"
}

// ---------------- 标签收尾

func closeTabsMatching(b *Browser, match, keep string) int {
	n := 0
	for _, t := range b.listTabs() {
		if !strings.Contains(t.URL, match) {
			continue
		}
		if keep != "" && strings.Contains(t.URL, keep) {
			continue
		}
		b.closeTab(t.ID)
		n++
	}
	return n
}

func findChat(b *Browser, rid string) *Tab {
	if im := b.attachFound("im/showmsgnewpage"); im != nil {
		return im
	}
	if rid != "" {
		if t := b.findTab(rid); t != nil {
			tab := dialTab(*t)
			if embeddedOpen(tab) {
				return tab
			}
		}
	}
	return nil
}

// ---------------- 能力：分步开聊

func runChatOpen(b *Browser, g *Guard, l *Layout, c *Cfg, p map[string]interface{}) interface{} {
	rid, _ := p["rid"].(string)
	if rid == "" {
		emit(false, nil, "缺少 rid", 1)
	}
	closeTabsMatching(b, "showresumedetail", rid)
	rt := b.openTab(resumeURL(rid), rid)
	g.PagePause()
	requireState(rt)

	im := startChat(b, rt, rid)
	prefix := parsePrefix(rt)
	saveCurrent(l, rid, prefix)

	u := im.Url()
	embedded := !strings.Contains(u, "showmsgnewpage")
	identity := assertIdentity(im, map[string]string{"rid": rid, "name": prefix}, embedded)

	return map[string]interface{}{
		"opened":   true,
		"im_page":  !embedded,
		"embedded": embedded,
		"prefix":   prefix,
		"identity": identity,
	}
}

func runChatSend(b *Browser, g *Guard, l *Layout, c *Cfg, p map[string]interface{}) interface{} {
	text, _ := p["text"].(string)
	if text == "" {
		emit(false, nil, "缺少 text", 1)
	}
	expected := expectedIdentity(l, p)
	rid := expected["rid"]
	im := findChat(b, rid)
	if im == nil {
		emit(false, nil, "没有打开的聊天页，请先 chat_open", 1)
	}
	embedded := !strings.Contains(im.Url(), "showmsgnewpage")
	sent := sendText(im, text, expected, embedded)
	identity := assertIdentity(im, expected, embedded)
	return map[string]interface{}{"sent": sent, "identity": identity}
}

func runAsk(b *Browser, g *Guard, l *Layout, c *Cfg, p map[string]interface{}) interface{} {
	which, _ := p["which"].(string)
	expected := expectedIdentity(l, p)
	rid := expected["rid"]
	im := findChat(b, rid)
	if im == nil {
		emit(false, nil, "没有打开的聊天页，请先 chat_open", 1)
	}
	embedded := !strings.Contains(im.Url(), "showmsgnewpage")
	ok, msg := askAction(im, which, expected, embedded)
	return map[string]interface{}{"ok": ok, "msg": msg}
}

func runChatClose(b *Browser, g *Guard, l *Layout, c *Cfg, p map[string]interface{}) interface{} {
	rid, _ := p["rid"].(string)
	if rid == "" {
		if cur := loadCurrent(l); cur != nil {
			rid = cur.Rid
		}
	}
	closed := closeTabsMatching(b, "showresumedetail", "")
	clearCurrent(l)
	tabs := []string{}
	for _, t := range b.listTabs() {
		tabs = append(tabs, t.URL)
	}
	return map[string]interface{}{
		"closed_resume_tabs": closed, "rid": rid, "tabs": tabs,
	}
}

func runDiscard(b *Browser, g *Guard, l *Layout, c *Cfg, p map[string]interface{}) interface{} {
	closedResume := closeTabsMatching(b, "showresumedetail", "")
	closedIm := closeTabsMatching(b, "im/showmsgnewpage", "")
	clearCurrent(l)
	tabs := []string{}
	for _, t := range b.listTabs() {
		tabs = append(tabs, t.URL)
	}
	return map[string]interface{}{
		"closed_resume_tabs": closedResume,
		"closed_im_tabs":     closedIm,
		"tabs":               tabs,
	}
}

// ---------------- 能力：engage（幂等一步到位）

func runEngage(b *Browser, g *Guard, l *Layout, c *Cfg, p map[string]interface{}) interface{} {
	rid, _ := p["rid"].(string)
	text, _ := p["text"].(string)
	if rid == "" {
		emit(false, nil, "缺少 rid", 1)
	}

	var rt *Tab
	if t := b.findTab(rid); t != nil {
		rt = dialTab(*t)
	} else {
		rt = b.openTab(resumeURL(rid), rid)
		g.PagePause()
	}
	requireState(rt)
	closeTabsMatching(b, "showresumedetail", rid)

	prefix := parsePrefix(rt)
	saveCurrent(l, rid, prefix)
	expected := map[string]string{"rid": rid, "name": prefix}

	im := b.attachFound("im/showmsgnewpage")
	opened := false
	focused := false
	if im != nil && hasSession(im, prefix) {
		focused = activateSession(im, prefix)
	} else {
		im = startChat(b, rt, rid)
		opened = true
	}

	embedded := !strings.Contains(im.Url(), "showmsgnewpage")
	if !embedded {
		if !focused {
			focused = activateSession(im, prefix)
		}
		if !focused {
			im.Str(fmt.Sprintf("location.href=%s;", jsLit(im.Url())))
			time.Sleep(2500 * time.Millisecond)
			focused = activateSession(im, prefix)
		}
		if !focused {
			b.closeTab(rt.ID())
			clearCurrent(l)
			emit(false, nil, fmt.Sprintf(
				"无法激活 %s 的会话，已关闭简历页、未发送任何内容，建议转人工", prefix), 1)
		}
	}

	identity := assertIdentity(im, expected, embedded)

	frag := text
	if len([]rune(frag)) > 12 {
		frag = string([]rune(frag)[:12])
	}
	already := text != "" && strings.Contains(messageAreaText(im), frag)
	sent := already
	if text != "" && !already {
		sent = sendText(im, text, expected, embedded)
	}

	rRes, mRes := askAction(im, "resume", expected, embedded)
	rWx, mWx := askAction(im, "wechat", expected, embedded)

	b.closeTab(rt.ID())
	clearCurrent(l)
	return map[string]interface{}{
		"prefix":     prefix,
		"opened":     opened,
		"focused":    focused || embedded,
		"embedded":   embedded,
		"identity":   identity,
		"pitch_sent": sent,
		"resume":     rRes, "resume_msg": mRes,
		"wechat": rWx, "wechat_msg": mWx,
	}
}

var _ = json.Marshal

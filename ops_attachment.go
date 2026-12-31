package main

// ops_attachment.go：职聊回传简历（附件卡片）收集。
// 只读 + 下载，不发消息，不触发非必要的平台操作。

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const cardSel = ".im-ui-send-attachment-card"
const itemSel = ".im-ui-send-attachment-card-info-item"

func runCollectReturned(b *Browser, g *Guard, l *Layout, c *Cfg, p map[string]interface{}) interface{} {
	dlDir := l.ResumeDir(c)
	os.MkdirAll(dlDir, 0755)

	im := b.attachFound("im/showmsgnewpage")
	if im == nil {
		emit(false, nil, "未打开 IM 页（showmsgnewpage）", 1)
	}
	im.SetDownloadPath(dlDir)

	only, _ := p["name"].(string)
	heads := []string{}
	if only != "" {
		heads = []string{only}
	} else {
		heads = listSessions(im)
	}

	seen := map[string]bool{}
	results := []interface{}{}
	for _, head := range heads {
		key := sessionKey(head)
		if seen[key] {
			results = append(results, map[string]interface{}{
				"session": head, "key": key, "skipped_dup_key": true})
			continue
		}
		seen[key] = true

		focused := activateAttachment(b, im, key)
		item := map[string]interface{}{
			"session": head, "key": key, "focused": focused, "returned": nil}
		if focused && hasAttachmentCard(im) {
			item["returned"] = downloadCard(b, im, dlDir)
		}
		results = append(results, item)
	}

	got := 0
	for _, r := range results {
		rm, _ := r.(map[string]interface{})
		if ret, ok := rm["returned"].(map[string]interface{}); ok && ret["name"] != nil {
			got++
		}
	}
	return map[string]interface{}{
		"dl_dir": dlDir, "scanned": len(heads),
		"with_resume": got, "results": results,
	}
}

func listSessions(im *Tab) []string {
	heads := []string{}
	rv, err := im.Eval(`
		const items=[...document.querySelectorAll('li,[class*=item]')].filter(e=>
			e.offsetParent!==null &&
			/\d{1,2}:\d{2}|昨天|前天|星期|周前|个月|刚刚/.test(e.innerText||'')
			&& (e.innerText||'').length<60);
		const seen=new Set();const out=[];
		for(const e of items){
			const t=(e.innerText||'').replace(/\s+/g,' ').trim();
			const head=t.split(/\d{1,2}:\d{2}|昨天|前天|星期|周前|个月|刚刚/)[0].trim();
			if(head && !seen.has(head)){seen.add(head);out.push(head);}
		}
		return out;
	`)
	if err == nil {
		json.Unmarshal(rv, &heads)
	}
	return heads
}

func activateAttachment(b *Browser, im *Tab, key string) bool {
	for i := 0; i < 6; i++ {
		im.Bool(fmt.Sprintf(`
			const cand=[...document.querySelectorAll('li,[class*=item]')].filter(e=>
				e.offsetParent!==null &&
				(e.innerText||'').replace(/\s+/g,' ').trim().includes(%s)
				&& (e.innerText||'').length<60);
			const el=cand[cand.length-1];
			if(!el)return false;
			el.scrollIntoView();
			el.dispatchEvent(new MouseEvent('click',{bubbles:true}));
			el.dispatchEvent(new MouseEvent('dblclick',{bubbles:true}));
			return true;
		`, jsLit(key)))
		time.Sleep(1200 * time.Millisecond)
		ok := im.Bool(fmt.Sprintf(`
			const k=%s;
			return [...document.querySelectorAll('*')].some(e=>{
				if(e.offsetParent===null)return false;
				const t=(e.innerText||'').replace(/\s+/g,'');
				return t.startsWith(k) && /活跃/.test(t) && t.length<70;
			});
		`, jsLit(key)))
		if ok {
			return true
		}
	}
	return false
}

func hasAttachmentCard(im *Tab) bool {
	return im.Bool(fmt.Sprintf(`
		return [...document.querySelectorAll(%s)].some(e=>e.offsetParent!==null);
	`, jsLit(cardSel)))
}

func downloadCard(b *Browser, im *Tab, dlDir string) map[string]interface{} {
	before := fileSet(dlDir)
	clicked := im.Bool(fmt.Sprintf(`
		const items=[...document.querySelectorAll(%s)]
			.filter(e=>e.offsetParent!==null && /附件简历/.test(e.innerText||''));
		const el=items[items.length-1];
		if(!el)return false;
		el.scrollIntoView();el.click();
		return true;
	`, jsLit(itemSel)))
	if !clicked {
		return map[string]interface{}{"error": "附件卡片无“附件简历”项"}
	}

	// 轮询新标签，捕获 wow 预览页。
	var wow string
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		for _, t := range b.listTabs() {
			if strings.HasPrefix(t.URL, "https://wow.liepin.com") &&
				strings.Contains(t.URL, "file=") {
				wow = t.URL
			}
		}
		if wow != "" {
			break
		}
		time.Sleep(800 * time.Millisecond)
	}
	if wow == "" {
		return map[string]interface{}{"error": "未捕获 wow 预览页"}
	}

	u, err := url.Parse(wow)
	if err != nil {
		return map[string]interface{}{"error": "wow 页解析失败"}
	}
	tdoss := u.Query().Get("file")
	fname := u.Query().Get("filename")
	if tdoss == "" {
		return map[string]interface{}{"error": "wow 页无 file 直链"}
	}
	if fname == "" {
		fname = fmt.Sprintf("回传简历_%d.pdf", time.Now().Unix())
	}

	target, err := safeDownloadPath(dlDir, fname)
	if err != nil {
		return map[string]interface{}{"error": "文件名非法: " + err.Error()}
	}
	fname = filepath.Base(target)
	if fi, err := os.Stat(target); err == nil && fi.Size() > 0 {
		return map[string]interface{}{"name": fname, "size": fi.Size(), "cached": true}
	}

	dlURL := tdoss
	if strings.Contains(dlURL, "download=") {
		dlURL = strings.Replace(dlURL, "download=0", "download=1", 1)
	} else {
		sep := "?"
		if strings.Contains(dlURL, "?") {
			sep = "&"
		}
		dlURL += sep + "download=1"
	}

	dl := b.openTab("about:blank", "about:blank")
	dl.SetDownloadPath(dlDir)
	dl.Str("location.href=" + jsLit(dlURL) + ";")
	saved := waitNewFile(dlDir, before, 22)
	b.closeTab(dl.ID())
	if saved == "" {
		return map[string]interface{}{"error": "下载超时", "want_name": fname}
	}
	finalizeDownload(saved, target)

	im.Bool(`document.dispatchEvent(new KeyboardEvent("keydown",{key:"Escape",bubbles:true}));`)
	fi, _ := os.Stat(target)
	return map[string]interface{}{"name": fname, "size": fi.Size(), "cached": false}
}

func sessionKey(head string) string {
	if m := regexp.MustCompile(`[一-龥]{1,3}(?:先生|女士)`).FindString(head); m != "" {
		return m
	}
	cj := regexp.MustCompile(`[一-龥]{2,4}`).FindAllString(head, -1)
	if len(cj) > 0 {
		return cj[0]
	}
	return strings.TrimSpace(head)
}

var unsafeFilenameChars = regexp.MustCompile(`[\\/:*?"<>|\x00-\x1f]`)

// sanitizeFilename 取纯文件名并移除路径分隔符、非法字符与首尾的点/空格。
func sanitizeFilename(name string) string {
	name = strings.TrimSpace(name)
	name = strings.ReplaceAll(name, "\\", "/")
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	name = unsafeFilenameChars.ReplaceAllString(name, "_")
	name = strings.Trim(name, ". ")
	if name == "" {
		return ""
	}
	r := []rune(name)
	if len(r) > 120 {
		ext := filepath.Ext(name)
		baseLen := 120 - len([]rune(ext))
		if baseLen < 1 {
			baseLen = 1
		}
		name = string(r[:baseLen]) + ext
	}
	return name
}

// safeDownloadPath 在 dir 内生成下载目标路径；文件名非法或越界时返回错误。
func safeDownloadPath(dir, name string) (string, error) {
	clean := sanitizeFilename(name)
	if clean == "" {
		return "", fmt.Errorf("文件名为空")
	}
	target := filepath.Join(dir, clean)
	rel, err := filepath.Rel(dir, target)
	if err != nil || filepath.IsAbs(rel) || rel == ".." ||
		strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("文件名越界")
	}
	return target, nil
}

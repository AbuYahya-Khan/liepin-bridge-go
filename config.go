package main

// config.go：配置与目录布局。
// 默认值内置（与 Python 版 config/defaults.json 一致），可被 data/local.settings.json 覆盖；
// 私有数据统一放在 <base>/data 下。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const defaultsJSON = `{
  "browser": {
    "browser_path": "C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe",
    "debug_port": 9333,
    "profile_dir": "profiles/liepin-profile",
    "home_url": "https://h.liepin.com/search/getConditionItem",
    "new_tab_wait": [6, 10]
  },
  "guard": {
    "hourly_soft_limit": 20,
    "use_real_mouse": true,
    "page_load_wait": [5, 9],
    "light_wait": [1, 3],
    "input_wait": [2, 4],
    "comm_wait": [3, 6],
    "safe_mode_multiplier": 2
  },
  "paths": {
    "data_dir": "data",
    "resume_dir": "resumes/returned"
  }
}`

// Cfg 总配置。
type Cfg struct {
	Browser struct {
		BrowserPath string     `json:"browser_path"`
		DebugPort   int        `json:"debug_port"`
		ProfileDir  string     `json:"profile_dir"`
		HomeURL     string     `json:"home_url"`
		NewTabWait  [2]float64 `json:"new_tab_wait"`
	} `json:"browser"`
	Guard struct {
		HourlySoftLimit    int        `json:"hourly_soft_limit"`
		UseRealMouse       bool       `json:"use_real_mouse"`
		PageLoadWait       [2]float64 `json:"page_load_wait"`
		LightWait          [2]float64 `json:"light_wait"`
		InputWait          [2]float64 `json:"input_wait"`
		CommWait           [2]float64 `json:"comm_wait"`
		SafeModeMultiplier float64    `json:"safe_mode_multiplier"`
	} `json:"guard"`
	Paths struct {
		DataDir   string `json:"data_dir"`
		ResumeDir string `json:"resume_dir"`
	} `json:"paths"`
}

func loadCfg() *Cfg {
	c := &Cfg{}
	if err := json.Unmarshal([]byte(defaultsJSON), c); err != nil {
		emit(false, nil, "内置默认配置解析失败: "+err.Error(), 1)
	}
	// 本地覆盖：只覆盖出现的字段，未出现的保留默认。
	layout := NewLayout(c)
	local := filepath.Join(layout.data, "local.settings.json")
	if b, err := os.ReadFile(local); err == nil {
		if err := json.Unmarshal(b, c); err != nil {
			emit(false, nil, "local.settings.json 解析失败: "+err.Error(), 1)
		}
	}
	return c
}

// Layout 目录布局。
type Layout struct {
	base string
	data string
}

// NewLayout 根据配置解析 base/data 目录。
func NewLayout(c *Cfg) *Layout {
	base := baseDir()
	data := c.Paths.DataDir
	if !filepath.IsAbs(data) {
		data = filepath.Join(base, data)
	}
	return &Layout{base: base, data: data}
}

// Data 返回 data/<sub> 绝对路径并确保目录存在。
func (l *Layout) Data(sub string) string {
	p := filepath.Join(l.data, filepath.FromSlash(sub))
	os.MkdirAll(p, 0755)
	return p
}

// Base 返回系统根目录。
func (l *Layout) Base() string { return l.base }

// ResumeDir 返回回传简历下载目录。
func (l *Layout) ResumeDir(c *Cfg) string {
	return l.Data(c.Paths.ResumeDir)
}

// baseDir 取可执行文件所在目录；go run 等临时目录下回退到当前工作目录。
func baseDir() string {
	exe, err := os.Executable()
	base := ""
	if err == nil {
		base = filepath.Dir(exe)
	}
	if base == "" || isTempBuild(base) {
		if wd, err := os.Getwd(); err == nil {
			base = wd
		}
	}
	return base
}

func isTempBuild(p string) bool {
	low := strings.ToLower(p)
	return strings.Contains(low, "go-build") ||
		strings.Contains(low, filepath.ToSlash("/tmp/")) ||
		strings.Contains(low, "\\temp\\") ||
		strings.Contains(low, "\\tmp\\")
}

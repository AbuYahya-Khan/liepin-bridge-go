package main

// guard.go：访问节奏控制（随机等待区间，无固定长停），降低请求频率与账号风险。
// 区间由配置驱动，不包含也不支持绕过验证码或登录校验的逻辑。

import (
	"math/rand"
	"time"
)

// Guard 随机等待节奏。
type Guard struct {
	page, light, input, comm [2]float64
}

// NewGuard 从配置构造 Guard。
func NewGuard(c *Cfg) *Guard {
	gc := c.Guard
	return &Guard{
		page:  gc.PageLoadWait,
		light: gc.LightWait,
		input: gc.InputWait,
		comm:  gc.CommWait,
	}
}

func (g *Guard) sleepRange(r [2]float64) {
	lo, hi := r[0], r[1]
	if hi <= lo {
		time.Sleep(time.Duration(lo * float64(time.Second)))
		return
	}
	d := lo + rand.Float64()*(hi-lo)
	time.Sleep(time.Duration(d * float64(time.Second)))
}

// LightPause 轻操作后短等。
func (g *Guard) LightPause() { g.sleepRange(g.light) }

// InputPause 输入后等待。
func (g *Guard) InputPause() { g.sleepRange(g.input) }

// PagePause 页面加载/翻页后等待。
func (g *Guard) PagePause() { g.sleepRange(g.page) }

// CommPause 触达/索要后等待。
func (g *Guard) CommPause() { g.sleepRange(g.comm) }

// Custom 自定义区间等待。
func (g *Guard) Custom(lo, hi float64) { g.sleepRange([2]float64{lo, hi}) }

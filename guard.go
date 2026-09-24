package main

import (
	"math/rand"
	"time"
)

// Guard 反封禁节奏：随机等待，无固定长停。
type Guard struct {
	pageLo, pageHi   float64
	lightLo, lightHi float64
	inputLo, inputHi float64
	commLo, commHi   float64
}

func NewGuard() *Guard {
	return &Guard{
		pageLo: 5, pageHi: 9,
		lightLo: 1, lightHi: 3,
		inputLo: 2, inputHi: 4,
		commLo: 3, commHi: 6,
	}
}

func (g *Guard) sleepRange(lo, hi float64) {
	d := lo + rand.Float64()*(hi-lo)
	time.Sleep(time.Duration(d * float64(time.Second)))
}

func (g *Guard) LightPause()  { g.sleepRange(g.lightLo, g.lightHi) }
func (g *Guard) InputPause() { g.sleepRange(g.inputLo, g.inputHi) }
func (g *Guard) PagePause()  { g.sleepRange(g.pageLo, g.pageHi) }
func (g *Guard) CommPause()   { g.sleepRange(g.commLo, g.commHi) }
func (g *Guard) Custom(lo, hi float64) { g.sleepRange(lo, hi) }

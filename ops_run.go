package main

// ops_run.go：在一次连接内顺序执行 steps，避免跨进程丢 tab。

import "fmt"

func runSequence(b *Browser, g *Guard, l *Layout, c *Cfg, p map[string]interface{}) interface{} {
	onError := "stop"
	if s, ok := p["on_error"].(string); ok && s != "" {
		onError = s
	}
	steps := toIfaces(p["steps"])
	hs := buildHandlers()

	results := []interface{}{}
	for _, raw := range steps {
		sm, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		capName, _ := sm["cap"].(string)
		params := map[string]interface{}{}
		if pr, ok := sm["params"].(map[string]interface{}); ok {
			params = pr
		}

		if capName == "run" {
			results = append(results, map[string]interface{}{
				"cap": capName, "ok": false, "error": "run 不可嵌套"})
			if onError == "stop" {
				break
			}
			continue
		}
		h, exists := hs[capName]
		if !exists {
			results = append(results, map[string]interface{}{
				"cap": capName, "ok": false, "error": "未知能力: " + capName})
			if onError == "stop" {
				break
			}
			continue
		}

		data, err := safeCall(func() interface{} {
			return h(b, g, l, c, params)
		})
		if err != nil {
			results = append(results, map[string]interface{}{
				"cap": capName, "ok": false, "error": err.Error()})
			if onError == "stop" {
				break
			}
			continue
		}
		results = append(results, map[string]interface{}{
			"cap": capName, "ok": true, "data": data})
	}
	return map[string]interface{}{"results": results}
}

func safeCall(f func() interface{}) (data interface{}, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%v", r)
		}
	}()
	return f(), nil
}

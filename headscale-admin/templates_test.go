package main

import (
	"bytes"
	"html/template"
	"path/filepath"
	"strings"
	"testing"
)

// loadTemplates 用应用同一套模板函数解析全部模板。
func loadTemplates(t *testing.T) *template.Template {
	t.Helper()
	tmpl, err := template.New("").Funcs(templateFuncs("test")).ParseGlob(filepath.Join("templates", "*.html"))
	if err != nil {
		t.Fatalf("模板解析失败: %v", err)
	}
	return tmpl
}

// TestTemplatesParse 验证模板全部能解析。
//
// 模板里写错一个函数名或字段名，ParseGlob 就会失败，程序启动时直接退出
// ——这种错必须在测试里兜住，否则只能等部署到机器上才发现。
func TestTemplatesParse(t *testing.T) {
	tmpl := loadTemplates(t)
	for _, name := range []string{"ops", "dashboard", "nodes", "users", "keys", "network", "settings", "admins"} {
		if tmpl.Lookup(name) == nil {
			t.Errorf("缺少模板 %s", name)
		}
	}
}

// TestOpsPageRendersDerpCard 验证运维页能渲染出中继流量卡片。
func TestOpsPageRendersDerpCard(t *testing.T) {
	tmpl := loadTemplates(t)
	d := opsData{
		Derp: DerpSnapshot{
			Available: true,
			PID:       4242,
			Ports:     []int{18080},
			Conns:     2,
			RxBytes:   1048576,
			TxBytes:   2097152,
			Groups: []DerpGroup{
				{Label: "203.0.113.7", Conns: 1, RxBytes: 1048576, TxBytes: 2097152, RxRate: 12.5, TxRate: 25},
			},
			Updated: "12:34:56",
		},
	}
	page := Page{Title: "运维与监控", Active: "ops", Lang: "zh", Data: d, Year: 2026}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "ops", page); err != nil {
		t.Fatalf("渲染 ops 失败: %v", err)
	}
	html := buf.String()
	for _, want := range []string{`id="derpmon"`, "203.0.113.7", "18080", "4242"} {
		if !strings.Contains(html, want) {
			t.Errorf("渲染结果里没有 %q", want)
		}
	}
	// 口径那一行带 PID，PID 是数字：词条里的占位符是 %s，
	// 直接把 int 塞进去会渲染成 %!s(int=4242)。
	if !strings.Contains(html, "headscale PID 4242") {
		t.Error("口径行没有正确渲染 PID")
	}
	if strings.Contains(html, "%!") {
		t.Error("渲染结果里有格式化失败的占位符")
	}
}

// TestOpsPageRendersDerpUnsupported 验证平台不支持时运维页给出提示，
// 而不是一片空白或直接报错。
func TestOpsPageRendersDerpUnsupported(t *testing.T) {
	tmpl := loadTemplates(t)
	d := opsData{Derp: DerpSnapshot{Unsupported: true, Groups: []DerpGroup{}}}
	page := Page{Title: "运维与监控", Active: "ops", Lang: "zh", Data: d, Year: 2026}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "ops", page); err != nil {
		t.Fatalf("渲染 ops 失败: %v", err)
	}
	html := buf.String()
	if !strings.Contains(html, `id="derpmon"`) {
		t.Error("渲染结果里没有中继流量卡片")
	}
	if !strings.Contains(html, "暂不支持") {
		t.Error("不支持时应当给出明确提示")
	}
}

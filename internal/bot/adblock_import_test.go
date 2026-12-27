package bot

import (
	"context"
	"strings"
	"testing"

	"github.com/w0ven/5gpn-next/internal/config"
)

func TestAdExtraImportPromptAndInput(t *testing.T) {
	b, tg, mgr := newTestBot(t)
	ctx := context.Background()
	b.screens[admin] = 50
	b.handle(ctx, press(50, "ad_extras"))
	found := false
	for _, c := range tg.take() {
		if c.method == "editMessageText" && strings.Contains(c.p.Get("reply_markup"), `"callback_data":"ad_extra_import"`) {
			if found {
				t.Fatal("附加列表页重复显示导入规则按钮")
			}
			found = true
		}
	}
	if !found {
		t.Fatal("附加列表页缺少导入规则按钮")
	}
	b.handle(ctx, press(50, "ad_extra_import"))
	if _, ok := b.pending[admin]; !ok {
		t.Fatal("导入按钮应等待用户发送链接")
	}
	if len(mgr.Cfg.AdBlock.CustomExtras) != 0 {
		t.Fatal("打开导入提示不应修改配置")
	}
}

func TestRedfruitLivesInsideAdExtras(t *testing.T) {
	b, tg, mgr := newTestBot(t)
	mgr.Cfg.AdBlock.RedfruitEnabled = true
	mgr.Cfg.AdBlock.RedfruitExtras = []config.CustomAdBlockExtra{{Key: "custom-red", Name: "红果去广告", URL: "https://example.com/redfruit.txt"}}
	mgr.Cfg.AdBlock.CustomExtras = nil
	mgr.Cfg.AdBlock.MergedExtras = nil
	mgr.Cfg.AdBlock.Extras = nil
	ctx := context.Background()
	b.screens[admin] = 50
	b.handle(ctx, press(50, "adblock"))
	for _, c := range tg.take() {
		if c.method == "editMessageText" && strings.Contains(c.p.Get("reply_markup"), `"callback_data":"redfruit"`) {
			t.Fatal("红果入口不应出现在广告拦截主页")
		}
	}
	b.handle(ctx, press(50, "ad_extras"))
	calls := tg.take()
	found := false
	for _, c := range calls {
		if c.method == "editMessageText" && strings.Contains(c.p.Get("reply_markup"), `"callback_data":"redfruit_toggle"`) {
			found = true
		}
	}
	if !found {
		t.Fatal("附加规则页缺少红果开关")
	}
	redfruitButtons := strings.Count(callsMarkup(calls), `"callback_data":"redfruit_toggle"`)
	if redfruitButtons != 1 {
		t.Fatalf("附加规则页红果按钮数=%d，want 1", redfruitButtons)
	}
	b.handle(ctx, press(50, "redfruit_import"))
	if pending, ok := b.pending[admin]; !ok || pending != "redfruit_import" {
		t.Fatalf("红果导入应等待规则链接，pending=%q ok=%v", pending, ok)
	}
	foundPrompt := false
	for _, c := range tg.take() {
		if strings.Contains(c.p.Get("text"), "导入红果规则") {
			foundPrompt = true
		}
	}
	if !foundPrompt {
		t.Fatal("红果导入提示没有显示")
	}
}

func callsMarkup(calls []tgCall) string {
	var all strings.Builder
	for _, c := range calls {
		all.WriteString(c.p.Get("reply_markup"))
	}
	return all.String()
}

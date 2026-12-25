package bot

import (
	"context"
	"strings"
	"testing"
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

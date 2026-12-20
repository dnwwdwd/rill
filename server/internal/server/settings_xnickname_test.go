package server

import "testing"

func TestSettingsXNicknameDefaultAndPatch(t *testing.T) {
	app, client := newTestApp(t, true)
	client.login()

	var settings Settings
	client.decode("GET", "/api/v1/settings", nil, false, 200, &settings)
	if settings.Reader.XNickname == nil || *settings.Reader.XNickname {
		t.Fatalf("x_nickname should default to off: %+v", settings.Reader)
	}

	client.decode("PATCH", "/api/v1/settings", map[string]any{
		"reader": map[string]any{"x_nickname": true},
	}, true, 200, &settings)
	if settings.Reader.XNickname == nil || !*settings.Reader.XNickname {
		t.Fatalf("x_nickname patch true not applied: %+v", settings.Reader)
	}

	// 存量 JSON（无 x_nickname 字段）读取后归一化为关闭（REQ-059 默认用户名）。
	if err := app.writeSetting(app.ctx, "app_settings", `{"reader":{"font_size":16}}`); err != nil {
		t.Fatal(err)
	}
	client.decode("GET", "/api/v1/settings", nil, false, 200, &settings)
	if settings.Reader.XNickname == nil || *settings.Reader.XNickname {
		t.Fatalf("legacy settings should normalize x_nickname to false: %+v", settings.Reader)
	}
}

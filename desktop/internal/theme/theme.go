package theme

import (
	"hash/fnv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// AccentPreset describes a selectable Rill accent color theme.
type AccentPreset struct {
	ID    string
	Label string
	Hex   string
}

// AccentPresets lists all 12 Rill accent presets in display order.
var AccentPresets = []AccentPreset{
	{ID: "blue", Label: "品牌蓝", Hex: "#0071E3"},
	{ID: "indigo", Label: "靛青", Hex: "#4338CA"},
	{ID: "teal", Label: "青绿", Hex: "#0F766E"},
	{ID: "green", Label: "松绿", Hex: "#057A40"},
	{ID: "cyan", Label: "湖蓝", Hex: "#0E7490"},
	{ID: "purple", Label: "紫罗兰", Hex: "#7C3AED"},
	{ID: "pink", Label: "洋红", Hex: "#BE185D"},
	{ID: "rose", Label: "玫瑰", Hex: "#BE123C"},
	{ID: "red", Label: "朱砂", Hex: "#DC2626"},
	{ID: "orange", Label: "赤橙", Hex: "#C2410C"},
	{ID: "amber", Label: "琥珀", Hex: "#B45309"},
	{ID: "slate", Label: "岩灰", Hex: "#475569"},
}

// Tokens holds Rill's paper-inspired design tokens for a given appearance and accent.
type Tokens struct {
	Dark       bool
	AccentID   string
	Paper      ui.Color
	Paper2     ui.Color
	Paper3     ui.Color
	Surface    ui.Color
	Surface2   ui.Color
	Ink        ui.Color
	Ink2       ui.Color
	Muted      ui.Color
	Line       ui.Color
	LineStrong ui.Color
	Accent     ui.Color
	Accent2    ui.Color
	Accent3    ui.Color
	AccentSoft ui.Color
	AccentWash ui.Color
	OnAccent   ui.Color
	Unread     ui.Color
	OK         ui.Color
	OKSoft     ui.Color
	Warn       ui.Color
	WarnSoft   ui.Color
	Danger     ui.Color
	DangerSoft ui.Color
	Selection  ui.Color
	Focus      ui.Color
}

type accentPalette struct {
	accent, accent2, accent3, soft, wash, onAccent, unread string
}

var lightAccents = map[string]accentPalette{
	"blue":   {"#0071E3", "#0062CC", "#0A84FF", "#EBF3FE", "#F5F9FF", "#FFFFFF", "#0071E3"},
	"green":  {"#057A40", "#046B38", "#07C160", "#E4F8EC", "#F1FBF5", "#FFFFFF", "#07C160"},
	"teal":   {"#0F766E", "#115E59", "#14B8A6", "#E6FAF7", "#F0FDFA", "#FFFFFF", "#14B8A6"},
	"indigo": {"#4338CA", "#3730A3", "#6366F1", "#E9E9FF", "#F3F3FF", "#FFFFFF", "#6366F1"},
	"purple": {"#7C3AED", "#6D28D9", "#8B5CF6", "#F1EAFE", "#F8F4FF", "#FFFFFF", "#8B5CF6"},
	"pink":   {"#BE185D", "#9D174D", "#EC4899", "#FDEAF3", "#FEF2F8", "#FFFFFF", "#EC4899"},
	"amber":  {"#B45309", "#92400E", "#F59E0B", "#FDF0D9", "#FFFAEB", "#FFFFFF", "#F59E0B"},
	"orange": {"#C2410C", "#9A3412", "#F97316", "#FFEDD5", "#FFF7ED", "#FFFFFF", "#F97316"},
	"rose":   {"#BE123C", "#9F1239", "#F43F5E", "#FFE4E6", "#FFF1F2", "#FFFFFF", "#F43F5E"},
	"red":    {"#DC2626", "#B91C1C", "#EF4444", "#FEE2E2", "#FEF2F2", "#FFFFFF", "#EF4444"},
	"cyan":   {"#0E7490", "#155E75", "#06B6D4", "#CFFAFE", "#ECFEFF", "#FFFFFF", "#06B6D4"},
	"slate":  {"#475569", "#334155", "#64748B", "#E2E8F0", "#F1F5F9", "#FFFFFF", "#64748B"},
}

var darkAccents = map[string]accentPalette{
	"blue":   {"#2997FF", "#64D2FF", "#0A84FF", "#162A45", "#111D30", "#0A101A", "#2997FF"},
	"green":  {"#7EE8A8", "#A7F3C6", "#07C160", "#123323", "#0E2418", "#06130C", "#2EE879"},
	"teal":   {"#5EEAD4", "#99F6E4", "#2DD4BF", "#0F2E2A", "#0A201D", "#062B26", "#2DD4BF"},
	"indigo": {"#A5B4FC", "#C7D2FE", "#818CF8", "#1E1F4D", "#14152F", "#0F1210", "#818CF8"},
	"purple": {"#C4B5FD", "#DDD6FE", "#8B5CF6", "#2A1B3D", "#1C1329", "#0F1210", "#A78BFA"},
	"pink":   {"#F9A8D4", "#FBCFE8", "#F472B6", "#3D1230", "#2A0C21", "#0F1210", "#F472B6"},
	"amber":  {"#FCD34D", "#FDE68A", "#FBBF24", "#3C2A08", "#291C05", "#291C05", "#FBBF24"},
	"orange": {"#FDBA74", "#FED7AA", "#F97316", "#3B2415", "#24160E", "#0F1210", "#FB923C"},
	"rose":   {"#FDA4AF", "#FECDD3", "#F43F5E", "#3B1520", "#241016", "#0F1210", "#FB7185"},
	"red":    {"#FCA5A5", "#FECACA", "#EF4444", "#3D1414", "#2A0F0F", "#0F1210", "#F87171"},
	"cyan":   {"#67E8F9", "#A5F3FC", "#22D3EE", "#0C2C33", "#071E23", "#062A30", "#22D3EE"},
	"slate":  {"#94A3B8", "#CBD5E1", "#64748B", "#1E293B", "#141D2C", "#0F172A", "#94A3B8"},
}

// NormalizeAccent returns a known Rill accent ID, falling back to "blue".
func NormalizeAccent(accent string) string {
	key := strings.ToLower(strings.TrimSpace(accent))
	if _, ok := lightAccents[key]; ok {
		return key
	}
	return "blue"
}

// PaletteTokens returns Rill's color tokens for dark mode and accent ID.
func PaletteTokens(dark bool, accent string) Tokens {
	id := NormalizeAccent(accent)
	if dark {
		ap := darkAccents[id]
		ac := ui.Hex(ap.accent)
		return Tokens{
			Dark:       true,
			AccentID:   id,
			Paper:      ui.Hex("#111113"),
			Paper2:     ui.Hex("#161618"),
			Paper3:     ui.Hex("#1C1C1E"),
			Surface:    ui.Hex("#1C1C1E"),
			Surface2:   ui.Hex("#242426"),
			Ink:        ui.Hex("#F5F5F7"),
			Ink2:       ui.Hex("#C7C7CC"),
			Muted:      ui.Hex("#8E8E93"),
			Line:       ui.Hex("#2C2C2E"),
			LineStrong: ui.Hex("#3A3A3C"),
			Accent:     ac,
			Accent2:    ui.Hex(ap.accent2),
			Accent3:    ui.Hex(ap.accent3),
			AccentSoft: ui.Hex(ap.soft),
			AccentWash: ui.Hex(ap.wash),
			OnAccent:   ui.Hex(ap.onAccent),
			Unread:     ui.Hex(ap.unread),
			OK:         ui.Hex("#7DB08D"),
			OKSoft:     ui.Hex("#1B2A1F"),
			Warn:       ui.Hex("#DDAD69"),
			WarnSoft:   ui.Hex("#302518"),
			Danger:     ui.Hex("#EF8C78"),
			DangerSoft: ui.Hex("#321D18"),
			Selection:  ac.Alpha(0.24),
			Focus:      ac.Alpha(0.72),
		}
	}

	ap := lightAccents[id]
	ac := ui.Hex(ap.accent)
	return Tokens{
		Dark:       false,
		AccentID:   id,
		Paper:      ui.Hex("#F5F5F7"),
		Paper2:     ui.Hex("#FAFAFC"),
		Paper3:     ui.Hex("#F0F0F2"),
		Surface:    ui.Hex("#FFFFFF"),
		Surface2:   ui.Hex("#F5F5F7"),
		Ink:        ui.Hex("#181818"),
		Ink2:       ui.Hex("#3A3A3C"),
		Muted:      ui.Hex("#6A6A6A"),
		Line:       ui.Hex("#E5E5EA"),
		LineStrong: ui.Hex("#D1D1D6"),
		Accent:     ac,
		Accent2:    ui.Hex(ap.accent2),
		Accent3:    ui.Hex(ap.accent3),
		AccentSoft: ui.Hex(ap.soft),
		AccentWash: ui.Hex(ap.wash),
		OnAccent:   ui.Hex(ap.onAccent),
		Unread:     ui.Hex(ap.unread),
		OK:         ui.Hex("#2F6A4C"),
		OKSoft:     ui.Hex("#E5EFE9"),
		Warn:       ui.Hex("#8A641F"),
		WarnSoft:   ui.Hex("#F4EEDF"),
		Danger:     ui.Hex("#A33A2E"),
		DangerSoft: ui.Hex("#F6E7E2"),
		Selection:  ac.Alpha(0.18),
		Focus:      ac.Alpha(0.55),
	}
}

// Build constructs a MyGo/Onevra ui.Theme paired with Rill Tokens, respecting
// desktop accessibility preferences (HighContrast and TextScale).
func Build(dark bool, accent string, prefs ui.Preferences) (*ui.Theme, Tokens) {
	tok := PaletteTokens(dark, accent)
	var t *ui.Theme
	if dark {
		t = ui.DarkTheme()
		t.Dark = true
	} else {
		t = ui.LightTheme()
		t.Dark = false
	}

	t.Background = tok.Paper2
	t.Surface = tok.Surface
	t.SurfaceHover = tok.Paper3
	if dark {
		t.SurfacePressed = tok.Surface.Mix(ui.RGB(255, 255, 255), 0.10)
	} else {
		t.SurfacePressed = tok.Line
	}
	t.Border = tok.Line
	t.Text = tok.Ink
	t.TextMuted = tok.Muted
	t.Accent = tok.Accent
	t.AccentHover = tok.Accent2
	if dark {
		t.AccentPressed = tok.Accent.Mix(ui.RGB(0, 0, 0), 0.14)
	} else {
		t.AccentPressed = tok.Accent.Mix(ui.RGB(0, 0, 0), 0.18)
	}
	t.AccentText = tok.OnAccent
	t.InactiveAccent = tok.Accent.Alpha(0.65)
	t.Danger = tok.Danger
	t.Warning = tok.Warn
	t.Success = tok.OK
	t.Selection = tok.Selection
	t.Focus = tok.Focus
	t.Scrollbar = tok.Ink.Alpha(0.28)
	t.Radius = 8

	if prefs.HighContrast {
		t.Border = t.Border.Mix(t.Text, 0.45)
		t.TextMuted = t.TextMuted.Mix(t.Text, 0.4)
		t.Focus.A = 255
		t.Scrollbar = t.Scrollbar.Alpha(1.6)
		tok.Line = t.Border
		tok.Muted = t.TextMuted
	}
	if s := prefs.TextScale; s > 0 && s != 1 {
		t.FontSize *= s
	}
	return t, tok
}

// SourceIconColor returns a muted editorial badge color for fallback source monograms.
func SourceIconColor(name, kind string) ui.Color {
	switch strings.ToLower(kind) {
	case "wechat":
		return ui.Hex("#2F6A4C")
	case "x":
		return ui.Hex("#2C353D")
	}
	palette := []string{
		"#4C5EE8", "#2F6A4C", "#0E7490", "#7C3AED", "#B45309", "#A33A2E", "#475569",
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	return ui.Hex(palette[int(h.Sum32())%len(palette)])
}

// SourceMonogram extracts up to 1 uppercase rune for fallback source icons.
func SourceMonogram(name string) string {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "R"
	}
	r, _ := utf8.DecodeRuneInString(trimmed)
	return strings.ToUpper(string(r))
}

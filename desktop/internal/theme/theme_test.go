package theme

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestBuildAllAccentsLightAndDark(t *testing.T) {
	for _, preset := range AccentPresets {
		for _, dark := range []bool{false, true} {
			uiTheme, tok := Build(dark, preset.ID, ui.Preferences{TextScale: 1.1, HighContrast: true})
			if uiTheme.Dark != dark {
				t.Fatalf("preset %s dark=%v: theme.Dark=%v", preset.ID, dark, uiTheme.Dark)
			}
			if tok.AccentID != preset.ID {
				t.Fatalf("expected AccentID %s, got %s", preset.ID, tok.AccentID)
			}
			if uiTheme.Accent == (ui.Color{}) || uiTheme.Background == (ui.Color{}) {
				t.Fatalf("preset %s dark=%v has zero core colors", preset.ID, dark)
			}
		}
	}
}

func TestNormalizeAccentFallbackAndMonogram(t *testing.T) {
	if got := NormalizeAccent("unknown-color"); got != "blue" {
		t.Fatalf("expected fallback blue, got %q", got)
	}
	if got := SourceMonogram("少数派"); got != "少" {
		t.Fatalf("expected 少, got %q", got)
	}
	if got := SourceMonogram("  "); got != "R" {
		t.Fatalf("expected R, got %q", got)
	}
}

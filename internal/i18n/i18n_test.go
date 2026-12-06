package i18n

import "testing"

func TestLanguageSwitching(t *testing.T) {
	if got := Apply("en"); got != LangEN {
		t.Fatalf("expected en, got %s", got)
	}
	if T().SettingsTitle != "Settings" || T().Quit != "Quit" {
		t.Fatalf("unexpected EN strings: %+v", T())
	}

	if got := Apply("pt"); got != LangPT {
		t.Fatalf("expected pt, got %s", got)
	}
	if T().SettingsTitle != "Configurações" || T().Quit != "Sair" {
		t.Fatalf("unexpected PT strings: %+v", T())
	}

	// Restore auto detection
	Apply("auto")
}

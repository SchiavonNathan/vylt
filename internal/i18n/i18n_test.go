package i18n

import (
	"reflect"
	"testing"
	"unicode"
)

func TestLanguageSwitching(t *testing.T) {
	if got := Apply("en"); got != LangEN {
		t.Fatalf("expected en, got %s", got)
	}
	if T().SettingsTitle != "Settings" || T().Quit != "Quit" ||
		T().GitHubSetupTitle != "Connect GitHub account" || T().GitHubDisconnect != "Disconnect" ||
		T().StudyAmbientLabel != "Ambient sound" || T().ProfileSubmenu != "Taskbar profiles" ||
		T().HotkeyCycleProfileLabel != "Cycle taskbar profile" ||
		T().DevModeLabel != "Developer Mode" || T().ProfileDev != "Dev (GitHub + Study)" ||
		T().GitHubWidgetLabel != "GitHub Bar" || T().GitHubCIToastPassTitle != "GitHub CI passed" ||
		T().StudyTabFocus != "Focus" || T().StudyTabTasks != "Tasks" || T().StudyTabOptions != "Options" ||
		T().StudyCustomDurationsTitle != "Custom durations" || T().StudyBehaviorTitle != "Behavior" {
		t.Fatalf("unexpected EN strings: %+v", T())
	}

	if got := Apply("pt"); got != LangPT {
		t.Fatalf("expected pt, got %s", got)
	}
	if T().SettingsTitle != "Configurações" || T().Quit != "Sair" ||
		T().GitHubSetupTitle != "Conectar conta GitHub" || T().GitHubDisconnect != "Desconectar" ||
		T().StudyAmbientLabel != "Som ambiente" || T().ProfileSubmenu != "Perfis da barra" ||
		T().HotkeyCycleProfileLabel != "Alternar perfil da barra" ||
		T().DevModeLabel != "Modo Desenvolvedor" || T().ProfileDev != "Dev (GitHub + Estudos)" ||
		T().GitHubWidgetLabel != "Barra do GitHub" || T().GitHubCIToastPassTitle != "CI passou no GitHub" ||
		T().StudyTabFocus != "Foco" || T().StudyTabTasks != "Tarefas" || T().StudyTabOptions != "Ajustes" ||
		T().StudyCustomDurationsTitle != "Duração customizada" || T().StudyBehaviorTitle != "Comportamento" {
		t.Fatalf("unexpected PT strings: %+v", T())
	}

	// Restore auto detection
	Apply("auto")
}

func TestLangDisplayAcceptsUnderscoreCodes(t *testing.T) {
	for _, code := range []string{"pt", "pt-br", "pt_br", "PT_BR"} {
		if got := LangDisplay(code); got != "PT-BR" {
			t.Errorf("LangDisplay(%q) = %q, want PT-BR", code, got)
		}
	}
	for _, code := range []string{"en", "en-us", "en_us", "EN_US"} {
		if got := LangDisplay(code); got != "EN" {
			t.Errorf("LangDisplay(%q) = %q, want EN", code, got)
		}
	}
}

func TestAllStringsStartUppercase(t *testing.T) {
	bundles := map[string]Strings{
		"pt": ptStrings,
		"en": enStrings,
	}
	for name, b := range bundles {
		v := reflect.ValueOf(b)
		typ := v.Type()
		for i := 0; i < v.NumField(); i++ {
			s := v.Field(i).String()
			runes := []rune(s)
			if len(runes) == 0 {
				t.Errorf("[%s] field %s must not be empty", name, typ.Field(i).Name)
				continue
			}
			if unicode.IsLetter(runes[0]) && !unicode.IsUpper(runes[0]) {
				t.Errorf("[%s] field %s=%q must start with uppercase", name, typ.Field(i).Name, s)
			}
		}
	}
}

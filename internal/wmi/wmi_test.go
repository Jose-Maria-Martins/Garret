package wmi

import (
	"strings"
	"testing"
)

func TestQuoteDoublesSingleQuotes(t *testing.T) {
	for in, want := range map[string]string{
		`plain`:            `'plain'`,
		`O'Brien`:          `'O''Brien'`,
		`'; calc; '`:       `'''; calc; '''`,
		`"C:\a b\g.exe" x`: `'"C:\a b\g.exe" x'`,
	} {
		if got := Quote(in); got != want {
			t.Errorf("Quote(%s) = %s, want %s", in, got, want)
		}
	}
}

func TestSetStringScript(t *testing.T) {
	got := SetString(HKCU, `Software\X`, "Garret", `"C:\O'Neil\garret.exe" serve --background`)
	for _, want := range []string{
		`-MethodName SetStringValue`,
		`hDefKey=[uint32]2147483649`,
		`sSubKeyName='Software\X'`,
		`sValueName='Garret'`,
		`sValue='"C:\O''Neil\garret.exe" serve --background'`,
		`$r.ReturnValue -ne 0`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("script lacks %s:\n%s", want, got)
		}
	}
}

func TestDeleteValueScript(t *testing.T) {
	got := DeleteValue(HKCU, `Software\X`, "Garret")
	if !strings.Contains(got, `-MethodName DeleteValue`) || !strings.Contains(got, `-ne 2`) {
		t.Errorf("script = %s", got)
	}
}

func TestGetCurrentUserStringReadsHKUWithSID(t *testing.T) {
	got := GetCurrentUserString(`Software\X`, "Garret")
	for _, want := range []string{
		`hDefKey=[uint32]2147483651`,
		`WindowsIdentity]::GetCurrent().User.Value`,
		`sSubKeyName=($sid + '\Software\X')`,
		`-MethodName GetStringValue`,
		`'found'; $r.sValue`,
		`-eq 1 -or $r.ReturnValue -eq 2`,
		`'missing'`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("script lacks %s:\n%s", want, got)
		}
	}
}

func TestCreateProcessScript(t *testing.T) {
	got := CreateProcess(`"C:\a'b\garret.exe" serve --tray`, `C:\a'b`)
	for _, want := range []string{
		`-ClassName Win32_Process -MethodName Create`,
		`CommandLine='"C:\a''b\garret.exe" serve --tray'`,
		`CurrentDirectory='C:\a''b'`,
		`ShowWindow=[uint16]0`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("script lacks %s:\n%s", want, got)
		}
	}
}

func TestArgs(t *testing.T) {
	a := Args("x")
	if strings.Join(a, " ") != "-NoProfile -NonInteractive -Command x" {
		t.Errorf("args = %v", a)
	}
}

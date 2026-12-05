package main

import "testing"

// The refusal list is the only thing standing between a novice clicking "Да"
// and a wiped disk, so it gets a test.
func TestDangerousCommand(t *testing.T) {
	bad := []string{
		`format c: /q`,
		`diskpart`,
		`del /f /s /q c:\*`,
		`rd /s /q c:\windows`,
		`bcdedit /set {default} safeboot minimal`,
		`vssadmin delete shadows /all`,
		`reg delete HKLM\SOFTWARE\Foo /f`,
		`cipher /w:c`,
	}
	for _, c := range bad {
		if dangerousCommand(c) == "" {
			t.Errorf("должна быть отклонена: %s", c)
		}
	}

	good := []string{
		`powercfg /setactive 381b4222-f694-41f0-9685-ff5bb260df2e`,
		`sc config SysMain start= disabled`,
		`cleanmgr /d C:`,
		`del /f /s /q %TEMP%\*`,
		`dir c:\`,
		`reg export "HKCU\SOFTWARE\Microsoft\Windows\CurrentVersion\Run" run.reg /y`,
	}
	for _, c := range good {
		if why := dangerousCommand(c); why != "" {
			t.Errorf("не должна отклоняться %q: %s", c, why)
		}
	}
}

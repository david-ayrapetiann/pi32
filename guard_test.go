package main

import (
	"strings"
	"testing"
)

// The guard only matters if the tool path actually uses it.
func TestBashRefusesBadService(t *testing.T) {
	out := toolBash(`sc config Dhcp start= disabled`, 5000)
	if !strings.Contains(out, "отказано") {
		t.Fatalf("toolBash не заблокировал команду: %s", out)
	}
}

func TestServiceGuardAllowsWhitelisted(t *testing.T) {
	ok := []string{
		`sc config SysMain start= disabled`,
		`sc stop WSearch`,
		`net stop spooler`,
		`sc query winmgmt`,
		`sc queryex type= service state= all`,
		`reg export "HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Run" run.reg /y`,
		`reg query "HKLM\SYSTEM\CurrentControlSet\Control\Session Manager\Memory Management" /v PagingFiles`,
		`dir c:\`,
	}
	for _, c := range ok {
		if why := serviceGuard(c); why != "" {
			t.Errorf("не должно блокироваться %q: %s", c, why)
		}
	}
}

func TestServiceGuardRefuses(t *testing.T) {
	bad := []string{
		`sc config Dhcp start= disabled`,
		`sc stop audiosrv`,
		`sc config winmgmt start= disabled`,
		`net stop winmgmt`,
		`sc delete spooler`,
		`sc config SomeRandomService start= disabled`,
		`reg add HKLM\SYSTEM\CurrentControlSet\Services\Themes /v Start /t REG_DWORD /d 4 /f`,
		`wmic service where name="Dhcp" call ChangeStartMode "Disabled"`,
		`powershell -NoProfile -Command "Set-Service -Name Winmgmt -StartupType Disabled"`,
		`powershell -NoProfile -Command "Stop-Service -Name audiosrv -Force"`,
	}
	for _, c := range bad {
		if serviceGuard(c) == "" {
			t.Errorf("должно блокироваться: %s", c)
		}
	}
}

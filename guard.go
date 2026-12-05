package main

// Service guard: turning off the wrong service is the classic way to kill a
// Windows 7 install from a "just disable it" instruction. The skill says which
// services are safe, but a prompt is not enforcement, so the list lives here.

import (
	"regexp"
	"strings"
)

// safeToDisable: turning these off cannot break the OS. Anything else is refused.
var safeToDisable = map[string]bool{
	"sysmain":           true, // Superfetch, alias of the same service
	"superfetch":        true,
	"wsearch":           true, // Windows Search indexing
	"spooler":           true, // print spooler, only if there is no printer
	"remoteregistry":    true,
	"homegrouplistener": true,
	"homegroupprovider": true,
	"fax":               true,
	"tabletinputservice": true,
	"wmpnetworksvc":      true,
}

// neverTouch is documentation for the refusal message: the reason a novice
// can understand.
var neverTouch = map[string]string{
	"winmgmt":              "без неё не работает управление системой и эта программа",
	"rpcss":                "ядро RPC, без него не запускается почти всё",
	"dnscache":             "DNS-клиент, интернет перестанет открываться",
	"dhcp":                 "DHCP-клиент, пропадёт сеть",
	"audiosrv":             "звук",
	"audioendpointbuilder": "звук",
	"plugplay":             "определение устройств, перестанут работать USB и мышь",
	"eventlog":             "журнал событий, диагностика станет невозможной",
	"wuauserv":             "обновления Windows",
	"windefend":            "антивирус",
	"bits":                 "фоновая загрузка обновлений",
	"cryptsvc":             "сертификаты, без них не работает HTTPS",
	"trustedinstaller":     "установка обновлений и программ",
	"seclogon":             "запуск программ от другого пользователя",
	"themes":               "оформление; отключать имеет смысл только через «Быстродействие», а не здесь",
}

var (
	reSc       = regexp.MustCompile(`(?i)\bsc(?:\.exe)?\s+(config|stop|delete)\s+([a-z0-9_.\-]+)`)
	reNet      = regexp.MustCompile(`(?i)\bnet\s+(stop)\s+([a-z0-9_.\-]+)`)
	reRegSvc   = regexp.MustCompile(`(?i)\\services\\([a-z0-9_.\-]+)`)
	reRegWrite = regexp.MustCompile(`(?i)\breg\s+(add|delete)\b`)
	rePsSvc    = regexp.MustCompile(`(?i)\b(set-service|stop-service)\b[^|;&]*?-name\s+['"]?([a-z0-9_.\-]+)`)
)

// serviceGuard returns a refusal reason, or "" when the command is allowed.
func serviceGuard(cmd string) string {
	if m := reSc.FindStringSubmatch(cmd); m != nil {
		action, name := strings.ToLower(m[1]), strings.ToLower(m[2])
		if action == "delete" {
			return "удаление службы «" + name + "» необратимо и не поддерживается"
		}
		return checkServiceName(action, name)
	}
	if m := reNet.FindStringSubmatch(cmd); m != nil {
		return checkServiceName("stop", strings.ToLower(m[2]))
	}
	if reRegWrite.MatchString(cmd) {
		if m := reRegSvc.FindStringSubmatch(cmd); m != nil {
			name := strings.ToLower(m[1])
			return checkServiceName("правка реестра", name)
		}
	}
	// Bypasses: wmic can change a start mode without ever touching sc.exe, and
	// PowerShell cmdlets do the same from a different name.
	low := strings.ToLower(cmd)
	if strings.Contains(low, "wmic") && strings.Contains(low, "service") && strings.Contains(low, "call") {
		return "управление службами через wmic в обход проверки"
	}
	if m := rePsSvc.FindStringSubmatch(cmd); m != nil {
		return checkServiceName("powershell", strings.ToLower(m[2]))
	}
	return ""
}

func checkServiceName(action, name string) string {
	if why, ok := neverTouch[name]; ok {
		return "службу «" + name + "» отключать нельзя: " + why
	}
	if safeToDisable[name] {
		return ""
	}
	return "служба «" + name + "» не входит в список безопасных для отключения (" + action + ")"
}

package main

// Diagnostics for people who are not computer people: collect the few facts
// that explain 90% of "the old laptop is slow", then let the model explain
// them in plain language and propose one step at a time.
//
// Constraints that shaped this table: every probe must run on Windows 7
// without extra software, every command must survive cmd.exe quoting (no
// inner quotes, no pipes), and child output is read as UTF-8 thanks to
// `chcp 65001` in the wrapper.

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

type probeCmd struct {
	label    string
	primary  string
	fallback string
	seconds  int
}

var diagProbes = []probeCmd{
	{"Система", `systeminfo`, "", 45},
	{"Память и диски", `wmic logicaldisk get DeviceID,FileSystem,FreeSpace,Size /format:list`, `dir c:\ /-c`, 25},
	{"Модель диска", `wmic diskdrive get Model,Status /format:list`, "", 20},
	{"Файл подкачки", `wmic pagefile get AllocatedBaseSize,CurrentUsage,PeakUsage /format:list`, "", 15},
	{"Автозагрузка", `reg query HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Run /s`, "", 10},
	{"Автозагрузка пользователя", `reg query HKCU\SOFTWARE\Microsoft\Windows\CurrentVersion\Run /s`, "", 10},
	{"Схема питания", `powercfg /getactivescheme`, "", 10},
	{"Процессы", `tasklist /fo table /nh`, "", 20},
}

func runQuiet(cmd string, seconds int) string {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(seconds)*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, "cmd", "/c", "chcp 65001 >nul & "+cmd)
	out, _ := c.CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		return ""
	}
	text := strings.TrimSpace(string(out))
	if text == "" || looksLikeMissingTool(text) {
		return ""
	}
	return text
}

func looksLikeMissingTool(s string) bool {
	low := strings.ToLower(s)
	for _, marker := range []string{
		"не является внутренней", "not recognized", "не удается найти", "unable to find",
		"access is denied", "отказано в доступе", "invalid syntax",
	} {
		if strings.Contains(low, marker) {
			return true
		}
	}
	return false
}

// collectFacts returns a compact, model-friendly fact sheet.
func collectFacts() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "каталог запуска: %s\n", mustGetwd())
	for _, p := range diagProbes {
		out := runQuiet(p.primary, p.seconds)
		if out == "" && p.fallback != "" {
			out = runQuiet(p.fallback, p.seconds)
		}
		if out == "" {
			continue
		}
		out = collapse(out)
		if p.label == "Память и диски" && strings.Contains(out, "<DIR>") {
			// dir fallback: keep only the tail, where the free-byte total is
			lines := strings.Split(out, "\n")
			if len(lines) > 6 {
				out = strings.Join(lines[len(lines)-6:], "\n")
			}
		}
		if p.label == "Система" {
			raw := out
			out = filterLines(out, []string{
				"OS Name", "OS Version", "System Manufacturer", "System Model", "System Type",
				"Processor(s)", "Total Physical Memory", "Available Physical Memory",
				"Virtual Memory", "System Locale", "Time Zone",
			})
			if cpu := nextLineAfter(raw, "Processor(s)"); cpu != "" {
				out += "\nCPU: " + strings.TrimPrefix(strings.TrimSpace(cpu), "[01]: ")
			}
		}
		limit := 1400
		if p.label == "Процессы" {
			limit = 900
		}
		fmt.Fprintf(&sb, "\n### %s\n%s\n", p.label, truncate(out, limit))
	}
	return sb.String()
}

func nextLineAfter(s, key string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if strings.Contains(l, key) && i+1 < len(lines) {
			return strings.TrimSpace(lines[i+1])
		}
	}
	return ""
}

func filterLines(s string, keeps []string) string {
	out := make([]string, 0, len(keeps))
	for _, l := range strings.Split(s, "\n") {
		for _, k := range keeps {
			if strings.Contains(l, k) {
				out = append(out, strings.TrimSpace(l))
				break
			}
		}
	}
	return strings.Join(out, "\n")
}

func collapse(s string) string {
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		l = strings.TrimRight(l, " \t\r")
		if strings.TrimSpace(l) == "" {
			continue
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}

const diagSystem = `Ты — спокойный помощник по старым компьютерам. К тебе пришёл человек,
который не разбирается в технике: у него ноутбук с Windows 7, всё тормозит.
Правила:
- говори простыми словами, без жаргона; если термин нужен, объясни в скобках;
- не пугай и не советуй покупать новый компьютер, пока не исчерпаны бесплатные шаги;
- каждый шаг — одно действие: точная команда через bash или точный путь в меню Windows;
- предупреждай, если после шага нужна перезагрузка;
- в конце спроси, стало ли лучше.`

func diagnosePrompt(facts string) string {
	return diagSystem + `

Вот что я собрал про этот компьютер:
` + facts + `

Сделай так:
1. Назови 2-3 самые вероятные причины тормозов именно по этим данным, а не по общим советам.
2. Дай план из 5 шагов, от самого безопасного к самому заметному.
3. Скажи, что на этой машине делать НЕ надо и почему.
4. Прежде чем что-то менять, спроси разрешение: каждую команду человек подтвердит отдельно.`
}

func cmdCheck(args []string) {
	dry := false
	for _, a := range args {
		if a == "--dry-run" {
			dry = true
		}
	}
	fmt.Println("собираю сведения о системе, это занимает до минуты...")
	facts := collectFacts()
	if dry {
		fmt.Println(facts)
		return
	}
	a := newAgent(loadConfig())
	a.reset()
	a.startSession(false)
	a.steps = 10      // a diagnosis is a plan, not an exploration
	a.ask = true      // every change is shown and confirmed before it runs
	fmt.Println()
	out, err := a.Turn(diagnosePrompt(facts))
	if err != nil {
		fmt.Println("error:", err.Error())
		return
	}
	fmt.Println()
	fmt.Println(out)
}

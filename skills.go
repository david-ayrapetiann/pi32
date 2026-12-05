package main

// Built-in skills shipped inside the exe, plus the hard stop list that keeps
// "с разрешения пользователя" from turning into "ой".

import (
	"embed"
	"os"
	"path/filepath"
	"strings"
)

//go:embed assets/skills/*.md
var builtinSkills embed.FS

// installBuiltinSkills copies the bundled skills into ~/.pi32/skills once.
// Existing files are never overwritten: the user may have edited them.
func installBuiltinSkills() {
	dir := filepath.Join(piDir(), "skills")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return
	}
	entries, err := builtinSkills.ReadDir("assets/skills")
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		dst := filepath.Join(dir, e.Name())
		if _, err := os.Stat(dst); err == nil {
			continue
		}
		b, err := builtinSkills.ReadFile("assets/skills/" + e.Name())
		if err != nil {
			continue
		}
		_ = os.WriteFile(dst, b, 0644)
	}
}

// dangerousCommand refuses commands no confirmation should approve. A novice
// clicking "Да" on a scary sentence is exactly the failure mode to design out.
func dangerousCommand(cmd string) string {
	norm := strings.ToLower(strings.Join(strings.Fields(cmd), " "))
	rules := []struct{ pat, why string }{
		{"format ", "форматирование диска"},
		{"diskpart", "разметка дисков"},
		{"del /f /s /q c:", "удаление содержимого системного диска"},
		{"del /s /q c:", "удаление содержимого системного диска"},
		{"rd /s /q c:", "удаление системного диска"},
		{"rmdir /s /q c:", "удаление системного диска"},
		{"bcdedit", "правка загрузчика"},
		{"vssadmin delete", "удаление теневых копий и точек восстановления"},
		{"cipher /w", "затирание свободного места"},
		{"takeown /f c:", "смена владельца системных файлов"},
		{"icacls c:", "смена прав на системный диск"},
		{"reg delete hklm", "удаление ветки реестра"},
		{"net user ", "изменение учётных записей"},
		{"attrib -s -h", "снятие системных атрибутов"},
		{"wmic product where", "массовое удаление MSI-пакетов"},
	}
	for _, r := range rules {
		if strings.Contains(norm, r.pat) {
			return r.why
		}
	}
	return ""
}

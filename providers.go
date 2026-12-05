package main

// Provider presets. "OAuth like modern agents" is replaced with the honest
// equivalent on a 32-bit Windows 7 box: pick a provider from a menu, the right
// key page opens in the browser, the key is pasted once and verified.

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Provider struct {
	ID     string
	Name   string
	URL    string
	Model  string
	KeyURL string
	Note   string
}

var providers = []Provider{
	{"opencode-go", "OpenCode Go — подписка $10/мес", ocGoURL, "deepseek-v4.1-flash", ocGoAuthURL, "ключ из Console, нужен активный Go/Go Plus"},
	{"opencode-zen", "OpenCode Zen — оплата по факту", "https://opencode.ai/zen/v1", "big-pickle", ocGoAuthURL, "там же ключ, есть бесплатные модели"},
	{"openrouter", "OpenRouter — сотни моделей", "https://openrouter.ai/api/v1", "openrouter/auto", "https://openrouter.ai/keys", "auto сам выберет модель"},
	{"openai", "OpenAI", "https://api.openai.com/v1", "gpt-4o-mini", "https://platform.openai.com/api-keys", ""},
	{"ollama", "Ollama на этом или соседнем ПК", "http://127.0.0.1:11434/v1", "qwen2.5-coder:7b", "", "ключ не нужен, интернет не нужен"},
	{"lmstudio", "LM Studio", "http://127.0.0.1:1234/v1", "local-model", "", "ключ не нужен"},
	{"custom", "Свой OpenAI-совместимый", "", "", "", "спрошу URL и модель"},
}

func providerByID(id string) (Provider, bool) {
	for _, p := range providers {
		if p.ID == id {
			return p, true
		}
	}
	return Provider{}, false
}

func askLine(prompt, def string) string {
	if def != "" {
		fmt.Printf("%s [%s]: ", prompt, def)
	} else {
		fmt.Printf("%s: ", prompt)
	}
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	line = strings.TrimSpace(line)
	if err != nil && line == "" {
		return def
	}
	if line == "" {
		return def
	}
	return line
}

// pickProvider shows the menu and returns the chosen preset.
func pickProvider() Provider {
	fmt.Println()
	fmt.Println("Выбери провайдера:")
	for i, p := range providers {
		fmt.Printf("  %d) %-42s %s\n", i+1, p.Name, p.Note)
	}
	fmt.Println()
	choice := askLine("Номер", "1")
	n, err := strconv.Atoi(choice)
	if err != nil || n < 1 || n > len(providers) {
		n = 1
	}
	p := providers[n-1]
	if p.ID == "custom" || p.URL == "" {
		p.URL = askLine("Base URL (например http://192.168.1.10:11434/v1)", "")
		p.Model = askLine("Модель", ocGoModel)
	}
	return p
}

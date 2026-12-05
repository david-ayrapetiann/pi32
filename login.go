package main

// Login, provider presets and the model picker.
// OpenCode Go needs three things beyond a key: the /zen/go/v1 base URL,
// an x-opencode-session header on every request, and its own user agent.

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"unsafe"
)

const (
	ocGoURL     = "https://opencode.ai/zen/go/v1"
	ocGoAuthURL = "https://opencode.ai/auth"
	ocGoModel   = "deepseek-v4.1-flash"
)

func cmdLogin(args []string) {
	fs := flag.NewFlagSet("login", flag.ExitOnError)
	id := fs.String("provider", "", "preset id: opencode-go, opencode-zen, openrouter, openai, ollama, lmstudio, custom")
	urlOverride := fs.String("url", "", "base URL override")
	modelOverride := fs.String("model", "", "model override")
	keyFlag := fs.String("key", "", "API key (non-interactive)")
	_ = fs.Parse(args)

	var p Provider
	if *id != "" {
		if v, ok := providerByID(*id); ok {
			p = v
		} else {
			fmt.Println("неизвестный провайдер:", *id)
			fmt.Println("доступные: " + providerIDs())
			os.Exit(1)
		}
	} else if *urlOverride == "" {
		p = pickProvider()
	} else {
		p = Provider{ID: "custom", Name: "custom", Model: ocGoModel}
	}
	if *urlOverride != "" {
		p.URL = *urlOverride
	}
	if *modelOverride != "" {
		p.Model = *modelOverride
	}
	if strings.TrimSpace(p.Model) == "" {
		p.Model = askLine("Модель", ocGoModel)
	}

	fmt.Println()
	fmt.Println("провайдер:", p.Name)
	fmt.Println("адрес:    ", p.URL)
	fmt.Println("модель:   ", p.Model)

	key := strings.TrimSpace(*keyFlag)
	if key == "" && p.ID != "ollama" && p.ID != "lmstudio" {
		if p.KeyURL != "" {
			fmt.Println()
			fmt.Println("сейчас откроется " + p.KeyURL)
			fmt.Println("войди, создай ключ, скопируй его и вставь сюда.")
			openBrowser(p.KeyURL)
		}
		var err error
		key, err = readPassword("API key (ввод не отображается): ")
		if err != nil || key == "" {
			fmt.Println("ключ не введён, отмена")
			os.Exit(1)
		}
	}

	cfg := Config{URL: strings.TrimRight(p.URL, "/"), Key: key, Model: p.Model}
	fmt.Print("проверяю... ")
	if err := probe(cfg); err != nil {
		fmt.Println("не получилось")
		fmt.Println()
		fmt.Println(strings.TrimSpace(err.Error()))
		fmt.Println()
		fmt.Println("что проверить:")
		fmt.Println("  - ключ из нужного workspace (для Go — где есть подписка Go/Go Plus);")
		fmt.Println("  - для Ollama: запущен ли ollama serve и совпадает ли порт 11434;")
		fmt.Println("  - не блокирует ли интернет антивирус или старый корневой сертификат (KB4474419).")
		os.Exit(1)
	}
	fmt.Println("ок")
	saveConfig(cfg)
	fmt.Println()
	fmt.Println("сохранено:", piDir()+`\config.json`)
	fmt.Println("дальше:  pi32 gui      — окно с кнопками")
	fmt.Println("         pi32 check    — проверить компьютер и ускорить")
	fmt.Println("         pi32 models   — список моделей провайдера")
}

func providerIDs() string {
	ids := make([]string, 0, len(providers))
	for _, p := range providers {
		ids = append(ids, p.ID)
	}
	return strings.Join(ids, ", ")
}

// probe sends the smallest possible request, because /models is public and
// proves nothing about the key.
func probe(cfg Config) error {
	a := newAgent(cfg)
	a.stream = false
	a.msgs = []Msg{{Role: "user", Content: "ping"}}
	_, err := a.chat()
	return err
}

func cmdModels() {
	cfg := loadConfig()
	req, _ := http.NewRequest("GET", cfg.URL+"/models", nil)
	req.Header.Set("Authorization", "Bearer "+cfg.Key)
	req.Header.Set("User-Agent", userAgent())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Println("error:", err.Error())
		os.Exit(1)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		fmt.Printf("HTTP %d: %s\n", resp.StatusCode, truncate(string(body), 500))
		os.Exit(1)
	}
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		fmt.Println(truncate(string(body), 800))
		return
	}
	for _, m := range out.Data {
		fmt.Println(m.ID)
	}
	fmt.Printf("\n%d моделей. Выбрать: pi32 -m <id>\n", len(out.Data))
}

func saveConfig(cfg Config) {
	_ = os.MkdirAll(piDir(), 0755)
	b, _ := json.MarshalIndent(cfg, "", "  ")
	_ = os.WriteFile(piDir()+`\config.json`, b, 0600)
}

func openBrowser(url string) {
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

// readPassword turns console echo off while the key is typed.
func readPassword(prompt string) (string, error) {
	getMode := k32.NewProc("GetConsoleMode")
	setMode := k32.NewProc("SetConsoleMode")
	h := syscall.Handle(os.Stdin.Fd())
	var mode uint32
	const enableEcho = 0x0004
	if r, _, _ := getMode.Call(uintptr(h), uintptr(unsafe.Pointer(&mode))); r != 0 {
		setMode.Call(uintptr(h), uintptr(mode&^enableEcho))
		defer setMode.Call(uintptr(h), uintptr(mode))
	}
	fmt.Print(prompt)
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	fmt.Println()
	return strings.TrimSpace(line), err
}

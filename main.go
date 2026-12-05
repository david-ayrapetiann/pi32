// pi32 - a minimal pi-like coding agent for 32-bit Windows 7.
// Single binary, no runtime, no dependencies beyond the OS.
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const version = "0.6.0"

// ---------- wire types (OpenAI-compatible) ----------

type ToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type Msg struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

type chatReq struct {
	Model    string          `json:"model"`
	Messages []Msg           `json:"messages"`
	Tools    json.RawMessage `json:"tools,omitempty"`
	Stream   bool            `json:"stream"`
}

type apiError struct {
	Message string `json:"message"`
}

type chatResp struct {
	Choices []struct {
		Message      Msg    `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Error *apiError `json:"error"`
}

var toolsJSON = json.RawMessage(`[
 {"type":"function","function":{"name":"read","description":"Read a text file from disk. Returns lines prefixed with their 1-based number.","parameters":{"type":"object","properties":{"path":{"type":"string","description":"File path, absolute or relative to the working directory"},"offset":{"type":"integer","description":"First line to return, 1-based"},"limit":{"type":"integer","description":"How many lines to return, default 2000"}},"required":["path"]}}},
 {"type":"function","function":{"name":"write","description":"Create or overwrite a file with the given content. Creates parent directories.","parameters":{"type":"object","properties":{"path":{"type":"string"},"content":{"type":"string"}},"required":["path","content"]}}},
 {"type":"function","function":{"name":"edit","description":"Replace one exact, unique occurrence of old text with new text in a file. Fails if old is missing or not unique.","parameters":{"type":"object","properties":{"path":{"type":"string"},"old":{"type":"string","description":"Exact text to replace, must be unique in the file"},"new":{"type":"string","description":"Replacement text"}},"required":["path","old","new"]}}},
 {"type":"function","function":{"name":"bash","description":"Run a shell command in the working directory and return its combined output. On Windows this is cmd.exe.","parameters":{"type":"object","properties":{"command":{"type":"string"},"timeout_ms":{"type":"integer","description":"Default 60000"}},"required":["command"]}}}
]`)

// ---------- config ----------

type Config struct {
	URL   string `json:"url"`
	Key   string `json:"key"`
	Model string `json:"model"`
}

func homeDir() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return h
}

func piDir() string { return filepath.Join(homeDir(), ".pi32") }

func loadConfig() Config {
	c := Config{}
	if b, err := os.ReadFile(filepath.Join(piDir(), "config.json")); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	// The saved file wins: a shell variable left over from another tool must
	// not silently repoint the agent at a provider the user never chose.
	if c.URL == "" {
		if v := os.Getenv("PI32_URL"); v != "" {
			c.URL = v
		} else if v := os.Getenv("OPENAI_BASE_URL"); v != "" {
			c.URL = v
		}
	}
	if c.Key == "" {
		if v := os.Getenv("PI32_KEY"); v != "" {
			c.Key = v
		} else if v := os.Getenv("OPENAI_API_KEY"); v != "" {
			c.Key = v
		}
	}
	if c.Model == "" {
		if v := os.Getenv("PI32_MODEL"); v != "" {
			c.Model = v
		}
	}
	if c.URL == "" {
		c.URL = "https://api.openai.com/v1"
	}
	if c.Model == "" {
		c.Model = "gpt-4o-mini"
	}
	c.URL = strings.TrimRight(c.URL, "/")
	return c
}

// ---------- agent ----------

type Agent struct {
	cfg      Config
	msgs     []Msg
	steps    int
	ask      bool
	print    bool
	stream   bool
	jsonMode bool
	sessID   string
	onDelta  func(string)
	onTool   func(name, result string)
	onConfirm func(what string) bool
	sessPath string
	reader   *bufio.Reader
	client   *http.Client
}

func userAgent() string { return "pi32/" + version }

func (a *Agent) headers(req *http.Request) {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", userAgent())
	// OpenCode Go rejects requests without a stable per-conversation id.
	req.Header.Set("x-opencode-session", a.sessID)
	if a.cfg.Key != "" {
		req.Header.Set("Authorization", "Bearer "+a.cfg.Key)
	}
}

func newAgent(cfg Config) *Agent {
	tr := &http.Transport{}
	if os.Getenv("PI32_INSECURE") == "1" {
		// shortcut: last resort for a Win7 box with a stale root store
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}
	return &Agent{
		cfg:    cfg,
		steps:  40,
		stream: true,
		sessID: fmt.Sprintf("%d-%d-pi32", time.Now().UnixNano(), os.Getpid()),
		reader: bufio.NewReader(os.Stdin),
		client: &http.Client{Timeout: 15 * time.Minute, Transport: tr},
	}
}

func (a *Agent) systemPrompt() string {
	cwd, _ := os.Getwd()
	var b strings.Builder
	b.WriteString("You are pi32, a coding agent running in a terminal on Windows. ")
	b.WriteString("Working directory: " + cwd + "\n")
	b.WriteString("Use the tools to inspect and change files and to run commands. ")
	b.WriteString("Read a file before editing it. Prefer edit over write for existing files. ")
	b.WriteString("Keep replies short: say what you did and what is next, not how you feel.\n")
	for _, p := range instructionFiles(cwd) {
		data, err := os.ReadFile(p)
		if err != nil || len(data) == 0 {
			continue
		}
		b.WriteString("\n# Instructions from " + p + "\n")
		b.WriteString(truncate(string(data), 20000))
		b.WriteString("\n")
	}
	if data, err := os.ReadFile(filepath.Join(piDir(), "SYSTEM.md")); err == nil {
		b.WriteString("\n# Extra instructions\n" + truncate(string(data), 20000) + "\n")
	}
	return b.String()
}

// instructionFiles returns AGENTS.md from cwd upward, nearest last.
func instructionFiles(cwd string) []string {
	var out []string
	dir := cwd
	for i := 0; i < 6; i++ {
		p := filepath.Join(dir, "AGENTS.md")
		if _, err := os.Stat(p); err == nil {
			out = append([]string{p}, out...)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return out
}

func (a *Agent) reset() {
	a.msgs = []Msg{{Role: "system", Content: a.systemPrompt()}}
}

// ---------- chat ----------

func (a *Agent) chat() (Msg, error) {
	body := chatReq{Model: a.cfg.Model, Messages: a.msgs, Tools: toolsJSON, Stream: a.stream}
	buf, err := json.Marshal(body)
	if err != nil {
		return Msg{}, err
	}
	req, err := http.NewRequest("POST", a.cfg.URL+"/chat/completions", bytes.NewReader(buf))
	if err != nil {
		return Msg{}, err
	}
	a.headers(req)
	resp, err := a.client.Do(req)
	if err != nil {
		return Msg{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4000))
		return Msg{}, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if a.stream && strings.Contains(resp.Header.Get("Content-Type"), "event-stream") {
		return a.readStream(resp.Body)
	}
	var out chatResp
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return Msg{}, err
	}
	if out.Error != nil {
		return Msg{}, errors.New(out.Error.Message)
	}
	if len(out.Choices) == 0 {
		return Msg{}, errors.New("empty response")
	}
	return out.Choices[0].Message, nil
}

type streamChunk struct {
	Choices []struct {
		Delta struct {
			Content   string `json:"content"`
			ToolCalls []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
	} `json:"choices"`
}

func (a *Agent) readStream(r io.Reader) (Msg, error) {
	var content strings.Builder
	calls := map[int]*ToolCall{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" || payload == "[DONE]" {
			continue
		}
		var ch streamChunk
		if err := json.Unmarshal([]byte(payload), &ch); err != nil {
			continue
		}
		for _, c := range ch.Choices {
			if c.Delta.Content != "" {
				content.WriteString(c.Delta.Content)
				if a.onDelta != nil {
					a.onDelta(c.Delta.Content)
				} else if !a.jsonMode {
					os.Stdout.WriteString(c.Delta.Content)
				}
			}
			for _, tc := range c.Delta.ToolCalls {
				cur, ok := calls[tc.Index]
				if !ok {
					cur = &ToolCall{Type: "function"}
					calls[tc.Index] = cur
				}
				if tc.ID != "" {
					cur.ID = tc.ID
				}
				if tc.Function.Name != "" {
					cur.Function.Name += tc.Function.Name
				}
				cur.Function.Arguments += tc.Function.Arguments
			}
		}
	}
	if err := sc.Err(); err != nil {
		return Msg{}, err
	}
	if content.Len() > 0 && !a.jsonMode {
		os.Stdout.WriteString("\n")
	}
	m := Msg{Role: "assistant", Content: content.String()}
	for i := 0; i < len(calls); i++ {
		if c, ok := calls[i]; ok {
			if c.ID == "" {
				c.ID = fmt.Sprintf("call_%d_%d", time.Now().UnixNano(), i)
			}
			m.ToolCalls = append(m.ToolCalls, *c)
		}
	}
	return m, nil
}

// ---------- turn loop ----------

func (a *Agent) Turn(task string) (string, error) {
	a.maybeCompact()
	a.append(Msg{Role: "user", Content: task})
	for i := 0; i < a.steps; i++ {
		reply, err := a.chat()
		if err != nil {
			return "", err
		}
		a.append(reply)
		if len(reply.ToolCalls) == 0 {
			return strings.TrimSpace(reply.Content), nil
		}
		for _, tc := range reply.ToolCalls {
			result := a.runTool(tc)
			if a.onTool != nil {
				a.onTool(tc.Function.Name, firstLine(result, 110))
			} else if !a.print {
				fmt.Fprintf(os.Stderr, "  [%s] %s\n", tc.Function.Name, firstLine(result, 110))
			}
			a.emit(map[string]interface{}{
				"type":   "tool",
				"name":   tc.Function.Name,
				"input":  tc.Function.Arguments,
				"result": firstLine(result, 400),
			})
			a.append(Msg{Role: "tool", ToolCallID: tc.ID, Content: result})
		}
	}
	return "", fmt.Errorf("stopped after %d tool loops; ask a narrower question", a.steps)
}

func (a *Agent) runTool(tc ToolCall) string {
	args := map[string]interface{}{}
	if err := json.Unmarshal([]byte(tc.Function.Arguments), &args); err != nil {
		return "error: arguments are not valid JSON: " + err.Error()
	}
	str := func(k string) string {
		if v, ok := args[k].(string); ok {
			return v
		}
		return ""
	}
	num := func(k string, def int) int {
		if v, ok := args[k].(float64); ok {
			return int(v)
		}
		return def
	}
	switch tc.Function.Name {
	case "read":
		return toolRead(str("path"), num("offset", 1), num("limit", 2000))
	case "write":
		if a.ask && !a.confirm("write " + str("path")) {
			return "denied by user"
		}
		return toolWrite(str("path"), str("content"))
	case "edit":
		if a.ask && !a.confirm("edit " + str("path")) {
			return "denied by user"
		}
		return toolEdit(str("path"), str("old"), str("new"))
	case "bash":
		if a.ask && !a.confirm("run: "+str("command")) {
			return "denied by user"
		}
		return toolBash(str("command"), num("timeout_ms", 60000))
	default:
		return "error: unknown tool " + tc.Function.Name
	}
}

func (a *Agent) confirm(what string) bool {
	if a.onConfirm != nil {
		return a.onConfirm(what)
	}
	fmt.Fprintf(os.Stderr, "\n  allow %s ? [y/N] ", what)
	line, err := a.reader.ReadString('\n')
	if err != nil {
		return false
	}
	line = strings.ToLower(strings.TrimSpace(line))
	return line == "y" || line == "yes"
}

// ---------- tools ----------

func toolRead(path string, offset, limit int) string {
	if path == "" {
		return "error: path is required"
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "error: " + err.Error()
	}
	text := strings.ReplaceAll(string(b), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if offset < 1 {
		offset = 1
	}
	if limit <= 0 {
		limit = 2000
	}
	end := offset - 1 + limit
	if end > len(lines) {
		end = len(lines)
	}
	if offset > len(lines) {
		return fmt.Sprintf("error: offset %d past end (%d lines)", offset, len(lines))
	}
	var sb strings.Builder
	for i := offset - 1; i < end; i++ {
		fmt.Fprintf(&sb, "%d| %s\n", i+1, lines[i])
	}
	if end < len(lines) {
		fmt.Fprintf(&sb, "... (%d lines total, continue with offset=%d)\n", len(lines), end+1)
	}
	return truncate(sb.String(), 64*1024)
}

func toolWrite(path, content string) string {
	if path == "" {
		return "error: path is required"
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return "error: " + err.Error()
		}
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		return "error: " + err.Error()
	}
	return fmt.Sprintf("wrote %d bytes to %s", len(content), path)
}

func toolEdit(path, oldText, newText string) string {
	if path == "" || oldText == "" {
		return "error: path and old are required"
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "error: " + err.Error()
	}
	s := string(b)
	n := strings.Count(s, oldText)
	if n == 0 && strings.Contains(s, "\r\n") && strings.Contains(oldText, "\n") {
		o := strings.ReplaceAll(oldText, "\n", "\r\n")
		if c := strings.Count(s, o); c > 0 {
			oldText, newText, n = o, strings.ReplaceAll(newText, "\n", "\r\n"), c
		}
	}
	if n == 0 {
		return "error: old text not found in " + path
	}
	if n > 1 {
		return fmt.Sprintf("error: old text matches %d places in %s, add surrounding context", n, path)
	}
	s = strings.Replace(s, oldText, newText, 1)
	if err := os.WriteFile(path, []byte(s), 0644); err != nil {
		return "error: " + err.Error()
	}
	return "patched " + path
}

func toolBash(command string, timeoutMs int) string {
	if command == "" {
		return "error: command is required"
	}
	if why := dangerousCommand(command); why != "" {
		return "отказано: команда похожа на " + why + ". pi32 такие команды не выполняет даже с подтверждением."
	}
	if why := serviceGuard(command); why != "" {
		return "отказано: " + why + ". Если это правда нужно — сделай вручную, pi32 такое не трогает."
	}
	if timeoutMs <= 0 {
		timeoutMs = 60000
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutMs)*time.Millisecond)
	defer cancel()
	c := exec.CommandContext(ctx, "cmd", "/c", "chcp 65001 >nul & "+command)
	out, err := c.CombinedOutput()
	text := string(out)
	if ctx.Err() == context.DeadlineExceeded {
		return truncate(text, 24000) + fmt.Sprintf("\nerror: timed out after %dms", timeoutMs)
	}
	if err != nil {
		text += "\nerror: " + err.Error()
	}
	if strings.TrimSpace(text) == "" {
		text = "(no output)"
	}
	return truncate(text, 24000)
}

// ---------- helpers ----------

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	head := n * 3 / 4
	return s[:head] + fmt.Sprintf("\n... [%d bytes truncated] ...\n", len(s)-n) + s[len(s)-(n-head):]
}

func firstLine(s string, max int) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > max {
		s = s[:max] + "..."
	}
	return s
}

func slug(s string) string {
	re := regexp.MustCompile(`[^A-Za-z0-9]+`)
	out := strings.ToLower(strings.Trim(re.ReplaceAllString(s, "-"), "-"))
	if out == "" {
		return "root"
	}
	if len(out) > 40 {
		out = out[:40]
	}
	return out
}

// ---------- sessions ----------

func (a *Agent) startSession(resume bool) {
	dir := filepath.Join(piDir(), "sessions")
	_ = os.MkdirAll(dir, 0755)
	cwd, _ := os.Getwd()
	prefix := slug(cwd)
	if resume {
		if p := newestSession(dir, prefix); p != "" {
			if err := a.loadSession(p); err == nil {
				a.sessPath = p
				return
			}
		}
	}
	a.sessPath = filepath.Join(dir, fmt.Sprintf("%s-%d.jsonl", prefix, time.Now().Unix()))
	meta := map[string]string{"type": "meta", "cwd": cwd, "model": a.cfg.Model}
	b, _ := json.Marshal(meta)
	_ = appendLine(a.sessPath, string(b))
}

func newestSession(dir, prefix string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	var best string
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), prefix+"-") {
			continue
		}
		if best == "" || e.Name() > best {
			best = e.Name()
		}
	}
	if best == "" {
		return ""
	}
	return filepath.Join(dir, best)
}

func (a *Agent) loadSession(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	a.reset()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	for sc.Scan() {
		var m Msg
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			continue
		}
		if m.Role == "" || m.Role == "system" {
			continue
		}
		a.msgs = append(a.msgs, m)
	}
	return sc.Err()
}

// append adds a message and writes it to the session log.
func (a *Agent) append(m Msg) {
	a.msgs = append(a.msgs, m)
	if a.sessPath == "" || m.Role == "system" {
		return
	}
	b, err := json.Marshal(m)
	if err != nil {
		return
	}
	_ = appendLine(a.sessPath, string(b))
}

func appendLine(path, s string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(s + "\n")
	return err
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// ---------- main ----------

func main() {
	installBuiltinSkills()

	// Double-clicking the exe must open a window, not a black console. The
	// terminal stays available as `pi32 cli` (or any flag, e.g. -p).
	if len(os.Args) == 0 {
		runGUI()
		return
	}
	if strings.HasPrefix(strings.ToLower(filepath.Base(os.Args[0])), "pi32gui") {
		runGUI()
		return
	}
	if len(os.Args) == 1 {
		runGUI()
		return
	}
	switch os.Args[1] {
	case "gui":
		runGUI()
		return
	case "cli":
		os.Args = append([]string{os.Args[0]}, os.Args[2:]...)
	case "login":
		cmdLogin(os.Args[2:])
		return
	case "models":
		cmdModels()
		return
	case "check":
		cmdCheck(os.Args[2:])
		return
	case "skills":
		names := skillNames(loadSkills())
		if len(names) == 0 {
			fmt.Println("скиллов нет")
			return
		}
		fmt.Println("встроенные и свои (" + piDir() + `\skills):`)
		for _, n := range names {
			fmt.Printf("  /%-16s %d строк\n", n, strings.Count(loadSkills()[n], "\n"))
		}
		return
	case "help", "-h", "--help":
		printHelp()
		return
	}
	runCLI()
}

func printHelp() {
	fmt.Println("pi32 " + version + " — агент для 32-битной Windows 7")
	fmt.Println()
	fmt.Println("  pi32            открыть окно (то же, что pi32 gui)")
	fmt.Println("  pi32 cli        терминальный агент в текущем каталоге")
	fmt.Println("  pi32 login      выбрать провайдера и ввести ключ")
	fmt.Println("  pi32 check      проверить компьютер и получить план ускорения")
	fmt.Println("  pi32 skills     список скиллов (/optimize, /cleanup и свои)")
	fmt.Println("  pi32 models     какие модели доступны на этом ключе")
	fmt.Println()
	fmt.Println("флаги для cli: -p \"задача\"  -c  -m имя  --url U  --key K  --ask  --mode json")
}

func runCLI() {
	var (
		task     = flag.String("p", "", "run one task and exit (print mode)")
		resume   = flag.Bool("c", false, "continue the newest session for this directory")
		model    = flag.String("m", "", "model name")
		url      = flag.String("url", "", "OpenAI-compatible base URL, e.g. http://192.168.1.10:11434/v1")
		key      = flag.String("key", "", "API key")
		askMode  = flag.Bool("ask", false, "confirm before write, edit and commands")
		noStream = flag.Bool("no-stream", false, "disable streaming")
		maxSteps = flag.Int("max-steps", 40, "tool loop limit per turn")
		mode     = flag.String("mode", "text", "output mode: text or json (json prints events, one per line)")
		showVer  = flag.Bool("version", false, "print version")
	)
	flag.Parse()
	if *showVer {
		fmt.Println("pi32", version)
		return
	}
	cfg := loadConfig()
	if *model != "" {
		cfg.Model = *model
	}
	if *url != "" {
		cfg.URL = strings.TrimRight(*url, "/")
	}
	if *key != "" {
		cfg.Key = *key
	}

	a := newAgent(cfg)
	a.steps = *maxSteps
	a.ask = *askMode
	a.stream = !*noStream
	a.jsonMode = *mode == "json"
	a.reset()

	if *task != "" {
		a.print = true
		a.startSession(*resume)
		out, err := a.Turn(*task)
		if err != nil {
			if a.jsonMode {
				a.emit(map[string]interface{}{"type": "error", "message": err.Error()})
			} else {
				fmt.Fprintln(os.Stderr, "error: "+err.Error())
			}
			os.Exit(1)
		}
		if a.jsonMode {
			a.emit(map[string]interface{}{"type": "result", "text": out, "session": a.sessPath})
		} else {
			fmt.Println(out)
		}
		return
	}

	a.startSession(*resume)
	fmt.Printf("pi32 %s  model=%s  cwd=%s\n", version, a.cfg.Model, mustGetwd())
	fmt.Println("type a task, /help for commands, /quit to exit")
	for {
		fmt.Print("\n> ")
		line, err := a.reader.ReadString('\n')
		if err != nil {
			fmt.Println()
			return
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "/") {
			if a.command(line) {
				return
			}
			continue
		}
		out, err := a.Turn(line)
		if err != nil {
			fmt.Println("error:", err.Error())
			continue
		}
		if out != "" {
			fmt.Println(out)
		}
	}
}

// command handles a slash command; true means exit.
func (a *Agent) command(line string) bool {
	parts := strings.Fields(line)
	name := strings.TrimPrefix(parts[0], "/")
	if body, ok := loadSkills()[name]; ok {
		prompt := body
		if len(parts) > 1 {
			prompt += "\n\nArguments: " + strings.Join(parts[1:], " ")
		}
		out, err := a.Turn(prompt)
		if err != nil {
			fmt.Println("error:", err.Error())
			return false
		}
		if out != "" {
			fmt.Println(out)
		}
		return false
	}
	switch parts[0] {
	case "/quit", "/exit", "/q":
		return true
	case "/help":
		fmt.Println("/help  /quit  /clear  /model <name>  /steps <n>  /tools  /session")
		fmt.Println("/skills  /compact  /sessions  /fork  /export  /resume <file>")
		if s := skillNames(loadSkills()); len(s) > 0 {
			fmt.Println("skills:", strings.Join(s, " "))
		}
	case "/clear":
		a.reset()
		a.startSession(false)
		fmt.Println("history cleared, new session")
	case "/model":
		if len(parts) > 1 {
			a.cfg.Model = parts[1]
		}
		fmt.Println("model:", a.cfg.Model)
	case "/steps":
		if len(parts) > 1 {
			if n, err := strconv.Atoi(parts[1]); err == nil && n > 0 {
				a.steps = n
			}
		}
		fmt.Println("max tool loops:", a.steps)
	case "/tools":
		fmt.Println("read, write, edit, bash")
	case "/session":
		fmt.Println(a.sessPath)
	case "/skills":
		names := skillNames(loadSkills())
		if len(names) == 0 {
			fmt.Println("no skills: put <name>.md into ~/.pi32/skills or .pi32/skills")
			return false
		}
		fmt.Println(strings.Join(names, " "))
	case "/compact":
		before := approxChars(a.msgs)
		if err := a.compact(); err != nil {
			fmt.Println("compact failed:", err.Error())
			return false
		}
		fmt.Printf("compacted: %d -> %d chars\n", before, approxChars(a.msgs))
	case "/sessions":
		rows := listSessions(15)
		if len(rows) == 0 {
			fmt.Println("no sessions yet")
			return false
		}
		fmt.Println(strings.Join(rows, "\n"))
	case "/fork":
		if err := a.forkSession(); err != nil {
			fmt.Println("fork failed:", err.Error())
			return false
		}
		fmt.Println("forked to", a.sessPath)
	case "/export":
		p, err := a.exportSession()
		if err != nil {
			fmt.Println("export failed:", err.Error())
			return false
		}
		fmt.Println("exported", p)
	case "/resume":
		if len(parts) < 2 {
			fmt.Println("usage: /resume <session-file>  (see /sessions)")
			return false
		}
		if err := a.resumeSession(parts[1]); err != nil {
			fmt.Println("resume failed:", err.Error())
			return false
		}
		fmt.Println("resumed", a.sessPath)
	default:
		fmt.Println("unknown command:", parts[0])
	}
	return false
}

func mustGetwd() string {
	d, _ := os.Getwd()
	return d
}






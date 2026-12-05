package main

// Feature-parity extras kept out of main.go: skills, context compaction,
// session fork/export/resume, and the JSON event mode.
// Shortcut: skills are plain markdown, not TypeScript modules; pi's extension
// host needs a JS runtime that 32-bit Windows 7 does not have.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ---------- one-shot completion without tools ----------

func (a *Agent) complete(system, prompt string) (string, error) {
	body := chatReq{
		Model:    a.cfg.Model,
		Messages: []Msg{{Role: "system", Content: system}, {Role: "user", Content: prompt}},
		Stream:   false,
	}
	buf, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequest("POST", a.cfg.URL+"/chat/completions", bytes.NewReader(buf))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", userAgent())
	req.Header.Set("x-opencode-session", a.sessID)
	if a.cfg.Key != "" {
		req.Header.Set("Authorization", "Bearer "+a.cfg.Key)
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncate(string(raw), 800))
	}
	var out chatResp
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", err
	}
	if out.Error != nil {
		return "", fmt.Errorf("%s", out.Error.Message)
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("empty response")
	}
	return out.Choices[0].Message.Content, nil
}

// ---------- context compaction ----------

func approxChars(msgs []Msg) int {
	n := 0
	for _, m := range msgs {
		n += len(m.Content)
		for _, tc := range m.ToolCalls {
			n += len(tc.Function.Arguments) + len(tc.Function.Name)
		}
	}
	return n
}

// maybeCompact keeps the request under a sane size for small local models.
func (a *Agent) maybeCompact() {
	if approxChars(a.msgs) < 140000 {
		return
	}
	if err := a.compact(); err != nil {
		fmt.Fprintln(os.Stderr, "  [compact] skipped: "+firstLine(err.Error(), 160))
	}
}

func (a *Agent) compact() error {
	if len(a.msgs) < 8 {
		return fmt.Errorf("nothing to compact yet")
	}
	cut := -1
	for i := len(a.msgs) / 2; i < len(a.msgs); i++ {
		if a.msgs[i].Role == "user" {
			cut = i
			break
		}
	}
	if cut <= 1 {
		return fmt.Errorf("no safe cut point")
	}
	var sb strings.Builder
	for _, m := range a.msgs[1:cut] {
		fmt.Fprintf(&sb, "%s: %s\n", m.Role, firstLine(m.Content, 700))
		for _, tc := range m.ToolCalls {
			fmt.Fprintf(&sb, "  tool %s %s\n", tc.Function.Name, firstLine(tc.Function.Arguments, 200))
		}
	}
	sum, err := a.complete(
		"Compress conversation history for a coding agent. Keep: decisions made, files touched, commands that worked, open questions. Drop chatter. Answer in the language of the transcript, no preamble.",
		truncate(sb.String(), 90000))
	if err != nil {
		return err
	}
	rest := append([]Msg{}, a.msgs[cut:]...)
	a.msgs = append([]Msg{
		a.msgs[0],
		{Role: "user", Content: "[earlier conversation, compacted]\n" + strings.TrimSpace(sum)},
	}, rest...)
	a.rewriteSession()
	return nil
}

// rewriteSession replaces the session log with the current in-memory history.
func (a *Agent) rewriteSession() {
	if a.sessPath == "" {
		return
	}
	var sb strings.Builder
	meta := map[string]string{"type": "meta", "model": a.cfg.Model, "rewritten": time.Now().Format(time.RFC3339)}
	if b, err := json.Marshal(meta); err == nil {
		sb.Write(b)
		sb.WriteByte('\n')
	}
	for _, m := range a.msgs {
		if m.Role == "system" {
			continue
		}
		if b, err := json.Marshal(m); err == nil {
			sb.Write(b)
			sb.WriteByte('\n')
		}
	}
	_ = os.WriteFile(a.sessPath, []byte(sb.String()), 0644)
}

// ---------- sessions ----------

func (a *Agent) forkSession() error {
	if a.sessPath == "" {
		return fmt.Errorf("no active session")
	}
	dir := filepath.Dir(a.sessPath)
	base := strings.TrimSuffix(filepath.Base(a.sessPath), ".jsonl")
	next := filepath.Join(dir, fmt.Sprintf("%s-fork-%d.jsonl", base, time.Now().Unix()))
	a.sessPath = next
	a.rewriteSession()
	return nil
}

func (a *Agent) exportSession() (string, error) {
	cwd, _ := os.Getwd()
	name := fmt.Sprintf("pi32-session-%s.md", time.Now().Format("20060102-150405"))
	path := filepath.Join(cwd, name)
	var sb strings.Builder
	sb.WriteString("# pi32 session\n\n")
	fmt.Fprintf(&sb, "- model: %s\n- cwd: %s\n- exported: %s\n\n", a.cfg.Model, cwd, time.Now().Format(time.RFC3339))
	for _, m := range a.msgs {
		switch m.Role {
		case "system":
			continue
		case "user":
			sb.WriteString("## user\n\n" + m.Content + "\n\n")
		case "tool":
			sb.WriteString("```\n" + truncate(m.Content, 4000) + "\n```\n\n")
		default:
			if m.Content != "" {
				sb.WriteString("## assistant\n\n" + m.Content + "\n\n")
			}
			for _, tc := range m.ToolCalls {
				fmt.Fprintf(&sb, "- tool `%s` %s\n", tc.Function.Name, firstLine(tc.Function.Arguments, 300))
			}
			if len(m.ToolCalls) > 0 {
				sb.WriteString("\n")
			}
		}
	}
	if err := os.WriteFile(path, []byte(sb.String()), 0644); err != nil {
		return "", err
	}
	return path, nil
}

func listSessions(limit int) []string {
	dir := filepath.Join(piDir(), "sessions")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	type row struct {
		name string
		mod  time.Time
		size int64
	}
	var rows []row
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		rows = append(rows, row{e.Name(), info.ModTime(), info.Size()})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].mod.After(rows[j].mod) })
	out := make([]string, 0, limit)
	for i, r := range rows {
		if i >= limit {
			break
		}
		out = append(out, fmt.Sprintf("%-52s %6d KB  %s", r.name, r.size/1024, r.mod.Format("2006-01-02 15:04")))
	}
	return out
}

func (a *Agent) resumeSession(name string) error {
	path := name
	if !filepath.IsAbs(path) && !strings.ContainsAny(path, ":\\/") {
		path = filepath.Join(piDir(), "sessions", name)
	}
	if _, err := os.Stat(path); err != nil {
		return err
	}
	if err := a.loadSession(path); err != nil {
		return err
	}
	a.sessPath = path
	return nil
}

// ---------- skills ----------

func skillDirs() []string {
	cwd, _ := os.Getwd()
	return []string{filepath.Join(piDir(), "skills"), filepath.Join(cwd, ".pi32", "skills")}
}

// loadSkills maps a skill name to its prompt body. Files are plain markdown.
func loadSkills() map[string]string {
	out := map[string]string{}
	for _, dir := range skillDirs() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
				continue
			}
			b, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				continue
			}
			out[strings.TrimSuffix(e.Name(), ".md")] = string(b)
		}
	}
	return out
}

func skillNames(m map[string]string) []string {
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

// ---------- json events ----------

func (a *Agent) emit(v map[string]interface{}) {
	if !a.jsonMode {
		return
	}
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	os.Stdout.Write(append(b, '\n'))
}

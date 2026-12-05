package main

// Minimal native Win32 GUI: no browser, no toolkit, ~600 lines of user32 calls.
// Built into the same pi32.exe: `pi32 gui`.

import (
	"fmt"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	u32 = syscall.NewLazyDLL("user32.dll")
	g32 = syscall.NewLazyDLL("gdi32.dll")
	k32 = syscall.NewLazyDLL("kernel32.dll")

	pRegisterClassEx  = u32.NewProc("RegisterClassExW")
	pCreateWindowEx   = u32.NewProc("CreateWindowExW")
	pDefWindowProc    = u32.NewProc("DefWindowProcW")
	pGetMessage       = u32.NewProc("GetMessageW")
	pTranslateMessage = u32.NewProc("TranslateMessage")
	pDispatchMessage  = u32.NewProc("DispatchMessageW")
	pSendMessage      = u32.NewProc("SendMessageW")
	pPostQuitMessage  = u32.NewProc("PostQuitMessage")
	pShowWindow       = u32.NewProc("ShowWindow")
	pUpdateWindow     = u32.NewProc("UpdateWindow")
	pGetClientRect    = u32.NewProc("GetClientRect")
	pMoveWindow       = u32.NewProc("MoveWindow")
	pIsDialogMessage  = u32.NewProc("IsDialogMessageW")
	pGetWindowText    = u32.NewProc("GetWindowTextW")
	pGetWindowTextLen = u32.NewProc("GetWindowTextLengthW")
	pSetFocus         = u32.NewProc("SetFocus")
	pMessageBox       = u32.NewProc("MessageBoxW")
	pLoadCursor       = u32.NewProc("LoadCursorW")
	pCreateFont       = g32.NewProc("CreateFontW")
	pCreateSolidBrush = g32.NewProc("CreateSolidBrush")
	pGetConsoleWindow = k32.NewProc("GetConsoleWindow")
	pGetConsoleProcessList = k32.NewProc("GetConsoleProcessList")
	pGetModuleHandle  = k32.NewProc("GetModuleHandleW")
)

const (
	wmCreate  = 0x0001
	wmDestroy = 0x0002
	wmClose   = 0x0010
	wmSize    = 0x0005
	wmSetFont = 0x0030
	wmCommand = 0x0111
	wmSetFocus = 0x0007

	wsOverlappedWindow = 0x00CF0000
	wsChild            = 0x40000000
	wsVisible          = 0x10000000
	wsVScroll          = 0x00200000
	wsBorder           = 0x00800000
	wsTabStop          = 0x00010000
	wsClipChildren     = 0x02000000

	esLeft        = 0x0000
	esMultiline   = 0x0004
	esAutoVScroll = 0x0040
	esAutoHScroll = 0x0080
	esReadOnly    = 0x0800
	esPassword    = 0x0020

	bsPushButton    = 0x00000000
	bsDefPushButton = 0x00000001

	ssLeft = 0x0000

	emSetSel     = 0x00B1
	emReplaceSel = 0x00C2
	emScrollCaret = 0x00B7

	idTranscript = 1001
	idInput      = 1002
	idSend       = 1003
	idURL        = 1004
	idModel      = 1005
	idKey        = 1006
	idSave       = 1007
	idExport     = 1008
	idStatus     = 1009
	idNew        = 1010
	idLblURL     = 1011
	idLblModel   = 1012
	idLblKey     = 1013
	idCheck      = 1014
	idOptimize   = 1015

	swHide = 0
	swShow = 5

	idcArrow = 32512
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type rect struct{ left, top, right, bottom int32 }

type point struct{ x, y int32 }

type msgT struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

var (
	hwndMain       uintptr
	hwndTranscript uintptr
	hwndInput      uintptr
	hwndStatus     uintptr
	hwndURL        uintptr
	hwndModel      uintptr
	hwndKey        uintptr
	gFont          uintptr
	gBrush         uintptr
	gAgent         *Agent
	gBusy          bool
	gMu            sync.Mutex
)

func u16(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		empty, _ := syscall.UTF16PtrFromString("")
		return empty
	}
	return p
}

func call(p *syscall.LazyProc, a ...uintptr) uintptr {
	r, _, _ := p.Call(a...)
	return r
}

// ---------- controls ----------

func createChild(class, text string, style uintptr, id int) uintptr {
	h := call(pCreateWindowEx, 0, uintptr(unsafe.Pointer(u16(class))), uintptr(unsafe.Pointer(u16(text))),
		style, 0, 0, 10, 10, hwndMain, uintptr(id), 0, 0)
	if gFont != 0 {
		call(pSendMessage, h, wmSetFont, gFont, 1)
	}
	return h
}

func buildUI() {
	st := uintptr(wsChild | wsVisible)
	hwndTranscript = createChild("EDIT", "", st|wsVScroll|wsBorder|esMultiline|esAutoVScroll|esReadOnly, idTranscript)
	hwndInput = createChild("EDIT", "", st|wsBorder|wsTabStop|esAutoHScroll, idInput)
	createChild("BUTTON", "Отправить", st|wsTabStop|bsDefPushButton, idSend)
	createChild("STATIC", "URL", st|ssLeft, idLblURL)
	createChild("STATIC", "Модель", st|ssLeft, idLblModel)
	createChild("STATIC", "Ключ", st|ssLeft, idLblKey)
	hwndURL = createChild("EDIT", loadConfig().URL, st|wsBorder|wsTabStop|esAutoHScroll, idURL)
	hwndModel = createChild("EDIT", loadConfig().Model, st|wsBorder|wsTabStop|esAutoHScroll, idModel)
	hwndKey = createChild("EDIT", loadConfig().Key, st|wsBorder|wsTabStop|esAutoHScroll|esPassword, idKey)
	createChild("BUTTON", "Сохранить", st|wsTabStop|bsPushButton, idSave)
	createChild("BUTTON", "Экспорт", st|wsTabStop|bsPushButton, idExport)
	createChild("BUTTON", "Новая", st|wsTabStop|bsPushButton, idNew)
	createChild("BUTTON", "Проверить ПК", st|wsTabStop|bsPushButton, idCheck)
	createChild("BUTTON", "Ускорить", st|wsTabStop|bsPushButton, idOptimize)
	hwndStatus = createChild("STATIC", "", st|ssLeft, idStatus)
	call(pSetFocus, hwndInput)
}

func layout(hwnd uintptr) {
	var r rect
	call(pGetClientRect, hwnd, uintptr(unsafe.Pointer(&r)))
	W := int(r.right - r.left)
	H := int(r.bottom - r.top)

	pad := 8
	topH := 26
	rowY := 4
	btnW := 78

	fixed := pad + 30 + 6 + 52 + 6 + 34 + 6 + btnW*3 + 6*2
	avail := W - pad*2 - fixed
	if avail < 210 {
		avail = 210
	}
	wURL := avail * 45 / 100
	wModel := avail * 25 / 100
	wKey := avail - wURL - wModel

	x := pad
	place := func(h uintptr, x, y, w, hh int) {
		call(pMoveWindow, h, uintptr(x), uintptr(y), uintptr(w), uintptr(hh), 1)
	}

	place(childByID(idLblURL), x, rowY+6, 30, 18)
	x += 32
	place(hwndURL, x, rowY, wURL, topH)
	x += wURL + 6
	place(childByID(idLblModel), x, rowY+6, 52, 18)
	x += 54
	place(hwndModel, x, rowY, wModel, topH)
	x += wModel + 6
	place(childByID(idLblKey), x, rowY+6, 34, 18)
	x += 36
	place(hwndKey, x, rowY, wKey, topH)
	x += wKey + 6
	place(childByID(idSave), x, rowY, btnW, topH)
	x += btnW + 6
	place(childByID(idExport), x, rowY, btnW, topH)
	x += btnW + 6
	place(childByID(idNew), x, rowY, btnW, topH)

	bottom := H - 30
	place(hwndStatus, pad, bottom+4, W-pad*2, 20)
	bw := 100
	place(hwndInput, pad, bottom-32, W-pad*2-bw*3-18, 26)
	place(childByID(idOptimize), W-pad-bw*3-12, bottom-32, bw, 26)
	place(childByID(idCheck), W-pad-bw*2-6, bottom-32, bw, 26)
	place(childByID(idSend), W-pad-bw, bottom-32, bw, 26)
	place(hwndTranscript, pad, topH+10, W-pad*2, bottom-32-(topH+10)-6)
}

func childByID(id int) uintptr {
	return call(u32.NewProc("GetDlgItem"), hwndMain, uintptr(id))
}

// ---------- text helpers ----------

func getText(h uintptr) string {
	n := int(call(pGetWindowTextLen, h)) + 1
	buf := make([]uint16, n)
	call(pGetWindowText, h, uintptr(unsafe.Pointer(&buf[0])), uintptr(n))
	return syscall.UTF16ToString(buf)
}

func appendTranscript(s string) {
	if hwndTranscript == 0 || s == "" {
		return
	}
	t, err := syscall.UTF16FromString(s)
	if err != nil {
		return
	}
	call(pSendMessage, hwndTranscript, emSetSel, ^uintptr(0), ^uintptr(0))
	call(pSendMessage, hwndTranscript, emReplaceSel, 0, uintptr(unsafe.Pointer(&t[0])))
	call(pSendMessage, hwndTranscript, emScrollCaret, 0, 0)
}

func statusLine() string {
	if gBusy {
		return "думаю…"
	}
	return "готов · " + gAgent.cfg.Model + " · сессия: " + gAgent.sessPath
}

// ---------- actions ----------

func doSend() {
	gMu.Lock()
	if gBusy {
		gMu.Unlock()
		return
	}
	text := strings.TrimSpace(getText(hwndInput))
	if text == "" {
		gMu.Unlock()
		return
	}
	gBusy = true
	gMu.Unlock()

	call(pSendMessage, hwndInput, 0x000C, 0, 0) // WM_SETTEXT
	appendTranscript("\r\n> " + text + "\r\n")
	call(pSendMessage, hwndStatus, 0x000C, 0, uintptr(unsafe.Pointer(u16("думаю…"))))

	go func() {
		out, err := gAgent.Turn(text)
		if err != nil {
			appendTranscript("\r\nОШИБКА: " + err.Error() + "\r\n")
		} else if out != "" {
			appendTranscript("\r\n" + out + "\r\n")
		}
		gMu.Lock()
		gBusy = false
		gMu.Unlock()
		call(pSendMessage, hwndStatus, 0x000C, 0, uintptr(unsafe.Pointer(u16(statusLine()))))
	}()
}

func doSave() {
	cfg := Config{
		URL:   strings.TrimRight(strings.TrimSpace(getText(hwndURL)), "/"),
		Model: strings.TrimSpace(getText(hwndModel)),
		Key:   strings.TrimSpace(getText(hwndKey)),
	}
	if cfg.URL == "" || cfg.Model == "" {
		call(pMessageBox, hwndMain, uintptr(unsafe.Pointer(u16("Нужны URL и модель"))), uintptr(unsafe.Pointer(u16("pi32"))), 0x40)
		return
	}
	if err := probe(cfg); err != nil {
		call(pMessageBox, hwndMain, uintptr(unsafe.Pointer(u16("Ключ не прошёл проверку:\r\n"+truncate(err.Error(), 400)))), uintptr(unsafe.Pointer(u16("pi32"))), 0x30)
		return
	}
	saveConfig(cfg)
	gAgent.cfg = cfg
	appendTranscript("\r\n[настройки сохранены: " + cfg.Model + "]\r\n")
	call(pSendMessage, hwndStatus, 0x000C, 0, uintptr(unsafe.Pointer(u16(statusLine()))))
}

func doExport() {
	p, err := gAgent.exportSession()
	if err != nil {
		call(pMessageBox, hwndMain, uintptr(unsafe.Pointer(u16("Экспорт не вышел:\r\n"+err.Error()))), uintptr(unsafe.Pointer(u16("pi32"))), 0x30)
		return
	}
	call(pMessageBox, hwndMain, uintptr(unsafe.Pointer(u16(p))), uintptr(unsafe.Pointer(u16("Сессия сохранена"))), 0x40)
}

func doNew() {
	gAgent.reset()
	gAgent.startSession(false)
	call(pSendMessage, hwndTranscript, 0x000C, 0, 0)
	appendTranscript("[новая сессия]\r\n")
	call(pSendMessage, hwndStatus, 0x000C, 0, uintptr(unsafe.Pointer(u16(statusLine()))))
}

// runAgentPrompt is the shared background runner for button-driven tasks:
// one turn at a time, every change behind a Yes/No box.
func runAgentPrompt(build func() string) {
	gMu.Lock()
	if gBusy {
		gMu.Unlock()
		return
	}
	gBusy = true
	gMu.Unlock()

	call(pSendMessage, hwndStatus, 0x000C, 0, uintptr(unsafe.Pointer(u16("работаю…"))))
	go func() {
		prompt := build()
		out, err := gAgent.Turn(prompt)
		if err != nil {
			appendTranscript("\r\nОШИБКА: " + err.Error() + "\r\n")
		} else if out != "" {
			appendTranscript("\r\n" + out + "\r\n")
		}
		gMu.Lock()
		gBusy = false
		gMu.Unlock()
		call(pSendMessage, hwndStatus, 0x000C, 0, uintptr(unsafe.Pointer(u16(statusLine()))))
	}()
}

func doCheck() {
	appendTranscript("\r\n[собираю сведения о системе, до минуты…]\r\n")
	runAgentPrompt(func() string { return diagnosePrompt(collectFacts()) })
}

func optimizePrompt() string {
	s := loadSkills()["optimize"]
	if s == "" {
		s = "Помоги ускорить этот старый компьютер на Windows 7."
	}
	return s + "\n\n---\nНачни с фазы 0: собери факты и покажи короткий план. Каждое изменение подтверждай."
}

func doOptimize() {
	appendTranscript("\r\n[оптимизация: сначала соберу факты, потом план]\r\n")
	runAgentPrompt(optimizePrompt)
}

// ---------- window ----------

func consoleProcessCount() int {
	buf := make([]uint32, 8)
	n, _, _ := pGetConsoleProcessList.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return int(n)
}

func wndProc(hwnd, m, wp, lp uintptr) uintptr {
	switch m {
	case wmCreate:
		hwndMain = hwnd
		buildUI()
		return 0
	case wmSize:
		layout(hwnd)
		return 0
	case wmSetFocus:
		if hwndInput != 0 {
			call(pSetFocus, hwndInput)
		}
		return 0
	case wmCommand:
		switch int(wp&0xffff) {
		case idSend:
			doSend()
		case idSave:
			doSave()
		case idExport:
			doExport()
		case idNew:
			doNew()
		case idCheck:
			doCheck()
		case idOptimize:
			doOptimize()
		}
		return 0
	case wmDestroy:
		call(pPostQuitMessage, 0)
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, m, wp, lp)
	return r
}

func runGUI() {
	// Hide the console only when it was created just for us (Explorer launch).
	// Hiding a console shared with cmd.exe would blank the user's terminal.
	if h := call(pGetConsoleWindow); h != 0 && consoleProcessCount() <= 1 {
		call(pShowWindow, h, swHide)
	}

	cfg := loadConfig()
	gAgent = newAgent(cfg)
	gAgent.jsonMode = false
	gAgent.stream = true
	gAgent.onDelta = appendTranscript
	gAgent.onTool = func(name, res string) {
		appendTranscript("\r\n[" + name + "] " + res + "\r\n")
	}
	// Everything the agent wants to change is a Yes/No box: the person using
	// this is not a sysadmin and must never be surprised by a command.
	gAgent.ask = true
	gAgent.onConfirm = func(what string) bool {
		r := call(pMessageBox, hwndMain,
			uintptr(unsafe.Pointer(u16("Агент хочет выполнить:\r\n\r\n"+truncate(what, 300)+"\r\n\r\nРазрешить?"))),
			uintptr(unsafe.Pointer(u16("pi32"))), 0x24) // MB_YESNO | MB_ICONQUESTION
		return r == 6
	}
	gAgent.reset()
	gAgent.startSession(false)

	hInst := call(pGetModuleHandle, 0)
	gFont, _, _ = pCreateFont.Call(
		uintptr(^uint32(11)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0,
		uintptr(unsafe.Pointer(u16("Segoe UI"))))
	gBrush, _, _ = pCreateSolidBrush.Call(uintptr(0xF0F0F0))

	wc := wndClassExW{
		style:         0x0020, // CS_OWNDC-ish; harmless
		lpfnWndProc:   syscall.NewCallback(wndProc),
		hInstance:     hInst,
		hCursor:       call(pLoadCursor, 0, idcArrow),
		hbrBackground: gBrush,
		lpszClassName: u16("pi32window"),
	}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	if r := call(pRegisterClassEx, uintptr(unsafe.Pointer(&wc))); r == 0 {
		// class already registered on a second run in the same process; ignore
	}

	hwnd := call(pCreateWindowEx, 0, uintptr(unsafe.Pointer(u16("pi32window"))),
		uintptr(unsafe.Pointer(u16("pi32 — агент на Windows 7"))), wsOverlappedWindow|wsClipChildren,
		120, 80, 900, 620, 0, 0, hInst, 0)
	if hwnd == 0 {
		fmt.Println("не удалось создать окно")
		return
	}
	call(pShowWindow, hwnd, swShow)
	call(pUpdateWindow, hwnd)
	call(pSendMessage, hwndStatus, 0x000C, 0, uintptr(unsafe.Pointer(u16(statusLine()))))

	appendTranscript("pi32 " + version + " · " + gAgent.cfg.Model + "\r\n")
	appendTranscript("Напиши задачу внизу или нажми «Проверить ПК», если ноутбук тормозит.\r\n")
	if cfg.Key == "" {
		appendTranscript("\r\nКлюч ещё не задан: вставь его в поле «Ключ» и нажми «Сохранить».\r\n")
		call(pMessageBox, hwndMain,
			uintptr(unsafe.Pointer(u16("pi32 не знает, через какого провайдера работать.\r\n\r\nСейчас откроется страница OpenCode Go: войди, создай ключ, скопируй его и вставь в поле «Ключ» в этом окне, затем нажми «Сохранить».\r\n\r\nЕсли нужен другой провайдер — закрой окно и запусти: pi32 login"))),
			uintptr(unsafe.Pointer(u16("Первый запуск"))), 0x40)
		openBrowser(ocGoAuthURL)
	}

	var msg msgT
	for {
		if r := call(pGetMessage, uintptr(unsafe.Pointer(&msg)), 0, 0, 0); int32(r) <= 0 {
			break
		}
		if r := call(pIsDialogMessage, hwnd, uintptr(unsafe.Pointer(&msg))); r != 0 {
			continue
		}
		call(pTranslateMessage, uintptr(unsafe.Pointer(&msg)))
		call(pDispatchMessage, uintptr(unsafe.Pointer(&msg)))
	}
}

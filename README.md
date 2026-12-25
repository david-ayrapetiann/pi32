# pi32

**AI coding agent for 32-bit Windows 7 (x86).** One `.exe`, no Node.js, no Python, no
dependencies: a coding agent + laptop tuner for machines that can't run modern agents.

![Go 1.20](https://img.shields.io/badge/Go-1.20-00ADD8?logo=go&logoColor=white)
![Windows 7 x86](https://img.shields.io/badge/Windows%207-x86-0078D6?logo=windows&logoColor=white)
![single .exe](https://img.shields.io/badge/single-.exe-brightgreen)
![MIT](https://img.shields.io/badge/license-MIT-blue)

A coding agent **and an old-laptop tuner** for 32-bit Windows 7. One `.exe`, no Node, no
Python, no dependencies: the original pi needs Node 22.19, and that simply does not run
on Win7.

Two faces: a terminal for keyboard people, and a window with buttons for everyone else.
The second one is the point — someone on a slow laptop should not have to stare at a black
box with a blinking cursor.

![pi32 window](docs/screenshot.png)

## Quick start

```bat
pi32            :: WINDOW (double-clicking pi32.exe does the same)
pi32 cli        :: terminal agent in the current directory
pi32 login      :: pick a provider, the browser opens itself, key is entered once
pi32 check      :: headless: collect system facts and get a tune-up plan
pi32 help       :: what it can do
```

Releases ship two files, both built from one source:

| file | behaviour |
|---|---|
| `pi32.exe` | normal build: `pi32` opens the window, `pi32 cli` the terminal, flags work |
| `pi32gui.exe` | console-less build: double-click goes straight to the window, never flashes black |

No key yet? On first run the window offers to open the provider page and asks you to paste
the key into the “Key” field.

`pi32 login` without flags is the provider menu. The key is typed hidden and is checked
immediately with a live request instead of “by eye”:

```bat
pi32 login --provider opencode-go            :: on an OpenCode Go subscription
pi32 login --provider opencode-go --key ...  :: non-interactive, for scripts
pi32 models                                  :: what this key exposes
pi32 -m kimi-k2.7-code                       :: another model for this run
```

## Providers

| id | What it is | Default |
|---|---|---|
| `opencode-go` | $10/month subscription, key from OpenCode Console | `deepseek-v4.1-flash` |
| `opencode-zen` | pay as you go, free models included | `big-pickle` |
| `openrouter` | hundreds of models, `auto` picks for you | `openrouter/auto` |
| `openai` | official API | `gpt-4o-mini` |
| `ollama` | local model on this or a nearby PC | `qwen2.5-coder:7b` |
| `lmstudio` | local model through LM Studio | `local-model` |
| `custom` | any OpenAI-compatible endpoint | asks |

The saved `%USERPROFILE%\.pi32\config.json` beats environment variables: a forgotten
`OPENAI_API_KEY` in the system no longer routes the agent to a foreign provider.

### Why not “login like modern agents”

OAuth with a `127.0.0.1` redirect is neither needed nor useful here: it requires a browser
that speaks modern TLS and a live local server — extra breakage on Win7. Instead it does
what solves the same problem: a provider menu, auto-opening the right page with the key,
hidden input, and a key check before saving. For OpenCode Go the required
`x-opencode-session` and a custom `User-Agent` are sent as well — without them the gateway
answers `400 MissingSessionID`.

## PC check

`pi32 check` (or the “Check PC” button) collects exactly the facts behind 90% of
“my laptop is slow”:

- `systeminfo` — OS, model, CPU, RAM (no owner name or Product ID — those never reach the model);
- `wmic logicaldisk` — free space, `wmic diskdrive` — SSD or HDD;
- `wmic pagefile` — the pagefile;
- `Run` keys in HKLM and HKCU — what starts with Windows;
- `powercfg /getactivescheme` — the power plan;
- `tasklist` — what is running right now.

Then the model gets this sheet and must: name 2-3 causes grounded in this data, give a
5-step plan, say what not to do. Every command is shown before running and asks for
confirmation — `y/N` in the terminal, Yes/No in the window.

The diagnostics are made for Windows 7 where `wmic` still exists. On Windows 10/11 without
WMIC some items simply disappear from the list — nothing is invented.

## Bundled skills

Two skills live inside the exe and copy themselves to `%USERPROFILE%\.pi32\skills` on first
run (existing files are never overwritten — edit them to taste):

| skill | what it does |
|---|---|
| `/optimize` | phased Windows 7 tuning: power, effects, startup, junk, whitelisted services, disk & TRIM, pagefile, TLS patches. Ends with a result check and ready rollback commands |
| `/cleanup` | inventory of installed software via `Uninstall` registry keys (works without wmic), a keep / ask / remove classification, one-program-at-a-time removal, and a list of things never to touch |

The **`Speed up`** button in the window runs the first one. Permission is asked for every
action: Yes/No in the window, `y/N` in the terminal.

Separate from the prompt, in code, there are **two stop lists** that confirmation cannot
bypass:

- **Commands:** `format`, `diskpart`, deleting `C:\`, `bcdedit`, `vssadmin delete`,
  `reg delete HKLM`, `takeown` on the system drive, mass MSI removal.
- **Services:** you may disable or stop only `SysMain`, `WSearch`, `Spooler`,
  `RemoteRegistry`, `HomeGroup*`, `Fax`, `TabletInputService`, `WMPNetworkSvc`. Everything
  else is refused with an explanation. Separately listed are those never to touch:
  `Winmgmt`, `RPCSS`, `Dnscache`, `Dhcp`, `Audiosrv`, `PlugPlay`, `Eventlog`, `wuauserv`,
  `Windefend`, `CryptSvc`, `TrustedInstaller`. Editing
  `HKLM\SYSTEM\...\Services\*` via `reg add`/`reg delete` passes the same check, and
  `sc delete` is always forbidden — it is irreversible.

Both lists are covered by tests (`go test`), including a check that the `bash` tool itself
really refuses, not just that the function can.

## What else is inside

| | |
|---|---|
| Tools | `read`, `write`, `edit` (exact unique replacement), `bash` (`cmd /c`) |
| Context | `AGENTS.md` from the directory and up, `%USERPROFILE%\.pi32\SYSTEM.md` |
| Skills | `*.md` from `%USERPROFILE%\.pi32\skills` and `<project>\.pi32\skills`, invoked as `/name args` |
| Compaction | automatic at ~140k characters, manual `/compact` |
| Sessions | `%USERPROFILE%\.pi32\sessions\*.jsonl`, `-c`, `/sessions`, `/fork`, `/export`, `/resume` |
| Scripts | `--mode json` — `tool` / `result` / `error` events, one object per line |

Flags: `-p "task"`, `-c`, `-m`, `--key`, `--url`, `--ask`, `--no-stream`, `--max-steps N`.

Inside the window: `URL`, `Model`, `Key` (as dots), `Save` with key validation, `Export` to
markdown, `New` session, `Check PC`, `Send`.

## Why this is not a 1:1 copy of pi

pi is 41.7 MB of TypeScript across six packages and 7,800 commits. Three of its parts are
impossible on 32-bit Win7 in principle:

- **Extensions.** pi modules are TypeScript loaded by jiti inside Node/Bun. Win7 x86 has
  neither Node 22 nor Bun. A custom engine (goja) is possible, but the API would differ and
  pi packages are incompatible — that's no longer 1:1.
- **TUI.** pi draws differentially in truecolor with italics. The Win7 console gives 16
  colors and does not distinguish Shift+Tab — even the pi7 fork admits this.
- **SDK and packages.** The TS library and the npm ecosystem need the same runtime.

What matches in spirit: the agent loop, four tools, `AGENTS.md` context, skills, sessions
with fork and export, compaction, JSON events, `-p` for scripts, and confirmations before
changes.

## Limitations

- **No sandbox.** Tools run with the process's rights. `--ask` is a minimal safety net;
  there is no full permission model.
- **No MCP, extensions or packages** — see above.
- **TLS.** Go takes root certificates from the Windows store. On an unpatched Win7 this
  often breaks: you need KB3140245 (TLS 1.2), KB4474419 and KB4490628 (SHA-2). Last resort —
  `set PI32_INSECURE=1`.
- **Console.** Output is deliberately ASCII-friendly: the Win7 conhost breaks UTF-8 and
  colors. For a decent look use ConEmu with `chcp 65001`.

## Build

Requires **Go 1.20.x** — 1.21+ dropped Windows 7 support.

```bat
set GO120=C:\Tools\go1.20.14\go\bin\go.exe
build.cmd
```

## Keywords

x86 AI agent · 32-bit AI coding agent for Windows 7 · retro PC AI agent · single `.exe` LLM
agent without Node.js, Python or Electron · CLI + GUI · OpenAI, OpenRouter, Ollama,
LM Studio, OpenCode Go · Go · ИИ-агент для старого ноутбука.

## License

MIT — see [LICENSE](LICENSE).

---

# pi32 · по-русски

Агент для кодинга **и для настройки старых ноутбуков** — на 32-битной Windows 7.
Один `.exe`, без Node, без Python, без зависимостей: в оригинале pi требует Node 22.19,
а он на Win7 не запускается вообще.

Есть две ипостаси: терминал для тех, кто дружит с клавиатурой, и окно с кнопками для
тех, кто не дружит. Второе — главное: человек с тормозящим ноутом не должен видеть
чёрное окно с мигающим курсором.

![Окно pi32](docs/screenshot.png)

### Быстрый старт

```bat
pi32            :: ОКНО (двойной клик по pi32.exe делает то же самое)
pi32 cli        :: терминальный агент в текущем каталоге
pi32 login      :: выбор провайдера, браузер откроется сам, ключ вводится один раз
pi32 check      :: без окна: собрать данные о системе и получить план ускорения
pi32 help       :: что вообще умеет
```

В релизе два файла, оба из одного исходника:

| файл | поведение |
|---|---|
| `pi32.exe` | обычная сборка: `pi32` открывает окно, `pi32 cli` — терминал, флаги работают |
| `pi32gui.exe` | сборка без консоли: двойной клик сразу даёт окно и никогда не мигает чёрным |

Если ключа ещё нет, окно при первом запуске само предложит открыть страницу провайдера
и попросит вставить ключ в поле «Ключ».

`pi32 login` без флага — это меню провайдеров. Ключ вводится без отображения на экране
и сразу проверяется живым запросом, а не «на глаз»:

```bat
pi32 login --provider opencode-go            :: по подписке OpenCode Go
pi32 login --provider opencode-go --key ...  :: без вопросов, для скриптов
pi32 models                                  :: что доступно на этом ключе
pi32 -m kimi-k2.7-code                       :: другая модель на этот запуск
```

### Провайдеры

| id | Что это | По умолчанию |
|---|---|---|
| `opencode-go` | подписка $10/мес, ключ из OpenCode Console | `deepseek-v4.1-flash` |
| `opencode-zen` | оплата по факту, есть бесплатные модели | `big-pickle` |
| `openrouter` | сотни моделей, `auto` выбирает сам | `openrouter/auto` |
| `openai` | официальный API | `gpt-4o-mini` |
| `ollama` | локальная модель на этом или соседнем ПК | `qwen2.5-coder:7b` |
| `lmstudio` | локальная модель через LM Studio | `local-model` |
| `custom` | любой OpenAI-совместимый адрес | спросит |

Сохранённый `%USERPROFILE%\.pi32\config.json` главнее переменных окружения: забытая
в системе `OPENAI_API_KEY` больше не уводит агента к чужому провайдеру.

#### Про «логин как у современных агентов»

OAuth с редиректом на `127.0.0.1` здесь не нужен и не полезен: он требует браузера,
который умеет современный TLS, и живого локального сервера — на Win7 это лишние
поломки. Вместо этого сделано то, что решает ту же задачу: меню провайдеров, автооткрытие
нужной страницы с ключом, скрытый ввод и проверка ключа перед сохранением.
Для OpenCode Go дополнительно отправляются обязательные `x-opencode-session` и свой
`User-Agent` — без них шлюз отвечает `400 MissingSessionID`.

### Проверка компьютера

`pi32 check` (или кнопка «Проверить ПК») собирает ровно те факты, которые объясняют
90% «ноутбук тормозит»:

- `systeminfo` — ОС, модель, процессор, память (без имени владельца и Product ID — они
  не уходят в модель);
- `wmic logicaldisk` — свободное место, `wmic diskdrive` — SSD или HDD;
- `wmic pagefile` — файл подкачки;
- ветки `Run` в HKLM и HKCU — что стартует вместе с Windows;
- `powercfg /getactivescheme` — схема питания;
- `tasklist` — что сейчас работает.

Дальше модель получает этот лист и обязана: назвать 2-3 причины именно по этим данным,
дать план из 5 шагов, сказать чего делать не надо. Каждая команда перед выполнением
показывается и требует подтверждения — в терминале `y/N`, в окне — «Да/Нет».

Диагностика рассчитана на Windows 7, где `wmic` ещё есть. На Windows 10/11 без WMIC
часть пунктов просто исчезнет из списка — данные не выдумываются.

### Скиллы в комплекте

Внутри exe лежат два скилла, они сами копируются в `%USERPROFILE%\.pi32\skills` при первом
запуске (существующие файлы не перезаписываются — правь под себя):

| скилл | что делает |
|---|---|
| `/optimize` | оптимизация Windows 7 фазами: питание, эффекты, автозагрузка, мусор, службы из белого списка, диск и TRIM, подкачка, патчи TLS. В конце — проверка результата и готовые команды откатa |
| `/cleanup` | инвентаризация установленного через ветки `Uninstall` (работает без wmic), классификация «оставить / спросить / удалить», удаление по одной программе, список того, что нельзя трогать никогда |

Кнопка **`Ускорить`** в окне запускает первый из них. Разрешение спрашивается на каждое
действие: в окне — «Да/Нет», в терминале — `y/N`.

Отдельно от промпта, в коде, есть **два стоп-листа**, и они не обходятся подтверждением:

- **Команды:** `format`, `diskpart`, удаление `C:\`, `bcdedit`, `vssadmin delete`,
  `reg delete HKLM`, `takeown` по системному диску, массовое удаление MSI.
- **Службы:** отключить или остановить можно только `SysMain`, `WSearch`, `Spooler`,
  `RemoteRegistry`, `HomeGroup*`, `Fax`, `TabletInputService`, `WMPNetworkSvc`. Всё
  остальное — отказ с объяснением. Отдельно перечислены те, что нельзя трогать никогда:
  `Winmgmt`, `RPCSS`, `Dnscache`, `Dhcp`, `Audiosrv`, `PlugPlay`, `Eventlog`, `wuauserv`,
  `Windefend`, `CryptSvc`, `TrustedInstaller`. Правка ключей
  `HKLM\SYSTEM\...\Services\*` через `reg add`/`reg delete` проходит ту же проверку,
  а `sc delete` запрещён всегда — он необратим.

На оба списка есть тесты (`go test`), включая проверку, что сам инструмент `bash`
действительно возвращает отказ, а не только что функция это умеет.

### Что ещё внутри

| | |
|---|---|
| Инструменты | `read`, `write`, `edit` (точная уникальная замена), `bash` (`cmd /c`) |
| Контекст | `AGENTS.md` из каталога и выше, `%USERPROFILE%\.pi32\SYSTEM.md` |
| Скиллы | `*.md` из `%USERPROFILE%\.pi32\skills` и `<проект>\.pi32\skills`, вызов `/имя аргументы` |
| Компакция | авто при ~140 тыс. символов, вручную `/compact` |
| Сессии | `%USERPROFILE%\.pi32\sessions\*.jsonl`, `-c`, `/sessions`, `/fork`, `/export`, `/resume` |
| Скрипты | `--mode json` — события `tool` / `result` / `error`, по объекту на строку |

Флаги: `-p "задача"`, `-c`, `-m`, `--key`, `--url`, `--ask`, `--no-stream`, `--max-steps N`.

Внутри окна: `URL`, `Модель`, `Ключ` (точками), `Сохранить` с проверкой ключа,
`Экспорт` в markdown, `Новая` сессия, `Проверить ПК`, `Отправить`.

### Почему это не 1:1 копия pi

pi — это 41,7 МБ TypeScript в шести пакетах и 7,8 тысяч коммитов. Три его части на
32-битной Win7 не воспроизводятся в принципе:

- **Расширения.** Модули pi — TypeScript, который грузит jiti внутри Node/Bun. На Win7 x86
  нет ни Node 22, ни Bun. Свой движок (goja) возможен, но API будет другим, а пакеты pi
  несовместимы — это уже не 1:1.
- **TUI.** pi рисует дифференциально в truecolor с курсивом. Консоль Win7 даёт 16 цветов
  и не различает Shift+Tab — это признаёт даже форк pi7.
- **SDK и пакеты.** TS-библиотека и npm-экосистема требуют того же рантайма.

Что совпадает по смыслу: цикл агента, четыре инструмента, контекст из `AGENTS.md`,
скиллы, сессии с форком и экспортом, компакция, JSON-события, `-p` для скриптов,
подтверждения перед изменениями.

### Ограничения

- **Нет песочницы.** Инструменты работают с правами процесса. `--ask` — минимальная
  страховка, полноценной модели разрешений нет.
- **Нет MCP, расширений и пакетов** — см. выше.
- **TLS.** Go берёт корневые сертификаты из хранилища Windows. На Win7 без обновлений
  это часто отваливается: нужны KB3140245 (TLS 1.2), KB4474419 и KB4490628 (SHA-2).
  Крайняя мера — `set PI32_INSECURE=1`.
- **Консоль.** Вывод намеренно ASCII-friendly: Win7-conhost ломает UTF-8 и цвета.
  Для приличного вида — ConEmu и `chcp 65001`.

### Сборка

Нужен **Go 1.20.x** — 1.21+ выкинул поддержку Windows 7.

```bat
set GO120=C:\Tools\go1.20.14\go\bin\go.exe
build.cmd
```

### Поиск / keywords

**English:** x86 AI agent · 32-bit AI coding agent for Windows 7 · retro PC AI agent · single `.exe` LLM agent without Node.js, Python or Electron · CLI + GUI · OpenAI, OpenRouter, Ollama, LM Studio, OpenCode Go · Go.

**Русский:** ИИ-агент для кодинга на Windows 7 x86 · агент для старого ноутбука · один exe без Node и Python · проверка и ускорение Windows 7.

### Лицензия

MIT — см. [LICENSE](LICENSE).

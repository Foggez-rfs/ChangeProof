# Архитектура ChangeProof

Документ описывает внутреннее устройство проекта: назначение пакетов, потоки данных, ключевые технические решения и правила, которых следует придерживаться при изменении кода. Пользовательская документация находится в [README.md](README.md); здесь рассматривается только реализация.

---

## Содержание

1. [Обзор системы](#1-обзор-системы)
2. [Пакеты и их ответственность](#2-пакеты-и-их-ответственность)
3. [Потоки данных](#3-потоки-данных)
4. [Ключевые технические решения](#4-ключевые-технические-решения)
5. [Типовые задачи изменения кода](#5-типовые-задачи-изменения-кода)
6. [Конвенции кода](#6-конвенции-кода)
7. [Тестирование](#7-тестирование)
8. [Локальная среда разработки](#8-локальная-среда-разработки)
9. [Рекомендуемый порядок изучения кода](#9-рекомендуемый-порядок-изучения-кода)

---

## 1. Обзор системы

ChangeProof состоит из трёх слоёв: CLI (`cmd/changeproof`), доменных пакетов (`internal/*`) и встроенного веб-интерфейса (`internal/web` + `web/*`).

```
                        CLI (cmd/changeproof)
  init-key ──► internal/integrity   (пара ключей Ed25519 + pin)
  snapshot ──► scanner ──► snapshot ──► storage ──► integrity.SignFile
              (обход)      (SHA-256)   (JSON на диск, через filetx)
  verify ────► integrity (pin/fingerprint, подпись) ──► checker ──► reporter
                                        │                │
                                        │           код выхода (--fail-on)
  web ───────► internal/web (только чтение) ──► браузер (web/static, web/templates)
```

- **Baseline** — JSON-файл (`baseline.json`) со списком файлов, директорий и символических ссылок и их SHA-256; подпись — `baseline.sig` (Ed25519).
- **Замена пары артефактов** — транзакция: журнал `*.transaction` → rename → маркер `.committed` → очистка; сбой на любом шаге откатывается при следующем запуске.
- **Веб-панель** — читает те же артефакты и CLI-хранилища только на чтение и отображает их в браузере; режим «Наблюдение» следит за произвольной папкой без ключей и Baseline.

---

## 2. Пакеты и их ответственность

| Пакет / каталог | Ответственность |
|---|---|
| `cmd/changeproof` | Точка входа, маршрутизация команд, флаги, CLI-логика snapshot/verify, транзакция Baseline |
| `internal/snapshot` | Структуры Baseline (JSON-контракт), хеширование SHA-256 с защитой от гонок чтения |
| `internal/scanner` | Рекурсивный обход директорий: файлы, директории, symlink |
| `internal/storage` | Чтение/запись Baseline, валидация путей (path traversal) |
| `internal/integrity` | Ed25519: генерация ключей, подпись, проверка, pinning, ротация; права на закрытый ключ (Unix/Windows) |
| `internal/checker` | Сравнение диска с Baseline, статусы проверки |
| `internal/reporter` | Текстовый и JSON-отчёты, сводка по статусам |
| `internal/config` | Scope-файл: загрузка, нормализация путей, строгая валидация |
| `internal/filetx` | Атомарная запись, журналы транзакций, резервные копии, лимиты чтения, fsync каталога |
| `internal/collectors` | Сбор системной информации (команда `collect` и панель) |
| `internal/web` | Веб-панель: маршруты, состояние, проверка, наблюдение, API CLI-хранилищ |
| `internal/version` | Единое значение версии (прошивается `-ldflags`) |
| `web` | Встраиваемые ресурсы панели: шаблоны, стили, JS |

Пакеты `internal/session`, `internal/changes` и `internal/journal` используются CLI и панелью: сеансы настройки, заявки на изменения и append-only журнал соответственно.

---

## 3. Потоки данных

### 3.1 Создание Baseline (`snapshot`)

1. `cli_flags.go` разбирает аргументы; `--root` обязателен, пути из scope-файла нормализуются относительно его каталога.
2. `scanner` выполняет три обхода корня: файлы, директории, symlink.
3. Для каждого файла `snapshot.CalculateHash` вычисляет SHA-256: свойства файла сверяются до и после чтения — содержимое, изменённое во время сканирования, не попадает в снимок.
4. `storage.SaveSnapshot` пишет JSON атомарно; `integrity.SignFile` подписывает содержимое закрытым ключом.
5. `recovery.go` заменяет пару «Baseline + подпись» транзакцией (см. раздел 4.2).

### 3.2 Проверка (`verify`)

1. Проверяется доверенный якорь: pin-файл или `--trusted-key-sha256` (сравнение в постоянном времени). До подтверждения доверия локальные файлы не изменяются.
2. Только после этого выполняется восстановление журнала транзакции.
3. `integrity.VerifyFile` проверяет подпись Baseline.
4. `checker.CheckSnapshot` сравнивает диск с Baseline и находит новые объекты.
5. `reporter` печатает отчёт, при `--report` пишет JSON атомарно; код выхода определяется фильтром `--fail-on`.

### 3.3 Веб-панель и наблюдение

- Панель читает артефакты только на чтение; сводка Baseline кэшируется по времени модификации файла.
- `/api/sessions`, `/api/requests` и `/api/journal` читают те же каталоги и файл журнала, что и CLI; пути задаются `--sessions-dir`, `--requests-dir`, `--journal-file`.
- Клиентский модуль `workspace.js` показывает сводку, таблицы, фильтры и экспорт JSON; журнал всегда проверяется при чтении.
- Проверка выполняется в фоновом горутине: по таймеру `--check-interval` и по кнопке; параллельные проверки исключаются флагом `checking`.
- Наблюдение (`watch.go`) делает снимок папки (хеш каждого файла), по сканам вычисляет diff (ADDED/CHANGED/REMOVED); состояние защищено отдельным мьютексом, скан не блокирует опрос API.

---

## 4. Ключевые технические решения

### 4.1 Атомарная запись

Все значимые файлы (Baseline, подпись, pin, журналы, отчёт) пишутся через `internal/filetx`: временный файл в том же каталоге → chmod → запись → fsync → rename → fsync каталога (`SyncDir`, на Windows — заглушка). Прямая запись поверх существующих артефактов запрещена конвенцией.

### 4.2 Транзакции

Замена пары «Baseline + подпись» и операций с ключами оформлена как транзакция:

```
резервные копии → журнал <файл>.transaction → изменения (rename) → маркер .committed → очистка
```

При сбое до маркера коммита восстановление (`recover*`) возвращает прежнее состояние. Пути из журнала проверяются через `filetx.PathHasTempPrefix` — подмена путей в журнале не позволяет выйти за пределы каталога артефактов. Ключевая пара (создание и ротация) использует тот же паттерн в `internal/integrity`.

### 4.3 Обращение с ключами

- закрытый ключ принудительно `0600` (Unix) или ACL одной учётной записи через `icacls` (Windows);
- байты ключа затираются в памяти после использования (`zeroBytes`);
- `init-key` отказывается перезаписывать существующие ключи; `rotate-key` валидирует пару до замены и резервирует старую;
- отпечатки сравниваются в постоянном времени (`crypto/subtle`).

### 4.4 Отказ от внешних зависимостей

`go.mod` не содержит require-строк: проект сознательно держится на стандартной библиотеке. Это упрощает аудит, сборку и поддержку.

---

## 5. Типовые задачи изменения кода

| Задача | Файл(ы) |
|---|---|
| Новая или изменённая CLI-команда, флаги | `cmd/changeproof/cli_flags.go` (флаги), `cmd/changeproof/main.go` (ветка в `run()`, справка в `printUsage`) |
| Логика создания Baseline, предупреждения о путях | `cmd/changeproof/snapshot_cmd.go` |
| Коды выхода, `--fail-on`, JSON-отчёт verify | `cmd/changeproof/verify_cmd.go` |
| Транзакция замены пары «Baseline + подпись» | `cmd/changeproof/recovery.go` |
| Формат Baseline (структуры JSON) | `internal/snapshot/snapshot.go` |
| Хеширование файлов | `internal/snapshot/snapshot.go` (`CalculateHash`) |
| Чтение/запись Baseline, path traversal | `internal/storage/storage.go` |
| Подпись, ключи, pin, ротация | `internal/integrity/integrity.go` |
| Права на закрытый ключ (Unix/Windows) | `internal/integrity/privatekey_unix.go`, `privatekey_windows.go` |
| Статусы проверки | `internal/checker/checker.go` (константы) |
| Логика сравнения диска с Baseline | `internal/checker/checker.go` (`CheckSnapshot`) |
| Отчёты и сводка | `internal/reporter/reporter.go` |
| Scope-файл | `internal/config/scope.go` |
| Сеансы настройки (модели, статусы, хранилище) | `internal/session/store.go` |
| Снимки настроек «до/после» (парсер «ключ=значение») | `internal/session/capture.go` |
| CLI-команды session (start/status/capture/end) | `cmd/changeproof/session_cmd.go` |
| Заявки на изменения (модели, статусы, хранилище) | `internal/changes/store.go` |
| CLI-команды request (create/list/show/approve/reject/apply/link) | `cmd/changeproof/request_cmd.go` |
| Журнал действий: append-only JSONL, цепочка SHA-256, якорь хвоста, verify | `internal/journal/journal.go`, `cmd/changeproof/journal_cmd.go` |
| Сбор системной информации | `internal/collectors/system/` (`system_linux.go`, `system_windows.go`) |
| Атомарная запись, журналы, лимиты, fsync | `internal/filetx/` |
| Версия программы | `internal/version/version.go` |
| Маршруты и запуск веб-сервера, security-заголовки | `internal/web/server.go` |
| Состояние панели, `/api/status`, `/api/check*`, троттлинг | `internal/web/state.go` |
| `/api/sessions`, `/api/requests`, `/api/journal` | `internal/web/workspace.go` |
| Проверка подписи/состояния для панели | `internal/web/check.go` |
| Наблюдение за папкой | `internal/web/watch.go` |
| Разметка панели | `web/templates/dashboard.html` |
| Логика клиента панели | `web/static/js/app.js` |
| Сводка, таблицы, фильтры и экспорт CLI-данных | `web/static/js/workspace.js` |
| Стили панели | `web/static/css/style.css` |
| Встраивание статики в бинарник | `web/assets.go` |
| Docker | `Dockerfile`, `docker-compose.yml`, `.dockerignore` |
| Демо-сценарий одним запуском (сборка, ключи, снимок, взлом, проверка) | `scripts/demo.sh` (Unix), `scripts/demo.ps1` (Windows, ASCII — см. комментарий в файле) |
| CI и релизы | `.github/workflows/build.yml` |

При добавлении нового файла или пакета таблицу необходимо дополнить.

---

## 6. Конвенции кода

1. **Атомарная запись на диск** — только через `internal/filetx`.
2. **Транзакции** — единый паттерн (раздел 4.2); откат выполняется с проверкой путей через `filetx.PathHasTempPrefix`.
3. **Тексты ошибок** — на русском, через `fmt.Errorf("...: %w", err)`; цепочка ошибок сохраняется.
4. **Статусы checker** — публичный контракт. Новый статус требует правок в `checker.go`, `reporter.go`, `verify_cmd.go` (`failOnTokens`) и `web/static/js/app.js` (badge/chip).
5. **Версия** — только `internal/version`; дублирование строкой в шаблонах недопустимо (панель получает `{{.Version}}`).
6. **Панель только на чтение** — `internal/web` не выполняет записей в артефакты.
7. **Форматирование** — код проходит `gofmt -l .` без вывода; `go vet ./...` без замечаний.

---

## 7. Тестирование

Тесты располагаются рядом с кодом (`<файл>_test.go`). Используемые подходы:

- HTTP-обработчики проверяются через `net/http/httptest`, реальная сеть не используется;
- транзакции и восстановление проверяются на имитации сбоев (прерванная ротация, битые журналы);
- fuzz-цель `FuzzLoadSnapshot` (`internal/storage`) проверяет парсер Baseline на произвольных входах;
- файловые тесты используют `t.TempDir()` и не зависят от окружения;
- CI запускает `go test -race -count=1 ./...` на Linux и Windows.

Локальный прогон:

```bash
gofmt -w .
go vet ./...
go test -race -count=1 ./...
```

---

## 8. Локальная среда разработки

Каталог `data/` игнорируется Git и используется для локальных экспериментов (бинарник, ключи, демо-папки).

```bash
mkdir -p data/demo/monitored/configs data/demo/state
go build -o data/bin/changeproof ./cmd/changeproof
cd data/demo
../bin/changeproof init-key --pin
../bin/changeproof snapshot --root monitored --baseline state/baseline.json --signature state/baseline.sig
../bin/changeproof web --address 127.0.0.1:8080 \
  --baseline state/baseline.json --signature state/baseline.sig \
  --public-key keys/baseline_public.key --pin-file keys/baseline_public.key.pin
```

На Windows при сборке указывайте суффикс `.exe` (`go build -o data/bin/changeproof.exe ...`): файл без расширения Windows запустить не сможет и вместо запуска покажет диалог «С помощью чего вы хотите открыть этот файл». Готовый сценарий проверки демо-цикла — `scripts/demo.ps1` (Windows) и `scripts/demo.sh` (Unix).

Ручной сценарий проверки после правок в `internal/integrity` или транзакциях:

```bash
# изменение файла → verify возвращает код 3; восстановление файла → код 0
echo changed >> monitored/configs/app.conf
../bin/changeproof verify --baseline state/baseline.json --signature state/baseline.sig \
  --public-key keys/baseline_public.key --pin-file keys/baseline_public.key.pin
```

---

## 9. Рекомендуемый порядок изучения кода

1. `cmd/changeproof/main.go` — перечень команд и их маршрутизация.
2. `cmd/changeproof/snapshot_cmd.go` → `internal/snapshot` → `internal/storage` — как создаётся Baseline.
3. `cmd/changeproof/verify_cmd.go` → `internal/checker` — как Baseline проверяется.
4. `cmd/changeproof/recovery.go` и `internal/filetx` — надёжность записи и транзакции.
5. `internal/web/server.go` и `web/static/js/app.js` — как результаты попадают в панель.

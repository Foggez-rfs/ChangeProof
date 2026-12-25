# Карта кода ChangeProof

Документ для быстрой навигации: от задачи — к файлу. Обновляется при изменении структуры.

## Архитектура за 5 минут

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

- **Baseline** — JSON (`baseline.json`) со списком файлов/директорий/symlink и их SHA-256; подпись `baseline.sig` (Ed25519).
- **Замена пары артефактов** — транзакция: журнал `*.transaction` → rename → маркер `.committed` → очистка; при сбое на любом шаге — откат.
- **Панель** — читает те же артефакты только на чтение и показывает их в браузере.

## «Хочу поменять X» — куда идти

| Задача | Файл(ы) |
|---|---|
| Новая/изменённая CLI-команда, флаги | `cmd/changeproof/cli_flags.go` (флаги), `cmd/changeproof/main.go` (ветка в `run()`, справка в `printUsage`) |
| Логика создания Baseline, предупреждения о путях | `cmd/changeproof/snapshot_cmd.go` |
| Коды выхода, `--fail-on`, JSON-отчёт verify | `cmd/changeproof/verify_cmd.go` |
| Транзакция замены baseline+подписи, откат | `cmd/changeproof/recovery.go` |
| Формат Baseline (структуры JSON) | `internal/snapshot/snapshot.go` |
| Хеширование файлов (SHA-256) | `internal/snapshot/snapshot.go` (`CalculateHash`) |
| Чтение/запись Baseline, проверка путей (traversal) | `internal/storage/storage.go` |
| Подпись, проверка подписи, ключи, pin, ротация | `internal/integrity/integrity.go` |
| Права на закрытый ключ (Unix/Windows) | `internal/integrity/privatekey_unix.go`, `privatekey_windows.go` |
| Статусы проверки (CHANGED, UNEXPECTED, …) | `internal/checker/checker.go` (константы) |
| Логика сравнения диска с Baseline | `internal/checker/checker.go` (`CheckSnapshot`) |
| Текстовый/JSON-отчёт, сводка | `internal/reporter/reporter.go` |
| Скоуп-файл (`--scope`) | `internal/config/scope.go` |
| Сбор системной информации (`collect`, панель) | `internal/collectors/system/` (версия ОС: `system_linux.go`, `system_windows.go`) |
| Атомарная запись, журналы, backup-копии, лимиты чтения | `internal/filetx/filetx.go` |
| Версия программы | `internal/version/version.go` (переопределяется через `-ldflags`) |
| Маршруты и запуск веб-сервера | `internal/web/server.go` |
| Обработчики `/api/status`, `/api/check*`, кэш Baseline | `internal/web/state.go` |
| Проверка подписи/состояния для панели | `internal/web/check.go` |
| Наблюдение за произвольной папкой (ADDED/CHANGED/REMOVED) | `internal/web/watch.go` + вкладка «Наблюдение» в `web/templates/dashboard.html` |
| Разметка панели | `web/templates/dashboard.html` |
| Логика клиента панели (опрос, отрисовка) | `web/static/js/app.js` |
| Стили панели | `web/static/css/style.css` (живая панель — блок в конце) |
| Встраивание статики в бинарник | `web/assets.go` |
| Docker, порты, тома | `Dockerfile`, `docker-compose.yml`, `.dockerignore` |
| CI (тесты, сборка, Release по тегу) | `.github/workflows/build.yml` |

## Конвенции (что выдерживать при правках)

1. **Атомарная запись на диск** — только через `internal/filetx`: temp-файл в том же каталоге → fsync → rename. Прямые `os.WriteFile` поверх существующих артефактов не добавлять.
2. **Транзакции** — паттерн единый: журнал `<файл>.transaction` → действия → маркер `.committed` → очистка; откат в `recover*` с проверкой путей через `filetx.PathHasTempPrefix`.
3. **Тексты ошибок** — по-русски, через `fmt.Errorf("...: %w", err)` (обёртывание сохранять).
4. **Статусы checker** — публичный контракт: попадают в README, `--fail-on`, JSON-отчёт и панель. Новый статус = правки в `checker.go` + `reporter.go` + `verify_cmd.go` (failOnTokens) + `web/static/js/app.js` (badge/chip).
5. **Версия** — только `internal/version`; не дублировать в шаблонах строкой (панель получает `{{.Version}}` из `version.Version`).
6. **Панель только на чтение** — никаких записей артефактов из `internal/web`.
7. **Тесты** — рядом с кодом (`<файл>_test.go`); сетевые тесты не нужны: HTTP проверяется через `httptest`.

## Запуск проверок

```bash
gofmt -w .            # форматирование
go vet ./...
go test -race ./...
go build -o changeproof ./cmd/changeproof
```

## Локальное демо-окружение (gitignored `data/`)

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

## С чего начинать чтение кода

1. `cmd/changeproof/main.go` — все команды и их маршрутизация.
2. `cmd/changeproof/snapshot_cmd.go` → `internal/snapshot` → `internal/storage` — как рождается Baseline.
3. `cmd/changeproof/verify_cmd.go` → `internal/checker` — как он проверяется.
4. `cmd/changeproof/recovery.go` + `internal/filetx` — надёжность записи.
5. `internal/web/server.go` + `web/static/js/app.js` — как панель это показывает.

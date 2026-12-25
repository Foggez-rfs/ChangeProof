# ChangeProof

**ChangeProof** — инструмент для обнаружения и проверки изменений файлов и состояния ИТ-инфраструктуры.

Разрабатывается на Go и предназначен для системных администраторов и специалистов по инфраструктуре.

## Возможности

- Создание базовых снимков состояния (Baseline).
- Сканирование файлов, директорий и символических ссылок.
- Обнаружение добавленных, изменённых и удалённых файлов.
- Проверка целостности с использованием SHA-256 и Ed25519.
- Закрепление доверенного открытого ключа (pinning).
- Поддержка ротации ключей с резервным копированием.
- Формирование текстовых и JSON-отчётов о результатах проверки.
- Коды выхода для автоматизации (cron, CI, мониторинг).
- Сбор системной информации Windows и Linux (`collect`).
- **Живая веб-панель** с автопроверкой и данными в реальном времени.
- **Наблюдение за папкой** в панели: укажите путь — панель покажет новые, изменённые и удалённые файлы (без ключей и Baseline).
- Официальные Docker-образы и docker-compose.

## Поддерживаемые платформы

- Windows x64
- Linux x64

## Установка

Готовые сборки публикуются в разделе [Releases](https://github.com/Foggez-rfs/ChangeProof/releases) при каждом теге `v*` вместе с `SHA256SUMS.txt`.

После скачивания проверьте контрольную сумму исполняемого файла:

```bash
sha256sum -c SHA256SUMS.txt
```

Для сборки из исходного кода требуется Go 1.27 или новее:

```bash
go build -o changeproof ./cmd/changeproof
```

## Быстрый запуск

```bash
./changeproof init-key --pin
./changeproof snapshot --root /etc/monitoring
./changeproof verify --trusted-key-sha256 "<trusted fingerprint>"
```

Отпечаток открытого ключа необходимо сохранить отдельно и проверить по доверенному каналу. Не храните его вместе с изменяемым Baseline и открытым ключом.

> **Важно:** корневая директория обязательна (`--root` или `--scope`) — путь по умолчанию на тестовые данные не устанавливается.

## Основные команды

| Команда | Назначение |
|---|---|
| `init-key` | Создание пары ключей (и pin-файла) |
| `snapshot` | Создание Baseline |
| `verify` | Проверка изменений и целостности |
| `rotate-key` | Ротация ключей |
| `collect` | Системная информация в JSON |
| `web` | Живая веб-панель |
| `version` | Версия программы |
| `help` | Справка |

## Коды выхода `verify`

| Код | Значение |
|---|---|
| `0` | Отклонений нет |
| `1` | Ошибка выполнения (подпись не проверена, файлы недоступны) |
| `2` | Ошибка параметров |
| `3` | Обнаружены отклонения от Baseline |

Набор статусов, дающих код `3`, настраивается флагом `--fail-on`:

```bash
changeproof verify ... --fail-on changed,missing,unexpected
changeproof verify ... --fail-on all      # включая inconclusive
changeproof verify ... --fail-on none     # всегда 0
```

Доступные статусы: `changed`, `missing`, `unexpected`, `unexpected-directory`, `directory-missing`, `unexpected-symlink`, `symlink-changed`, `inconclusive`, `all`, `none`.

## JSON-отчёт

`verify --report report.json` сохраняет атомарно записанный отчёт:

```json
{
  "checked_at": "2026-12-25T12:00:00Z",
  "results": [
    {"file_path": "/etc/monitoring/config.txt", "status": "CHANGED", "old_hash": "…", "current_hash": "…", "message": "Обнаружено изменение файла"}
  ],
  "summary": {
    "matched": 10, "changed": 1, "missing": 0, "inconclusive": 0,
    "unexpected": 0, "unexpected_directory": 0, "directory_missing": 0,
    "unexpected_symlink": 0, "symlink_changed": 0
  }
}
```

## Scope-файл

Общий конфигурационный файл для `snapshot`, `verify` и `web`:

```json
{
  "root": "/srv/monitoring",
  "baseline": "state/baseline.json",
  "signature": "state/baseline.sig",
  "private_key": "keys/baseline_private.key",
  "public_key": "keys/baseline_public.key",
  "pin_file": "keys/baseline_public.key.pin",
  "report": "state/report.json"
}
```

- Относительные пути считаются от **каталога scope-файла**, а не от текущей директории.
- Обязательные поля: `root`, `baseline`, `signature`; остальные необязательны.
- Неизвестные поля запрещены (защита от опечаток).
- Подключение: `changeproof verify --scope myscope.json`.

## Живая веб-панель

```bash
changeproof web --baseline state/baseline.json --signature state/baseline.sig --public-key keys/baseline_public.key --pin-file keys/baseline_public.key.pin
```

- По умолчанию панель доступна **только на loopback** (`127.0.0.1:8080`).
- Показывает реальные данные: количество файлов/директорий в Baseline, сведения о хосте, время работы.
- Автопроверка каждые 60 секунд (`--check-interval 30s`, `0` — отключить) и по кнопке «Проверить сейчас».
- Результаты проверки (подпись, статусы файлов) обновляются в браузере автоматически.
- Панель работает **только на чтение** и не имеет аутентификации — не публикуйте её в недоверенные сети.
- Вкладка **«Наблюдение»**: укажите путь к папке — панель делает снимок и при сканах показывает ADDED/CHANGED/REMOVED. Сканы — кнопкой или тем же таймером, что и автопроверка (`--check-interval`).
- Для доступа извне (например, в контейнере) используйте `--allow-non-loopback` явно.

## Docker

### Сборка и запуск панели

```bash
docker build -t changeproof .
docker run --rm -p 127.0.0.1:8080:8080 -v "$PWD/data:/data" changeproof
```

Панель внутри контейнера слушает `0.0.0.0:8080` (иначе опубликованный порт не работает); публикация порта на `127.0.0.1` хоста сохраняет модель «только локальный доступ».

### Подготовка артефактов в контейнере

```bash
mkdir -p data monitored

# Ключи и pin
docker run --rm -v "$PWD/data:/data" changeproof \
  init-key --pin \
  --private-key /data/baseline_private.key \
  --public-key /data/baseline_public.key

# Baseline мониториремой директории (только чтение)
docker run --rm -v "$PWD/data:/data" -v "$PWD/monitored:/monitored:ro" changeproof \
  snapshot --root /monitored \
  --baseline /data/baseline.json \
  --signature /data/baseline.sig

# Проверка
docker run --rm -v "$PWD/data:/data" changeproof \
  verify \
  --baseline /data/baseline.json \
  --signature /data/baseline.sig \
  --public-key /data/baseline_public.key \
  --pin-file /data/baseline_public.key.pin
```

Или одной командой через compose:

```bash
docker compose up
```

> **Безопасность:** не монтируйте закрытый ключ в контейнер панели — ей достаточно открытого ключа, pin-файла, Baseline и подписи.

### docker-compose

`docker-compose.yml` собирает образ, публикует панель на `127.0.0.1:8080` и монтирует `./data` в `/data`.

## Безопасность

ChangeProof использует SHA-256 для контроля целостности файлов и Ed25519 для цифровой подписи Baseline.

Для проверки доверия к открытому ключу поддерживается закрепление SHA-256 fingerprint (сравнение в постоянном времени). Закрытый ключ и доверенный отпечаток должны храниться в защищённых местах с ограниченным доступом.

- На Unix права закрытого ключа принудительно устанавливаются в `0600`.
- На Windows ACL ограничивается через `icacls` только текущей учётной записью.
- Чтение Baseline/подписей/ключей ограничено по размеру (защита от OOM).
- Запись Baseline, подписи и журналов транзакций выполняется атомарно (tmp + rename + fsync) с восстановлением после сбоев.
- Baseline переносим только между машинами одной ОС: пути хранятся в нативном формате (в Windows — с `\`).

Про сообщение об уязвимостях — см. [SECURITY.md](SECURITY.md).

## Ограничения текущей версии

- Удалённый сбор состояния серверов не реализован (пакеты `internal/session`, `internal/comparison`, `internal/changes` — фундамент для будущих версий).
- Полноценное управление серверами не реализовано.
- Автоматическое применение конфигураций не реализовано.
- Веб-панель работает только с одним локальным Baseline.

ChangeProof v0.1.0 — экспериментальный выпуск. Возможности и интерфейсы могут изменяться в последующих версиях.

## Разработка

```bash
gofmt -l .            # форматирование (CI проверяет)
go vet ./...
go test -race ./...
docker build -t changeproof .
```

Навигация по коду — [ARCHITECTURE.md](ARCHITECTURE.md) («хочу поменять X — куда идти»). Заметки соло-разработчика — [CONTRIBUTING.md](CONTRIBUTING.md), история — [CHANGELOG.md](CHANGELOG.md).

## Технологии

Go · HTML · CSS · JavaScript · SHA-256 · Ed25519 · Docker

## Лицензия

Проект распространяется по лицензии [MIT](LICENSE).

## Автор

**Foggez-rfs** · [GitHub](https://github.com/Foggez-rfs)

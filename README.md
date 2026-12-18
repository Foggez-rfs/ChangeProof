# ChangeProof

**ChangeProof** — инструмент для обнаружения и проверки изменений файлов и состояния IT-инфраструктуры.

Разрабатывается на Go для системных администраторов.

## Возможности

- Создание базовых снимков (Baseline).
- Сканирование файлов и директорий.
- Обнаружение добавленных, изменённых и удалённых файлов.
- Проверка целостности с помощью Ed25519.
- Формирование отчётов.
- Базовый сбор системной информации Windows и Linux.
- Локальная веб-панель.

## Установка

Сборки Windows amd64 и Linux amd64 подготовлены для релиза `v1.0.0`. Пока релиз находится в черновике, скачивание может быть недоступно; после публикации проверяйте бинарные файлы по `SHA256SUMS.txt` из раздела [Releases](https://github.com/Foggez-rfs/ChangeProof/releases/tag/v1.0.0).

Для сборки из исходного кода требуется Go 1.27 или новее:

```powershell
go build -o changeproof.exe ./cmd/changeproof
```

Команды используют относительные пути к данным и ключам, поэтому запускайте программу из корня репозитория:

```powershell
.\changeproof.exe init-key --pin
.\changeproof.exe snapshot
.\changeproof.exe verify --trusted-key-sha256 "<отпечаток, сохраненный отдельно>"
```

Закрепление открытого ключа:

```powershell
.\changeproof.exe init-key --pin --private-key "C:\ChangeProof\keys\private.key" --public-key "C:\ChangeProof\keys\public.key" --pin-file "C:\ChangeProof\keys\public.key.pin"
.\changeproof.exe verify --baseline "C:\ChangeProof\state\baseline.json" --signature "C:\ChangeProof\state\baseline.sig" --public-key "C:\ChangeProof\keys\public.key" --pin-file "C:\ChangeProof\trust\public.key.pin" --report "C:\ChangeProof\state\report.json"
```

`--pin-file` должен храниться отдельно от изменяемого baseline и открытого ключа. Для независимого trust anchor предпочтительно передавать SHA-256 fingerprint, предварительно сверенный по доверенному каналу:

```powershell
.\changeproof.exe verify --baseline "C:\ChangeProof\state\baseline.json" --signature "C:\ChangeProof\state\baseline.sig" --public-key "C:\ChangeProof\keys\public.key" --trusted-key-sha256 "<проверенный fingerprint>"
```

Ротация ключей сохраняет резервные копии старой пары:

```powershell
.\changeproof.exe rotate-key --private-key "C:\ChangeProof\keys\private.key" --public-key "C:\ChangeProof\keys\public.key" --backup-dir "C:\ChangeProof\keys\backups"
```

Для длительной локальной настройки можно использовать JSON scope-файл:

```json
{
  "root": "C:\\Server",
  "baseline": "C:\\ChangeProof\\state\\baseline.json",
  "signature": "C:\\ChangeProof\\state\\baseline.sig",
  "private_key": "C:\\ChangeProof\\keys\\private.key",
  "public_key": "C:\\ChangeProof\\keys\\public.key",
  "pin_file": "C:\\ChangeProof\\trust\\public.key.pin",
  "report": "C:\\ChangeProof\\state\\report.json"
}
```

```powershell
.\changeproof.exe snapshot --scope "C:\ChangeProof\scope.json"
.\changeproof.exe verify --scope "C:\ChangeProof\scope.json"
```

Относительные пути в `scope.json` разрешаются относительно самого файла конфигурации. Не храните pin в каталоге, доступном на запись вместе с baseline или публичным ключом.

Пути можно задавать явно на Windows или Linux:

```powershell
.\changeproof.exe snapshot --root "C:\Server" --baseline "C:\ChangeProof\baseline.json" --signature "C:\ChangeProof\baseline.sig" --private-key "C:\ChangeProof\keys\private.key"
.\changeproof.exe verify --baseline "C:\ChangeProof\baseline.json" --signature "C:\ChangeProof\baseline.sig" --public-key "C:\ChangeProof\keys\public.key" --trusted-key-sha256 "<проверенный fingerprint>"
```

## Команды

| Команда | Назначение |
|---|---|
| `init-key` | Создание ключей |
| `snapshot` | Создание Baseline |
| `verify` | Проверка изменений |
| `web` | Запуск веб-панели |

## Технологии

Go · HTML · CSS · JavaScript · Ed25519 · SHA-256

## Статус

**Ранняя разработка.** Релиз `v1.0.0` подготовлен, но пока не опубликован. Возможности удалённого сбора и управления серверами пока не реализованы.

Веб-панель пока демонстрационная. Удалённый сбор состояния и управление серверами не реализованы; автоматическое применение конфигураций не планируется в рамках текущей дорожной карты.

## Планы развития

Ориентировочная дорожная карта до 1 апреля 2027 года; сроки и состав могут измениться по результатам проверок.

- **Декабрь 2026 — январь 2027:** настраиваемые пути и более надёжный CLI; безопасная работа с ключами, baseline и ошибками; расширение тестов.
- **Февраль 2027:** интеграция системного сбора для Linux и Windows, улучшение сравнения состояний и подключение веб-панели к реальным данным.
- **Март 2027:** ограниченный и защищённый удалённый сбор только с зарегистрированных узлов; CI, проверяемые сборки и документация.
- **До 1 апреля 2027:** стабилизация, кроссплатформенные проверки и публичный выпуск при прохождении критериев качества и безопасности.

В дорожной карте нет функций на основе ИИ, автоматического изменения конфигурации или произвольного выполнения команд на удалённых серверах.

## Автор

**Foggez-rfs** · [GitHub](https://github.com/Foggez-rfs)
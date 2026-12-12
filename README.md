# ChangeProof

**ChangeProof** — инструмент для обнаружения и проверки изменений файлов и состояния IT-инфраструктуры.

Проект разрабатывается на Go и предназначен для помощи системным администраторам в контроле целостности и отслеживании изменений.

> Текущая версия: **v1.0.0 — Первый официальный выпуск**

## Возможности

- **Baseline:** создание базового снимка файловой структуры.
- **File Scanning:** сканирование файлов и директорий.
- **Change Detection:** обнаружение изменённых, удалённых и новых файлов.
- **Integrity Verification:** проверка целостности Baseline.
- **Digital Signatures:** криптографическая подпись с использованием Ed25519.
- **Reporting:** формирование отчётов о результатах проверки.
- **System Collector:** базовый сбор системной информации Windows и Linux.
- **Web Interface:** локальная веб-панель.

## Принцип работы

Основной механизм ChangeProof строится вокруг трёх этапов:

1. Создание Baseline — фиксация исходного состояния.
2. Проверка — сканирование текущего состояния и сравнение с Baseline.
3. Отчёт — отображение обнаруженных изменений.

## Технологии

- Go
- HTML
- CSS
- JavaScript
- Ed25519
- SHA-256

## Поддерживаемые платформы

- Windows
- Linux

Выпуск `v1.0.0` содержит готовую сборку для Windows x64. Поддержка Linux реализована на уровне отдельных компонентов, но отдельная Linux-сборка в этом выпуске не предоставляется.

## Установка

Скачайте исполняемый файл `changeproof-windows-amd64.exe` из раздела Releases.

[Скачать ChangeProof v1.0.0](https://github.com/Foggez-rfs/ChangeProof/releases/tag/v1.0.0)

Для запуска откройте PowerShell в папке с программой:

```powershell
.\changeproof-windows-amd64.exe
```

## Команды

```powershell
.\changeproof-windows-amd64.exe init-key
.\changeproof-windows-amd64.exe snapshot
.\changeproof-windows-amd64.exe verify
.\changeproof-windows-amd64.exe web
```

- `init-key` — создание пары криптографических ключей.
- `snapshot` — создание и подписание Baseline.
- `verify` — проверка подписи и изменений.
- `web` — запуск локальной веб-панели.

## Проверка целостности загрузки

В релизе доступен файл `SHA256SUMS.txt`.

Проверить сборку в PowerShell можно командой:

```powershell
Get-FileHash .\changeproof-windows-amd64.exe -Algorithm SHA256
```

Сравните полученное значение с контрольной суммой из `SHA256SUMS.txt`.

## Структура проекта

```text
ChangeProof/
├── cmd/
│   └── changeproof/
├── internal/
│   ├── changes/
│   ├── checker/
│   ├── collectors/
│   ├── comparison/
│   ├── integrity/
│   ├── reporter/
│   ├── scanner/
│   ├── session/
│   ├── snapshot/
│   ├── storage/
│   └── web/
├── testdata/
└── web/
    ├── static/
    └── templates/
```

## Текущее состояние проекта

ChangeProof находится на раннем этапе развития.

В версии 1.0.0 реализованы базовые механизмы создания сним
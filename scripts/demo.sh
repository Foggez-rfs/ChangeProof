#!/usr/bin/env bash
# ChangeProof demo: сборка, ключи, Baseline, взлом, проверка — один запуск, сводка PASS/FAIL.
#
# Запуск: ./scripts/demo.sh [каталог]   (по умолчанию demo)
#
# Скрипт собирает бинарник (если его нет), готовит чистую рабочую папку,
# прогоняет полный цикл обнаружения подмены и проверяет каждый код выхода.

set -u

WORK="${1:-demo}"
BIN="./changeproof"

command -v go >/dev/null 2>&1 || { echo "ERROR: 'go' не найден в PATH. Установите Go 1.27+ или соберите бинарник заранее."; exit 1; }

# --- 1. Сборка (пропускается, если бинарник уже есть) ---
if [ ! -x "$BIN" ]; then
    echo "==> go build -o changeproof ./cmd/changeproof"
    go build -o changeproof ./cmd/changeproof || { echo "ERROR: сборка не удалась"; exit 1; }
fi

# --- 2. Чистая рабочая папка ---
rm -rf "$WORK"
mkdir -p "$WORK/monitored" "$WORK/state" "$WORK/keys"
printf 'port=8080\n' > "$WORK/monitored/app.conf"

PRIV="$WORK/keys/baseline_private.key"
PUB="$WORK/keys/baseline_public.key"
PIN="$PUB.pin"
BASE="$WORK/state/baseline.json"
SIG="$WORK/state/baseline.sig"

FAILS=0
check() { # имя код ожидание
    if [ "$2" -eq "$3" ]; then
        printf 'PASS  %s (exit %s)\n' "$1" "$2"
    else
        printf 'FAIL  %s (exit %s, ожидался %s)\n' "$1" "$2" "$3"
        FAILS=$((FAILS + 1))
    fi
}
check_nonzero() { # имя код
    if [ "$2" -ne 0 ]; then
        printf 'PASS  %s (exit %s)\n' "$1" "$2"
    else
        printf 'FAIL  %s (exit 0, ожидался ненулевой)\n' "$1"
        FAILS=$((FAILS + 1))
    fi
}

# --- 3. Ключи + pin-файл ---
echo
echo "==> init-key --pin"
"$BIN" init-key --private-key "$PRIV" --public-key "$PUB" --pin || { echo "ERROR: init-key не удался"; exit 1; }

# --- 4. Снимок (Baseline + подпись) ---
echo
echo "==> snapshot"
"$BIN" snapshot --root "$WORK/monitored" --private-key "$PRIV" --baseline "$BASE" --signature "$SIG" || { echo "ERROR: snapshot не удался"; exit 1; }

# --- 5. Проверки с ожидаемыми кодами выхода ---
echo
echo "==> verify (чистый файл, ожидается код 0)"
"$BIN" verify --baseline "$BASE" --signature "$SIG" --public-key "$PUB" --pin-file "$PIN"
check "чистый файл проходит" $? 0

echo
echo "==> взлом: дописываем 'evil=true' в наблюдаемый файл"
printf 'evil=true\n' >> "$WORK/monitored/app.conf"

echo
echo "==> verify (ожидается CHANGED, код 3)"
"$BIN" verify --baseline "$BASE" --signature "$SIG" --public-key "$PUB" --pin-file "$PIN"
check "подмена файла обнаружена" $? 3

echo
echo "==> восстанавливаем файл"
printf 'port=8080\n' > "$WORK/monitored/app.conf"

echo
echo "==> verify (ожидается код 0)"
"$BIN" verify --baseline "$BASE" --signature "$SIG" --public-key "$PUB" --pin-file "$PIN"
check "откат принят" $? 0

echo
echo "==> подмена самого Baseline: меняем поле 'size', подпись перестаёт сходиться"
sed -i.bak -E 's/"size": *[0-9]+/"size": 999999/' "$BASE"

echo
echo "==> verify (ожидается ошибка подписи, код не 0)"
"$BIN" verify --baseline "$BASE" --signature "$SIG" --public-key "$PUB" --pin-file "$PIN"
check_nonzero "подделка Baseline отвергнута" $?
rm -f "$BASE.bak"

# --- 6. Сводка ---
echo
if [ "$FAILS" -eq 0 ]; then
    echo "ALL CHECKS PASSED"
else
    echo "$FAILS ПРОВЕРКА(И) ПРОВАЛЕНА(Ы)"
fi

echo
echo "Артефакты: $WORK/keys, $WORK/state/baseline.json + baseline.sig"
echo "Панель:    ./changeproof web --address 127.0.0.1:8080 --baseline $BASE --signature $SIG --public-key $PUB --pin-file $PIN"

exit "$FAILS"

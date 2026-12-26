package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"changeproof/internal/checker"
	"changeproof/internal/filetx"
	"changeproof/internal/integrity"
)

// chdirTemp переносит тест в отдельный каталог, чтобы команды с путями
// по умолчанию не трогали рабочую директорию проекта.
func chdirTemp(t *testing.T) {
	t.Helper()

	workingDirectory := t.TempDir()
	previousDirectory, err := os.Getwd()
	if err != nil {
		t.Fatalf("не удалось получить рабочую директорию: %v", err)
	}

	if err := os.Chdir(workingDirectory); err != nil {
		t.Fatalf("не удалось сменить рабочую директорию: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(previousDirectory); err != nil {
			t.Errorf("не удалось восстановить рабочую директорию: %v", err)
		}
	})
}

func TestRunWithoutCommand(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run(nil, &stdout, &stderr)

	if exitCode != 2 {
		t.Fatalf("ожидался код 2, получен %d", exitCode)
	}

	if !strings.Contains(stdout.String(), "ChangeProof") {
		t.Fatalf("usage не выведен: %q", stdout.String())
	}
}

func TestRunUnknownCommand(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run([]string{"unknown"}, &stdout, &stderr)

	if exitCode != 2 {
		t.Fatalf("ожидался код 2, получен %d", exitCode)
	}

	if !strings.Contains(stderr.String(), "Неизвестная команда") {
		t.Fatalf("ошибка не выведена: %q", stderr.String())
	}
}

func TestRunSnapshotWithoutRoot(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run([]string{"snapshot"}, &stdout, &stderr)

	if exitCode != 2 {
		t.Fatalf("ожидался код 2, получен %d", exitCode)
	}

	if !strings.Contains(stderr.String(), "--root") {
		t.Fatalf("подсказка об обязательном --root не выведена: %q", stderr.String())
	}
}

func TestRunInitKeySuccess(t *testing.T) {
	workingDirectory := t.TempDir()
	previousDirectory, err := os.Getwd()
	if err != nil {
		t.Fatalf("не удалось получить рабочую директорию: %v", err)
	}

	if err := os.Chdir(workingDirectory); err != nil {
		t.Fatalf("не удалось сменить рабочую директорию: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(previousDirectory); err != nil {
			t.Errorf("не удалось восстановить рабочую директорию: %v", err)
		}
	})

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run([]string{"init-key"}, &stdout, &stderr)

	if exitCode != 0 {
		t.Fatalf("ожидался код 0, получен %d: %s", exitCode, stderr.String())
	}

	for _, keyPath := range []string{
		filepath.Join("keys", "baseline_private.key"),
		filepath.Join("keys", "baseline_public.key"),
	} {
		if _, err := os.Stat(keyPath); err != nil {
			t.Fatalf("ключ не создан: %s: %v", keyPath, err)
		}
	}
}

func TestCreateSnapshotSigningFailurePreservesExistingPair(t *testing.T) {
	workingDirectory := t.TempDir()
	previousDirectory, err := os.Getwd()
	if err != nil {
		t.Fatalf("не удалось получить рабочую директорию: %v", err)
	}

	if err := os.Chdir(workingDirectory); err != nil {
		t.Fatalf("не удалось сменить рабочую директорию: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(previousDirectory); err != nil {
			t.Errorf("не удалось восстановить рабочую директорию: %v", err)
		}
	})

	rootDirectoryPath := filepath.Join("testdata", "server")
	if err := os.MkdirAll(rootDirectoryPath, 0755); err != nil {
		t.Fatalf("не удалось создать тестовый корень: %v", err)
	}
	if err := os.WriteFile(filepath.Join(rootDirectoryPath, "config.txt"), []byte("test"), 0600); err != nil {
		t.Fatalf("не удалось создать тестовый файл: %v", err)
	}

	for path, content := range map[string][]byte{
		defaultSnapshotPath:  []byte("old baseline"),
		defaultSignaturePath: []byte("old signature"),
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatalf("не удалось создать каталог: %v", err)
		}
		if err := os.WriteFile(path, content, 0600); err != nil {
			t.Fatalf("не удалось создать старый артефакт: %v", err)
		}
	}

	oldBaseline, err := os.ReadFile(defaultSnapshotPath)
	if err != nil {
		t.Fatalf("не удалось прочитать старый baseline: %v", err)
	}
	oldSignature, err := os.ReadFile(defaultSignaturePath)
	if err != nil {
		t.Fatalf("не удалось прочитать старую подпись: %v", err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run([]string{
		"snapshot",
		"--root", rootDirectoryPath,
		"--baseline", defaultSnapshotPath,
		"--signature", defaultSignaturePath,
	}, &stdout, &stderr)

	if exitCode != 1 {
		t.Fatalf("ожидался код 1, получен %d", exitCode)
	}

	newBaseline, err := os.ReadFile(defaultSnapshotPath)
	if err != nil {
		t.Fatalf("baseline исчез после ошибки: %v", err)
	}
	newSignature, err := os.ReadFile(defaultSignaturePath)
	if err != nil {
		t.Fatalf("подпись исчезла после ошибки: %v", err)
	}

	if !bytes.Equal(oldBaseline, newBaseline) {
		t.Fatal("baseline был изменён до успешного подписания")
	}
	if !bytes.Equal(oldSignature, newSignature) {
		t.Fatal("подпись была изменена после ошибки подписания")
	}
}

func TestParseSnapshotArgsCustomPaths(t *testing.T) {
	var stderr bytes.Buffer
	paths, err := parseSnapshotArgs([]string{
		"--root", "C:/Server",
		"--baseline", "C:/State/baseline.json",
		"--signature", "C:/State/baseline.sig",
		"--private-key", "C:/Keys/private.key",
	}, &stderr)
	if err != nil {
		t.Fatalf("не удалось разобрать параметры: %v", err)
	}

	if paths.RootDirectory != "C:/Server" {
		t.Fatalf("неожиданный root: %s", paths.RootDirectory)
	}
	if paths.SnapshotPath != "C:/State/baseline.json" {
		t.Fatalf("неожиданный baseline: %s", paths.SnapshotPath)
	}
	if paths.SignaturePath != "C:/State/baseline.sig" {
		t.Fatalf("неожиданная подпись: %s", paths.SignaturePath)
	}
	if paths.PrivateKeyPath != "C:/Keys/private.key" {
		t.Fatalf("неожиданный закрытый ключ: %s", paths.PrivateKeyPath)
	}
}

func TestRunSnapshotRejectsUnexpectedArgs(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run([]string{"snapshot", "unexpected"}, &stdout, &stderr)

	if exitCode != 2 {
		t.Fatalf("ожидался код 2, получен %d", exitCode)
	}
}

func TestVerifyRequiresIndependentTrustAnchor(t *testing.T) {
	_, err := verifySnapshot(&bytes.Buffer{}, defaultPaths())
	if err == nil || !strings.Contains(err.Error(), "требуется") {
		t.Fatalf("ожидался отказ без trust anchor, получено: %v", err)
	}
}

func TestRunSnapshotWithCustomPathsSuccess(t *testing.T) {
	workingDirectory := t.TempDir()
	rootDirectory := filepath.Join(workingDirectory, "root")
	baselinePath := filepath.Join(workingDirectory, "state", "baseline.json")
	signaturePath := filepath.Join(workingDirectory, "state", "baseline.sig")
	privateKeyPath := filepath.Join(workingDirectory, "keys", "private.key")
	publicKeyPath := filepath.Join(workingDirectory, "keys", "public.key")

	if err := os.MkdirAll(rootDirectory, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootDirectory, "config.txt"), []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	paths, err := parseInitKeyArgs([]string{
		"--private-key", privateKeyPath,
		"--public-key", publicKeyPath,
	}, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	if err := createKeys(&stdout, paths.PrivateKeyPath, paths.PublicKeyPath); err != nil {
		t.Fatal(err)
	}
	fingerprint, err := integrity.PublicKeyFingerprint(publicKeyPath)
	if err != nil {
		t.Fatal(err)
	}

	customPaths := cliPaths{
		RootDirectory:      rootDirectory,
		SnapshotPath:       baselinePath,
		SignaturePath:      signaturePath,
		PrivateKeyPath:     privateKeyPath,
		PublicKeyPath:      publicKeyPath,
		TrustedFingerprint: fingerprint,
	}
	if err := createSnapshot(&stdout, customPaths); err != nil {
		t.Fatalf("не удалось создать snapshot: %v", err)
	}
	code, err := verifySnapshot(&stdout, customPaths)
	if err != nil {
		t.Fatalf("не удалось проверить snapshot: %v", err)
	}
	if code != 0 {
		t.Fatalf("ожидался код 0 для неизмененного Baseline, получен %d", code)
	}

	if _, err := os.Stat(baselinePath); err != nil {
		t.Fatalf("baseline не создан: %v", err)
	}
	if _, err := os.Stat(signaturePath); err != nil {
		t.Fatalf("подпись не создана: %v", err)
	}
}

func TestParseSnapshotArgsFromScope(t *testing.T) {
	testDirectory := t.TempDir()
	rootDirectory := filepath.Join(testDirectory, "server")
	scopePath := filepath.Join(testDirectory, "scope.json")
	baselinePath := filepath.Join(testDirectory, "baseline.json")
	signaturePath := filepath.Join(testDirectory, "baseline.sig")
	privateKeyPath := filepath.Join(testDirectory, "private.key")

	scopeJSON, err := json.Marshal(map[string]string{
		"root":        rootDirectory,
		"baseline":    baselinePath,
		"signature":   signaturePath,
		"private_key": privateKeyPath,
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(scopePath, scopeJSON, 0600); err != nil {
		t.Fatal(err)
	}

	var stderr bytes.Buffer
	paths, err := parseSnapshotArgs([]string{"--scope", scopePath}, &stderr)
	if err != nil {
		t.Fatalf("не удалось загрузить scope: %v", err)
	}
	if paths.RootDirectory != rootDirectory {
		t.Fatalf("неожиданный root: %s", paths.RootDirectory)
	}
	if paths.SnapshotPath != baselinePath {
		t.Fatalf("неожиданный baseline: %s", paths.SnapshotPath)
	}
	if paths.SignaturePath != signaturePath {
		t.Fatalf("неожиданная подпись: %s", paths.SignaturePath)
	}
	if paths.PrivateKeyPath != privateKeyPath {
		t.Fatalf("неожиданный private key: %s", paths.PrivateKeyPath)
	}
}

func TestCommitSnapshotPairRestoresOldPairAfterFailure(t *testing.T) {
	testDirectory := t.TempDir()
	snapshotPath := filepath.Join(testDirectory, "baseline.json")
	signaturePath := filepath.Join(testDirectory, "baseline.sig")
	nextBaseline := filepath.Join(testDirectory, "baseline.next")
	nextSignature := filepath.Join(testDirectory, "signature.next")

	for path, content := range map[string]string{
		snapshotPath:  "old baseline",
		signaturePath: "old signature",
		nextBaseline:  "new baseline",
	} {
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}

	if err := commitSnapshotPair(nextBaseline, nextSignature, snapshotPath, signaturePath); err == nil {
		t.Fatal("expected second rename to fail")
	}
	for path, want := range map[string]string{
		snapshotPath:  "old baseline",
		signaturePath: "old signature",
	} {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(content) != want {
			t.Fatalf("%s: expected %q, got %q", path, want, content)
		}
	}
	if _, err := os.Stat(snapshotPath + ".transaction"); !os.IsNotExist(err) {
		t.Fatalf("transaction journal was not cleaned: %v", err)
	}
}

func TestRecoverSnapshotPairRestoresAfterInterruptedCommit(t *testing.T) {
	testDirectory := t.TempDir()
	snapshotPath := filepath.Join(testDirectory, "baseline.json")
	signaturePath := filepath.Join(testDirectory, "baseline.sig")
	if err := os.WriteFile(snapshotPath, []byte("new baseline"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(signaturePath, []byte("new signature"), 0600); err != nil {
		t.Fatal(err)
	}

	baselineBackup, baselineExisted, err := filetx.CreateBackupCopy(snapshotPath)
	if err != nil {
		t.Fatal(err)
	}
	signatureBackup, signatureExisted, err := filetx.CreateBackupCopy(signaturePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(baselineBackup, []byte("old baseline"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(signatureBackup, []byte("old signature"), 0600); err != nil {
		t.Fatal(err)
	}

	transaction := snapshotTransaction{
		SnapshotPath:     filepath.Clean(snapshotPath),
		SignaturePath:    filepath.Clean(signaturePath),
		BaselineBackup:   baselineBackup,
		SignatureBackup:  signatureBackup,
		BaselineExisted:  baselineExisted,
		SignatureExisted: signatureExisted,
	}
	if err := filetx.WriteJSONAtomic(snapshotPath+".transaction", ".snapshot-transaction-*.tmp", transaction); err != nil {
		t.Fatal(err)
	}
	if err := recoverSnapshotPair(snapshotPath, signaturePath); err != nil {
		t.Fatal(err)
	}

	for path, want := range map[string]string{
		snapshotPath:  "old baseline",
		signaturePath: "old signature",
	} {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(content) != want {
			t.Fatalf("%s: expected %q, got %q", path, want, content)
		}
	}
}

func TestRunInitKeyPinFileImpliesPin(t *testing.T) {
	chdirTemp(t)

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run([]string{"init-key", "--pin-file", "keys/public.pin"}, &stdout, &stderr)

	if exitCode != 0 {
		t.Fatalf("ожидался код 0, получен %d: %s", exitCode, stderr.String())
	}

	if _, err := os.Stat(filepath.Join("keys", "public.pin")); err != nil {
		t.Fatalf("pin-файл не создан при явном --pin-file: %v", err)
	}
	if !strings.Contains(stdout.String(), "SHA-256 fingerprint") {
		t.Fatalf("отпечаток не выведен: %q", stdout.String())
	}
}

func TestVersionCommand(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	if exitCode := run([]string{"version"}, &stdout, &stderr); exitCode != 0 {
		t.Fatalf("ожидался код 0, получен %d", exitCode)
	}
	if !strings.Contains(stdout.String(), "ChangeProof") {
		t.Fatalf("версия не выведена: %q", stdout.String())
	}

	stdout.Reset()
	if exitCode := run([]string{"--version"}, &stdout, &stderr); exitCode != 0 {
		t.Fatalf("ожидался код 0 для --version, получен %d", exitCode)
	}
}

func TestHelpCommandExitsZero(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	if exitCode := run([]string{"help"}, &stdout, &stderr); exitCode != 0 {
		t.Fatalf("ожидался код 0 для help, получен %d", exitCode)
	}
	if !strings.Contains(stdout.String(), "Команды") {
		t.Fatalf("справка не выведена: %q", stdout.String())
	}

	stdout.Reset()
	if exitCode := run([]string{"--help"}, &stdout, &stderr); exitCode != 0 {
		t.Fatalf("ожидался код 0 для --help, получен %d", exitCode)
	}
}

func TestRunCollectOutputsJSON(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run([]string{"collect"}, &stdout, &stderr)

	if exitCode != 0 {
		t.Fatalf("ожидался код 0, получен %d: %s", exitCode, stderr.String())
	}

	var collected map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &collected); err != nil {
		t.Fatalf("вывод collect не является JSON: %v", err)
	}
	if collected["category"] != "system" {
		t.Fatalf("неожиданная категория: %v", collected["category"])
	}
}

func TestScopeArgValueParsing(t *testing.T) {
	if got := scopeArgValue([]string{"--scope", "a.json"}); got != "a.json" {
		t.Fatalf("неожиданное значение: %q", got)
	}
	if got := scopeArgValue([]string{"--scope=b.json"}); got != "b.json" {
		t.Fatalf("неожиданное значение: %q", got)
	}
	if got := scopeArgValue([]string{"--baseline", "x"}); got != "" {
		t.Fatalf("ожидалось пустое значение, получено %q", got)
	}
}

func TestParseVerifyArgsRejectsUnknownFailOn(t *testing.T) {
	var stderr bytes.Buffer

	if _, err := parseVerifyArgs([]string{"--fail-on", "banana"}, &stderr); err == nil {
		t.Fatal("ожидался отказ для неизвестного статуса --fail-on")
	}

	paths, err := parseVerifyArgs([]string{"--fail-on", "changed,inconclusive"}, &stderr)
	if err != nil {
		t.Fatalf("корректный --fail-on отклонён: %v", err)
	}
	if paths.FailOn != "changed,inconclusive" {
		t.Fatalf("неожиданное значение fail-on: %s", paths.FailOn)
	}
}

func TestRunVerifyExitCodeOnDeviations(t *testing.T) {
	chdirTemp(t)

	rootDirectoryPath := filepath.Join("testdata", "server")
	if err := os.MkdirAll(rootDirectoryPath, 0755); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(rootDirectoryPath, "config.txt")
	if err := os.WriteFile(configPath, []byte("ssh_port = 22"), 0600); err != nil {
		t.Fatal(err)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	if exitCode := run([]string{"init-key"}, &stdout, &stderr); exitCode != 0 {
		t.Fatalf("init-key завершился с кодом %d: %s", exitCode, stderr.String())
	}

	fingerprint, err := integrity.PublicKeyFingerprint(filepath.Join("keys", "baseline_public.key"))
	if err != nil {
		t.Fatal(err)
	}

	stdout.Reset()
	if exitCode := run([]string{"snapshot", "--root", rootDirectoryPath}, &stdout, &stderr); exitCode != 0 {
		t.Fatalf("snapshot завершился с кодом %d: %s", exitCode, stderr.String())
	}

	stdout.Reset()
	if exitCode := run([]string{"verify", "--trusted-key-sha256", fingerprint}, &stdout, &stderr); exitCode != 0 {
		t.Fatalf("verify без изменений должен завершаться кодом 0, получен %d: %s", exitCode, stdout.String())
	}

	if err := os.WriteFile(configPath, []byte("ssh_port = 2222"), 0600); err != nil {
		t.Fatal(err)
	}

	stdout.Reset()
	exitCode := run([]string{"verify", "--trusted-key-sha256", fingerprint}, &stdout, &stderr)
	if exitCode != 3 {
		t.Fatalf("verify с изменением должен завершаться кодом 3, получен %d: %s", exitCode, stdout.String())
	}

	if err := os.WriteFile(configPath, []byte("ssh_port = 22"), 0600); err != nil {
		t.Fatal(err)
	}

	stdout.Reset()
	if exitCode := run([]string{"verify", "--trusted-key-sha256", fingerprint, "--fail-on", "none"}, &stdout, &stderr); exitCode != 0 {
		t.Fatalf("verify с --fail-on none должен завершаться кодом 0, получен %d: %s", exitCode, stdout.String())
	}
}

func TestWriteJSONReportCreatesValidFile(t *testing.T) {
	reportPath := filepath.Join(t.TempDir(), "reports", "report.json")

	results := []checker.CheckResult{
		{FilePath: "config.txt", Status: checker.StatusChanged, Message: "изменён"},
	}
	if err := writeJSONReport(reportPath, results); err != nil {
		t.Fatalf("не удалось сохранить отчет: %v", err)
	}

	content, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("отчет не создан: %v", err)
	}

	var report struct {
		Summary struct {
			Changed int `json:"changed"`
		} `json:"summary"`
	}
	if err := json.Unmarshal(content, &report); err != nil {
		t.Fatalf("отчет не является JSON: %v", err)
	}
	if report.Summary.Changed != 1 {
		t.Fatalf("ожидался один CHANGED, получено %d", report.Summary.Changed)
	}
}

func TestInitKeyPinOnlyRegeneratesPinForExistingKeys(t *testing.T) {
	chdirTemp(t)

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	if exitCode := run([]string{"init-key"}, &stdout, &stderr); exitCode != 0 {
		t.Fatalf("init-key завершился с кодом %d: %s", exitCode, stderr.String())
	}
	if _, err := os.Stat(filepath.Join("keys", "baseline_public.key.pin")); !os.IsNotExist(err) {
		t.Fatalf("pin не должен был создаться без --pin: %v", err)
	}

	stdout.Reset()
	if exitCode := run([]string{"init-key", "--pin-only"}, &stdout, &stderr); exitCode != 0 {
		t.Fatalf("init-key --pin-only завершился с кодом %d: %s", exitCode, stderr.String())
	}

	pinPath := filepath.Join("keys", "baseline_public.key.pin")
	pinContent, err := os.ReadFile(pinPath)
	if err != nil {
		t.Fatalf("pin-файл не пересоздан: %v", err)
	}

	fingerprint, err := integrity.PublicKeyFingerprint(filepath.Join("keys", "baseline_public.key"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(pinContent)) != fingerprint {
		t.Fatalf("pin не соответствует отпечатку существующего ключа: %q != %s", pinContent, fingerprint)
	}
}

func TestRotateKeyWarnsAboutStalePin(t *testing.T) {
	chdirTemp(t)

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	if exitCode := run([]string{"init-key", "--pin"}, &stdout, &stderr); exitCode != 0 {
		t.Fatalf("init-key завершился с кодом %d: %s", exitCode, stderr.String())
	}

	stdout.Reset()
	if exitCode := run([]string{"rotate-key"}, &stdout, &stderr); exitCode != 0 {
		t.Fatalf("rotate-key завершился с кодом %d: %s", exitCode, stderr.String())
	}
	if !strings.Contains(stdout.String(), "ПРЕДУПРЕЖДЕНИЕ") {
		t.Fatalf("предупреждение об устаревшем pin не выведено: %q", stdout.String())
	}

	// Кастомный путь pin тоже должен попадать в предупреждение.
	// Pin по кастомному пути создаётся флагом --pin-only (ключи уже есть).
	stdout.Reset()
	stderr.Reset()
	if exitCode := run([]string{"init-key", "--pin-only", "--pin-file", "custom.pin"}, &stdout, &stderr); exitCode != 0 {
		t.Fatalf("init-key --pin-only завершился с кодом %d: %s", exitCode, stderr.String())
	}

	stdout.Reset()
	if exitCode := run([]string{"rotate-key", "--pin-file", "custom.pin"}, &stdout, &stderr); exitCode != 0 {
		t.Fatalf("rotate-key с --pin-file завершился с кодом %d: %s", exitCode, stderr.String())
	}
	if !strings.Contains(stdout.String(), "custom.pin") {
		t.Fatalf("кастомный pin-путь не упомянут в предупреждении: %q", stdout.String())
	}
}

func TestParseWebArgsWorkspacePaths(t *testing.T) {
	var stderr bytes.Buffer
	paths, err := parseWebArgs([]string{
		"--sessions-dir", "state/sessions",
		"--requests-dir", "state/requests",
		"--journal-file", "state/journal.jsonl",
	}, &stderr)
	if err != nil {
		t.Fatalf("не удалось разобрать параметры web: %v", err)
	}
	if paths.SessionsDir != "state/sessions" || paths.RequestsDir != "state/requests" || paths.JournalPath != "state/journal.jsonl" {
		t.Fatalf("неожиданные пути хранилищ: %+v", paths)
	}
}

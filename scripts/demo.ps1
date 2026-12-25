# ChangeProof demo: build, keys, baseline, tamper, verify - one run, PASS/FAIL summary.
#
# Usage:  .\scripts\demo.ps1
#
# ASCII-only on purpose: Windows PowerShell 5.1 reads BOM-less .ps1 files as ANSI,
# so non-ASCII comments and strings here would be corrupted.
#
# The script builds changeproof.exe (with the .exe suffix - a file without an
# extension cannot be launched on Windows), prepares a scratch folder, runs the
# full detect-the-tamper cycle and checks every exit code.

param([string]$WorkDir = "demo")

$ErrorActionPreference = "Stop"
$exe = ".\changeproof.exe"

if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    Write-Host "ERROR: 'go' not found in PATH. Install Go 1.27+ or build the binary first." -ForegroundColor Red
    exit 1
}

# --- 1. Build (skipped if the binary already exists) ---
if (-not (Test-Path $exe)) {
    Write-Host "==> go build -o changeproof.exe ./cmd/changeproof"
    go build -o changeproof.exe ./cmd/changeproof
    if ($LASTEXITCODE -ne 0) { Write-Host "ERROR: build failed" -ForegroundColor Red; exit 1 }
}

# --- 2. Clean scratch folder ---
if (Test-Path $WorkDir) { Remove-Item -Recurse -Force $WorkDir }
New-Item -ItemType Directory -Force -Path "$WorkDir\monitored", "$WorkDir\state", "$WorkDir\keys" | Out-Null
Set-Content "$WorkDir\monitored\app.conf" "port=8080" -Encoding Ascii

$priv = "$WorkDir\keys\baseline_private.key"
$pub  = "$WorkDir\keys\baseline_public.key"
$pin  = "$pub.pin"
$base = "$WorkDir\state\baseline.json"
$sig  = "$WorkDir\state\baseline.sig"

# --- 3. Keys + pin file ---
Write-Host "`n==> init-key --pin"
& $exe init-key --private-key $priv --public-key $pub --pin
if ($LASTEXITCODE -ne 0) { Write-Host "ERROR: init-key failed" -ForegroundColor Red; exit 1 }

# --- 4. Snapshot (baseline + signature) ---
Write-Host "`n==> snapshot"
& $exe snapshot --root "$WorkDir/monitored" --private-key $priv --baseline $base --signature $sig
if ($LASTEXITCODE -ne 0) { Write-Host "ERROR: snapshot failed" -ForegroundColor Red; exit 1 }

# --- 5. Verifications with expected exit codes ---
$script:fails = 0

function Check([string]$name, [int]$code, [int]$expected) {
    if ($code -eq $expected) {
        Write-Host ("PASS  {0} (exit {1})" -f $name, $code) -ForegroundColor Green
    } else {
        Write-Host ("FAIL  {0} (exit {1}, expected {2})" -f $name, $code, $expected) -ForegroundColor Red
        $script:fails++
    }
}

function CheckNonZero([string]$name, [int]$code) {
    if ($code -ne 0) {
        Write-Host ("PASS  {0} (exit {1})" -f $name, $code) -ForegroundColor Green
    } else {
        Write-Host ("FAIL  {0} (exit 0, expected non-zero)" -f $name) -ForegroundColor Red
        $script:fails++
    }
}

Write-Host "`n==> verify (clean, expect exit 0)"
& $exe verify --baseline $base --signature $sig --public-key $pub --pin-file $pin
Check "clean file passes"        $LASTEXITCODE 0

Write-Host "`n==> tamper: append 'evil=true' to the monitored file"
Add-Content "$WorkDir\monitored\app.conf" "evil=true" -Encoding Ascii

Write-Host "`n==> verify (expect CHANGED, exit 3)"
& $exe verify --baseline $base --signature $sig --public-key $pub --pin-file $pin
Check "tampered file detected"   $LASTEXITCODE 3

Write-Host "`n==> restore the file"
Set-Content "$WorkDir\monitored\app.conf" "port=8080" -Encoding Ascii

Write-Host "`n==> verify (expect exit 0)"
& $exe verify --baseline $base --signature $sig --public-key $pub --pin-file $pin
Check "restore accepted"         $LASTEXITCODE 0

Write-Host "`n==> tamper the baseline itself: bump one 'size' field, signature must stop matching"
$json = Get-Content $base -Raw
$json = $json -replace '"size":\s*\d+', '"size":999999'
Set-Content $base $json -Encoding Ascii

Write-Host "`n==> verify (expect signature error, exit non-zero)"
& $exe verify --baseline $base --signature $sig --public-key $pub --pin-file $pin
CheckNonZero "forged baseline rejected" $LASTEXITCODE

# --- 6. Summary ---
Write-Host ""
if ($script:fails -eq 0) {
    Write-Host "ALL CHECKS PASSED" -ForegroundColor Green
} else {
    Write-Host ("{0} CHECK(S) FAILED" -f $script:fails) -ForegroundColor Red
}

Write-Host ""
Write-Host "Artifacts: $WorkDir\keys, $WorkDir\state\baseline.json + baseline.sig"
Write-Host "Panel:     .\changeproof.exe web --address 127.0.0.1:8080 --baseline $base --signature $sig --public-key $pub --pin-file $pin"

exit $script:fails

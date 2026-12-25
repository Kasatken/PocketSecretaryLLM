#!/bin/sh
# Собирает серверный разбор фраз (backend/quickadd) для демо-версии сайта. Запускайте после правок в разборе:
#   npm run demo:parser
set -e
cd "$(dirname "$0")/../../backend"
demo=../frontend/src/demo
GOOS=js GOARCH=wasm go build -trimpath -ldflags='-s -w' -o "$demo/quickadd.wasm" ./cmd/demo-parser
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$demo/wasm_exec.js"
chmod 644 "$demo/wasm_exec.js"
ls -l "$demo/quickadd.wasm" | awk '{print "quickadd.wasm: " int($5/1024) " КБ"}'

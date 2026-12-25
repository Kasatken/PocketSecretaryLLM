#!/usr/bin/env bash
# Деплой на сервер: Go + React из корня проекта (/opt/pocketsecret и т.п.)
#   bash deploy.sh        — всё
#   bash deploy.sh go     — только API: сборка, установка, перезапуск; не ответил — возврат к прошлой версии
#   bash deploy.sh web    — только сайт: сборка и публикация в /var/www/html
#   bash deploy.sh env    — заменить настройки на сервере файлом deploy/pocketsecret.env (старые сохраняются рядом)
#
# Нужно на сервере: Go ≥ 1.22, Node.js + npm (для сайта).
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# Куда ставим. DESTDIR — для пробного запуска в отдельную папку, на сервере он пуст.
APP="${DESTDIR:-}/opt/pocketsecret"
ENV_FILE="${DESTDIR:-}/etc/pocketsecret/pocketsecret.env"
UNIT="${DESTDIR:-}/etc/systemd/system/pocketsecret.service"
WWW="${DESTDIR:-}/var/www/html"
HEALTH_SECONDS="${HEALTH_SECONDS:-30}"

# Не подтягивать автоматически другой toolchain Go (иначе возможны сюрпризы на VDS).
export GOTOOLCHAIN="${GOTOOLCHAIN:-local}"

need_cmds() {
	local missing=()
	for c in "$@"; do
		command -v "$c" >/dev/null 2>&1 || missing+=("$c")
	done
	if [[ ${#missing[@]} -gt 0 ]]; then
		echo "Не найдены команды: ${missing[*]}" >&2
		echo "Установите их на сервере (например: apt install golang-go | snap install go — версия ≥ 1.22; apt install npm)." >&2
		exit 1
	fi
}

go_preflight() {
	need_cmds go curl
	local ver major rest minor
	ver="$(go version | awk '{print $3}' | sed 's/^go//')"
	major="${ver%%.*}"
	rest="${ver#*.}"
	minor="${rest%%.*}"
	if [[ "$major" -lt 1 ]] || { [[ "$major" -eq 1 ]] && [[ "${minor:-0}" -lt 22 ]]; }; then
		echo "Нужен Go ≥ 1.22, сейчас: $(go version)" >&2
		exit 1
	fi
}

# Файлы, которых в проекте больше нет. Если код копируют поверх старого, они остаются на сервере и ломают сборку.
remove_stale() {
	local dir="$1" f
	shift
	for f in "$@"; do
		if [[ -f "$dir/$f" ]]; then
			echo "==> Удаляю устаревший $f"
			rm -f "$dir/$f"
		fi
	done
}

# ─── Настройки ───────────────────────────────────────────────────────────────

# Файл настроек живёт на сервере. Деплой его не трогает: иначе он затирал бы то, что задано только там
# (например, токен Telegram-бота). Первая установка и команда env — единственные места, где он пишется.
ensure_env() {
	if sudo test -f "$ENV_FILE"; then
		report_missing_settings
		return
	fi
	if [[ ! -f "$ROOT/deploy/pocketsecret.env" ]]; then
		echo "Нет настроек: ни $ENV_FILE, ни deploy/pocketsecret.env." >&2
		echo "Скопируйте deploy/pocketsecret.env.example в deploy/pocketsecret.env и заполните." >&2
		exit 1
	fi
	echo "==> Первая установка: беру настройки из deploy/pocketsecret.env"
	install_env
}

install_env() {
	sudo install -d -m755 "$(dirname "$ENV_FILE")"
	sudo install -m600 "$ROOT/deploy/pocketsecret.env" "$ENV_FILE"
}

# Показывает имена новых настроек, которых на сервере ещё нет. Значения не печатаются.
report_missing_settings() {
	local key missing=()
	while IFS= read -r key; do
		sudo grep -qE "^${key}=" "$ENV_FILE" || missing+=("$key")
	done < <(grep -oE '^[A-Z][A-Z0-9_]*' "$ROOT/deploy/pocketsecret.env.example")
	if [[ ${#missing[@]} -gt 0 ]]; then
		echo "    На сервере не заданы (действуют значения по умолчанию): ${missing[*]}"
	fi
}

deploy_env() {
	if [[ ! -f "$ROOT/deploy/pocketsecret.env" ]]; then
		echo "Нет файла deploy/pocketsecret.env." >&2
		exit 1
	fi
	if sudo test -f "$ENV_FILE"; then
		local saved="$ENV_FILE.$(date +%Y%m%d-%H%M%S)"
		sudo cp -p "$ENV_FILE" "$saved"
		echo "==> Прежние настройки: $saved"
	fi
	install_env
	echo "==> Настройки заменены, перезапускаю"
	sudo systemctl restart pocketsecret
	wait_healthy || { echo "Сервис не ответил: journalctl -u pocketsecret -n 50" >&2; exit 1; }
	echo "==> Готово"
}

# ─── API ─────────────────────────────────────────────────────────────────────

wait_healthy() {
	local port i
	port="$(sudo grep -E '^PORT=' "$ENV_FILE" | tail -1 | cut -d= -f2 | tr -d '"'"'"' ' || true)"
	for ((i = 0; i < HEALTH_SECONDS; i++)); do
		if curl -sf --max-time 2 "http://127.0.0.1:${port:-8080}/api/health" >/dev/null; then
			return 0
		fi
		sleep 1
	done
	return 1
}

deploy_go() {
	go_preflight
	echo "==> Go backend: сборка"
	mkdir -p "$ROOT/dist"
	remove_stale "$ROOT/backend" \
		repository/spaces.go handlers/spaces_collab.go handlers/spaces_availability.go handlers/spaces_ws.go \
		handlers/smart_task.go handlers/smart_task_jobs.go handlers/smart_task_test.go handlers/openrouter.go handlers/json.go
	# readonly: собираем ровно те версии библиотек, что записаны в go.sum.
	(cd "$ROOT/backend" && go build -mod=readonly -trimpath -ldflags="-s -w" -o "$ROOT/dist/server" .)

	ensure_env

	echo "==> Установка"
	sudo install -d -m755 "$APP"
	# Сюда сервер от имени www-data сохраняет фото профилей.
	sudo install -d -m755 -o www-data -g www-data "$APP/uploads" "$APP/uploads/avatars"
	if sudo test -f "$APP/server"; then
		sudo cp -p "$APP/server" "$APP/server.prev"
	fi
	# Через временный файл и переименование: работающий бинарник нельзя перезаписать на месте.
	sudo install -m755 "$ROOT/dist/server" "$APP/server.new"
	sudo mv -f "$APP/server.new" "$APP/server"
	sudo install -m644 "$ROOT/deploy/pocketsecret.service" "$UNIT"
	sudo systemctl daemon-reload
	sudo systemctl enable pocketsecret

	echo "==> Перезапуск (начатые запросы и задачи ИИ доводятся до конца)"
	sudo systemctl restart pocketsecret
	if wait_healthy; then
		echo "==> API отвечает: https://pocketsecretary.ru/api/health"
		return
	fi

	echo "Новая версия не ответила за ${HEALTH_SECONDS} с." >&2
	sudo journalctl -u pocketsecret -n 30 --no-pager >&2 || true
	if sudo test -f "$APP/server.prev"; then
		echo "==> Возвращаю прошлую версию" >&2
		sudo mv -f "$APP/server.prev" "$APP/server"
		sudo systemctl restart pocketsecret
		if wait_healthy; then
			echo "Прошлая версия снова работает. Новая не установлена." >&2
		else
			echo "Прошлая версия тоже не отвечает: причина, скорее всего, в базе или настройках." >&2
		fi
	fi
	exit 1
}

# ─── Сайт ────────────────────────────────────────────────────────────────────

deploy_web() {
	need_cmds node npm
	echo "==> Сайт: сборка"
	(
		cd "$ROOT/frontend"
		npm ci --no-audit --no-fund --silent
		# Типы проверяются до деплоя (npm run build, npm test); здесь только сборка.
		npx vite build
	)

	echo "==> Публикация в $WWW"
	sudo install -d -m755 "$WWW" "$WWW/assets"
	# Сначала части сборки, потом страница, которая на них ссылается: в промежутке сайт не ломается.
	# Прошлые части не удаляем — их ещё догружают открытые вкладки.
	sudo cp -R "$ROOT/frontend/dist/assets/." "$WWW/assets/"
	(cd "$ROOT/frontend/dist" && find . -mindepth 1 -maxdepth 1 ! -name assets ! -name index.html -exec sudo cp -R {} "$WWW/" \;)
	sudo install -m644 "$ROOT/frontend/dist/index.html" "$WWW/index.html.new"
	sudo mv -f "$WWW/index.html.new" "$WWW/index.html"
	echo "==> Готово: https://pocketsecretary.ru"
}

case "${1:-all}" in
	all | "")
		deploy_go
		deploy_web
		;;
	go) deploy_go ;;
	web) deploy_web ;;
	env) deploy_env ;;
	*)
		echo "Использование: bash deploy.sh [all|go|web|env]" >&2
		exit 1
		;;
esac

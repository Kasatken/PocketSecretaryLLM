# Конфигурация и запуск

## Требования

- **Go** 1.22+ (см. `backend/go.mod`).
- **Node.js** + npm для frontend.
- **PostgreSQL** и созданная БД; строка подключения в `DATABASE_URL`.

## Backend

Рабочий каталог: `backend`.

```bash
export DATABASE_URL='postgres://user:pass@localhost:5432/pocketsecret?sslmode=disable'
go run .
```

Сервер слушает **`127.0.0.1:$PORT`** (по умолчанию порт **8080**).

### Обязательные и важные переменные

| Переменная | Описание |
|------------|----------|
| `DATABASE_URL` | **Обязательно.** DSN PostgreSQL. Без неё процесс завершится с ошибкой. |
| `JWT_ACCESS_SECRET` | Секрет подписи access JWT (в продакшене задать явно). |
| `JWT_REFRESH_SECRET` | Секрет подписи refresh JWT и OAuth `state`. |
| `CORS_ALLOWED_ORIGIN` | Origin фронтенда, с которого разрешены credentialed-запросы (по умолчанию `http://localhost:5173`). |
| `COOKIE_SECURE` | `true`, если cookie только по HTTPS (продакшен). |
| `DB_MAX_CONNS` | Соединений с PostgreSQL на процесс (по умолчанию 20). |

### Google Calendar / OAuth

| Переменная | Описание |
|------------|----------|
| `GOOGLE_CLIENT_ID` | OAuth client ID. |
| `GOOGLE_CLIENT_SECRET` | OAuth secret. |
| `GOOGLE_REDIRECT_URI` | Должен совпадать с настройкой в Google Cloud Console. |

Без этих трёх функции календаря и привязки Google недоступны (handlers возвращают 503/400 где уместно).

### ИИ

| Переменная | Описание |
|------------|----------|
| `OPENROUTER_API_KEY` | Ключ API. |
| `LLM_BASE_URL` | Любой сервер с API в формате OpenAI вместо OpenRouter — например, своя модель: `http://127.0.0.1:11434/v1` для Ollama. Имя модели — в `OPENROUTER_MODEL`. Ключ в этом случае не обязателен. |
| `OPENROUTER_MODEL` | Модель для smart-task (по умолчанию `openai/gpt-4o-mini`). |
| `OPENROUTER_MODEL_ADVICE` | Отдельная модель для совета (опционально). |
| `OPENROUTER_REFERER` | Заголовок/Referer для OpenRouter. |
| `OPENROUTER_PROXY` | Опциональный HTTP-прокси для исходящих запросов. |
| `SMART_TASK_MAX_TOKENS` | Лимит токенов ответа для smart-task. |
| `ADVICE_MAX_TOKENS` | Лимит для совета. |
| `FREE_SMART_TASK_LIMIT`, `PRO_SMART_TASK_LIMIT` | Сколько дел в день можно создать через ИИ (по умолчанию 3 и 15). Обычные дела лимит не тратят. |
| `FREE_ADVICE_REFRESH_PER_HOUR`, `PRO_ADVICE_REFRESH_PER_HOUR` | Сколько раз в час можно попросить другой совет (5 и 20). |

### Telegram-бот

| Переменная | Описание |
|------------|----------|
| `TELEGRAM_BOT_TOKEN`, `TELEGRAM_BOT_USERNAME`, `TELEGRAM_WEBHOOK_SECRET` | Нужны все три, иначе бот выключен. |

### Прочее

| Переменная | Описание |
|------------|----------|
| `TOKEN_ENCRYPTION_KEY` | 64 hex-символа (`openssl rand -hex 32`): шифрует токены Google в базе. С `COOKIE_SECURE=true` обязателен, а с опечаткой сервер не запустится нигде. Сменили — всем придётся подключить календарь заново. |
| `GOOGLE_STUB_URL` | Заглушка вместо Google для локальных проверок. Принимает только адрес этой машины. |
| `ACCESS_TTL_MIN` | TTL access JWT в минутах (по умолчанию 15). |
| `REFRESH_TTL_DAYS` | TTL refresh cookie/токена в днях (по умолчанию 14). |
| `UPLOAD_DIR` | Каталог для файлов (аватары в подпапке `avatars`). |
| `AVATAR_MAX_BYTES` | Максимальный размер файла аватара. |
| `PRO_PROMO_CODE` | Секретная строка; совпадение активирует Pro через `POST /api/auth/me/promo`. |

С секретами JWT по умолчанию сервер не запускается.

### Тесты с базой

Вход через Google и удаление аккаунта проверяются на настоящем PostgreSQL. Укажите пустую базу в `TEST_DATABASE_URL` и запустите `go test ./...`: каждый тест создаёт свою схему и убирает её за собой. Без переменной эти тесты пропускаются; в CI она задана.

## Frontend

Рабочий каталог: `frontend`.

```bash
npm install
npm run dev
```

Dev-сервер проксирует `/api` → `http://127.0.0.1:8080`. Убедитесь, что backend запущен. Без сервера: `npm run dev:demo`.

Сборка:

```bash
npm run build
```

Результат в `frontend/dist` — раздаётся статическим сервером; API должен быть на том же хосте по префиксу `/api` или настроен reverse proxy.

## Деплой

```bash
bash deploy.sh        # сервер и сайт
bash deploy.sh go     # только сервер
bash deploy.sh web    # только сайт
bash deploy.sh env    # заменить настройки на сервере файлом deploy/pocketsecret.env
```

- **Настройки живут на сервере**, в `/etc/pocketsecret/pocketsecret.env`. Обычный деплой их не трогает — только показывает имена новых настроек, которых там ещё нет. Поменять можно правкой этого файла и `systemctl restart pocketsecret` или командой `deploy.sh env` (прежний файл сохранится рядом с датой в имени).
- **Не ответила новая версия** — скрипт ждёт до 30 секунд, возвращает прошлую и завершается с ошибкой.
- **Перезапуск мягкий**: начатые запросы и задачи ИИ доводятся до конца, до минуты.
- **Сайт** публикуется без окна поломки: сначала части сборки, потом страница. Прошлые части остаются для открытых вкладок.
- Пример nginx — `deploy/nginx-api.example.conf`: API, кэш файлов сборки, сжатие.

## Типичные проблемы

- **CORS** — origin браузера должен **точно** совпасть с `CORS_ALLOWED_ORIGIN` (включая схему и порт).
- **Ожидание ИИ** — `GET /api/calendar/smart-task` держит соединение до 25 секунд, итоги недели — до 120. За nginx нужен `proxy_read_timeout` не меньше 130 секунд.
- **Google redirect mismatch** — `GOOGLE_REDIRECT_URI` и консоль Google должны совпадать побайтово.

# HTTP API

Префикс `/api`, тела — JSON (кроме фото). Защищённые маршруты ждут `Authorization: Bearer <access_token>`. Все маршруты собраны в `backend/main.go` (`wire`) и `CollabHandler.Routes`.

**Ошибка** всегда выглядит так: `{"error": "код", "detail": "Фраза для человека."}`. Исключение — вход, регистрация и профиль: там простой текст, клиент переводит его сам.

## Дела

| Метод и путь | Что делает |
|---|---|
| `POST /calendar/parse` | Разбирает фразу: `{text, tz}` → `{ready, reason, tasks, spans}`. У дела `day_guess: true`, если день не назван и `date` — догадка: выбранный в календаре день тогда важнее. `reason: "number"` и `ask: {from, to, date}` — число можно понять по-разному («ужин 19»): клиент предлагает варианты и дописывает ответ прямо в фразу. Ни Google, ни ИИ не трогает. До 300 раз в минуту |
| `POST /try` | То же для гостя на главной, без токена. Текст до 300 знаков, 120 раз в минуту с одного IP |
| `POST /calendar/events` | Создаёт дела без ИИ: `{tasks, tz, request_id}` → `201 {source: "quick", tasks, events, failed?}`. Если время не названо — подберёт. Повтор с тем же `request_id` вернёт уже созданное, а не сделает дубли |
| `POST /calendar/smart-task` | Свободный текст: `{text, tz, mode}`. Простое создаёт сразу (`201`), сложное — в фоне (`202 {job_id}`). `mode: "ai"` — сразу к модели |
| `GET /calendar/smart-task?job=&wait=20&stage=` | Держит соединение до `wait` секунд и отвечает, когда этап сменился. `status`: `running` / `done` / `error`; `stage`: `reading` / `thinking` / `saving`. В итоге могут быть `skipped` (названия дел, не вошедших в лимит) и `unchecked` (занятость не прочиталась) |
| `GET /calendar/events?timeMin=&timeMax=` | События за период: `{linked, access_lost?, events}` |
| `PATCH /calendar/events/{id}` | `{title?, start?, end?, color_id?, tz}` → `{event}`. Событие на весь день переносят датами: `{day, end_day}`, `end_day` не включается |
| `DELETE /calendar/events/{id}` | Удаляет из Google Календаря. Уже удалённое — тоже успех |
| `POST` / `DELETE /calendar/events/{id}/complete` | Отметить сделанным / снять отметку → `{already_completed, user}` |

**Дело** (`tasks[]`) — один и тот же вид в ответе разбора и в запросе на создание, поэтому клиент может поправить любое поле и отправить обратно:

```json
{"title": "Созвон с Аней", "date": "2026-12-26", "time": "15:00", "duration": 30}
```

Остальные поля необязательны: `until` («до среды»), `flexible` (день можно двигать), `after`, `deadline`, `part` (`morning`, `lunch`, `day`, `afternoon`, `evening`, `late`, `night`), `guess` (прикидка длительности), `all_day`, `high`, `follows` (сразу после предыдущего), `color_id`.

**Причины** `reason`, когда `ready: false`: `empty`, `no_title`, `planning`, `recurring`, `relative`, `unclear`, `long`, `question`, `edit`.

## Идеи без даты

| Метод и путь | Что делает |
|---|---|
| `GET /backlog/ideas` | Список |
| `POST /backlog/ideas` | `{body, color_id, tag}` |
| `DELETE /backlog/ideas/{id}` | Удаляет |
| `POST /backlog/ideas/{id}/schedule` | `{date, start_time?, duration?, tz}` → `201 {events, tasks, warning?}`: ставит в календарь и убирает из списка |

## Аккаунт

| Метод и путь | Что делает |
|---|---|
| `POST /auth/register` | `{email, password, display_name, timezone}` → `{access_token, user}` + cookie |
| `POST /auth/login`, `POST /auth/refresh`, `POST /auth/logout` | Вход, продление по cookie, выход |
| `GET` / `PATCH /auth/me` | Профиль; менять можно `display_name`, `bio`, `personalization_note`, `chronotype`, `timezone`. `has_password: false` — человек входит через Google |
| `DELETE /auth/me` | `{password}` → удаляет аккаунт навсегда. Пароль нужен, только если он есть; не подошёл — `403 wrong_password` |
| `POST /auth/me/avatar` | `multipart/form-data`, поле `avatar`, до 2 МБ, JPEG / PNG / WebP |
| `POST /auth/me/promo` | `{code}` → тариф Pro |
| `GET /auth/me/stats`, `GET /auth/me/xp-rank` | Сделано за неделю и всего, серия дней; место по опыту |
| `GET /auth/google/start` | Обычная ссылка: ведёт на согласие Google. Без входа — на `/login` |
| `GET /auth/google/login?tz=&new=1` | Обычная ссылка: вход через Google. `new=1` — согласия отмечены, аккаунт можно создать |
| `GET /auth/google/callback` | После привязки возвращает на `/app?google=connected` или `/profile?google=error&reason=…`, после входа — на `/login?google=in` или `/login?google=error&reason=…` |
| `GET /auth/google/status` | `{configured, linked, google_email?}` |

## ИИ-тексты

| Метод и путь | Что делает |
|---|---|
| `GET /calendar/daily-advice?refresh=1` | Совет дня. Без `refresh` отдаёт сохранённый и пересчитывает не чаще раза в 45 минут |
| `GET /reports/weekly` | Цифры недели и текст; текст не пересоздаётся, пока цифры те же |

## Пространства

| Метод и путь | Кто | Что делает |
|---|---|---|
| `GET` / `POST /spaces` | все | Мои пространства (с числом участников и лицами) / создать `{name, space_type}` |
| `GET /spaces/pending-for-me` | все | Предложения, которые ждут моего ответа: `{total, proposals[]}` с автором и названием пространства |
| `GET /spaces/calendar-overlays?time_min=&time_max=` | все | Принятые мной дела за период — чтобы подписать их в календаре |
| `GET /space-invites/{token}` | все | Кто и куда зовёт, до вступления |
| `POST /spaces/join` | все | `{token}`; ссылка сгорает |
| `GET` / `DELETE /spaces/{id}` | участник / создатель | Карточка / удалить |
| `GET /spaces/{id}/members` | участник | Почты видит только координатор |
| `DELETE /spaces/{id}/members/{userId}` | сам или координатор | Выйти или убрать |
| `POST /spaces/{id}/invites` | координатор | `{role, share_access, invited_email?, expires_days}` → `{token, expires_at}` |
| `GET` / `POST /spaces/{id}/proposals` | участник / кроме наблюдателя | Список / предложить `{assignee_id, title, description, proposed_start?, proposed_end?}` |
| `POST /spaces/{id}/proposals/{proposalId}/respond` | исполнитель | `{status: accepted \| declined, assignee_note}` → `{event?, calendar_warning?}`. «Принять» можно повторить, пока события в календаре нет |

## Прочее

`GET /health` — жив ли сервер. `GET /static/avatars/{файл}` — фото по точному имени. `POST /tg/webhook` — Telegram-бот, только с секретным заголовком.

## Коды

`400` — неверный запрос, `401` — нужен вход, `403` — нет прав или исчерпан дневной лимит ИИ (`daily_limit`), `404` — нет или нет доступа, `409` — календарь не подключён или уже отвечено, `410` — приглашение недействительно, `429` — слишком часто (модель — до 30 запросов в час), `502` / `503` — Google или модель недоступны.

<p align="center"><img src="frontend/public/icons/icon-192.png" width="88" alt=""></p>

<h1 align="center">Карманный секретарь</h1>

<p align="center">Напишите дело обычными словами, и оно само встанет в Google Календарь.</p>

<p align="center">
  <a href="https://github.com/Kasatken/PocketSecretaryLLM/actions/workflows/ci.yml"><img src="https://github.com/Kasatken/PocketSecretaryLLM/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <img src="https://img.shields.io/badge/Go-1.22+-00ADD8?logo=go&logoColor=white" alt="Go 1.22+">
  <img src="https://img.shields.io/badge/React-18-20232a?logo=react" alt="React 18">
  <img src="https://img.shields.io/badge/TypeScript-5.6-3178c6?logo=typescript&logoColor=white" alt="TypeScript 5.6">
  <img src="https://img.shields.io/badge/PostgreSQL-4169e1?logo=postgresql&logoColor=white" alt="PostgreSQL">
  <img src="https://img.shields.io/badge/Flutter-02569b?logo=flutter" alt="Flutter">
</p>

<h3 align="center"><a href="https://kasatken.github.io/PocketSecretaryLLM/">Открыть живое демо</a></h3>

<p align="center"><b>Русский</b> · <a href="README.en.md">English</a> · <a href="docs/README.md">Документация</a></p>

![Человек пишет «завтра в 15 созвон с Аней на полчаса», приложение на лету показывает дело с датой и временем и добавляет его](docs/img/demo.webp)

Обычный планировщик просит заполнить форму: название, дата, начало, конец. Здесь достаточно фразы. Простые разбираются правилами за микросекунды и бесплатно, а языковая модель подключается, только когда нужно рассуждать: «разложи подготовку к экзамену на неделю».

Дипломный проект, победитель Demo Day Junior бизнес-инкубатора РЭУ им. Г. В. Плеханова.

## Что умеет

- **Понимает живую речь.** «В пятницу в 19 ужин с родителями» становится делом с датой, временем и длительностью. Можно продиктовать голосом.
- **Предупреждает о накладках** ещё до добавления и сам ищет свободное окно, если время не названо.
- **Раскладывает большие задачи** с помощью LLM: от одной фразы до нескольких дел в разных днях.
- **Помогает договориться.** Дело можно предложить близким или коллегам. В календарь попадёт только то, на что человек согласился.
- **Держит день перед глазами:** свободное время, таймер фокуса, совет дня, идеи без даты.

<table>
  <tr>
    <td width="50%"><img src="docs/img/calendar.webp" alt="Календарь на неделю"><br>Календарь: неделя целиком, дела переносятся мышью</td>
    <td width="50%"><img src="docs/img/spaces.webp" alt="Совместные пространства"><br>Вместе: предложения от коллег и семьи</td>
  </tr>
  <tr>
    <td><img src="docs/img/phone.webp" alt="Три экрана на телефоне"><br>Тот же сайт на телефоне</td>
    <td><img src="docs/img/themes.webp" alt="Четыре темы оформления"><br>Четыре «ткани» на выбор</td>
  </tr>
</table>

Скриншоты сняты в демо-режиме, люди и дела на них вымышленные.

## Как это работает

```mermaid
flowchart LR
  P["Фраза"] --> Q{"quickadd<br/>правила на Go"}
  Q -- "понял целиком" --> PL["planner<br/>свободные окна"]
  Q -- "сомневается" --> L["LLM<br/>в фоне, ответ 202"]
  L --> PL
  PL --> G["Google Календарь"]
```

Обе дороги сходятся в `planner`. Модель предлагает дела, но время им подбирает обычный код, поэтому она не может поставить задачу поверх занятого часа.

| Решение | Почему так |
|---|---|
| Правила вместо маленькой нейросети | Одна фраза всегда даёт один результат, а ошибку можно найти и закрыть тестом |
| Сомнение дешевле ошибки | Не понял фразу целиком: переспросит или отдаст модели, а не создаст неверное дело |
| Google Календарь хранит события, PostgreSQL остальное | Нет двух копий расписания, которые могут разойтись |
| Свой id у каждой вставки | Связь оборвалась, человек нажал ещё раз, а дело всё равно одно |
| Любая модель с API в формате OpenAI | OpenRouter меняется на свою модель одной переменной `LLM_BASE_URL` |

Подробнее: [архитектура](docs/architecture.md), [механики и безопасность](docs/mechanics-and-security.md).

## Насколько хорошо понимает

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/accuracy-ru-dark.svg">
  <img src="docs/img/accuracy-ru-light.svg" alt="Простые фразы: 125 верно из 160 при первом прогоне, 141 сейчас. Сложные: 38 из 40 отданы ИИ">
</picture>

Фразы второго набора составлены отдельно от правил, с опечатками и числами-ловушками. Честная оценка «на незнакомом» это первый прогон, 125 из 160. Потом часть ошибок исправлена, поэтому 141 показывает нынешнее состояние, а не точность на новых фразах. Первый набор, 180 фраз, разбирается полностью: по нему правила и писались.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/speed-ru-dark.svg">
  <img src="docs/img/speed-ru-light.svg" alt="Распределение времени разбора: медиана около 10 микросекунд">
</picture>

Цифры лежат в [docs/metrics.json](docs/metrics.json), пересчитать их и перерисовать графики можно командой `make metrics`. Тест не даёт точности упасть ниже достигнутой.

## Попробовать

[Демо открывается в браузере](https://kasatken.github.io/PocketSecretaryLLM/), ставить ничего не нужно. Напишите что-нибудь в карман внизу экрана, например «завтра в 15 созвон на полчаса». Данные вымышленные и живут до перезагрузки страницы, а сложные фразы вместо модели получают готовый пример.

Чтобы запустить демо у себя, нужен только Node.js 20+. Фразы разбирает тот же код на Go, что и на сервере, собранный в WebAssembly.

```bash
git clone https://github.com/Kasatken/PocketSecretaryLLM.git
cd PocketSecretaryLLM
make demo
```

Откройте http://localhost:5173.

## Запуск с сервером

Понадобятся Go 1.22+, Node.js 20+ и PostgreSQL.

```bash
createdb pocketsecret
export DATABASE_URL='postgres://localhost:5432/pocketsecret?sslmode=disable'
export JWT_ACCESS_SECRET=$(openssl rand -hex 32) JWT_REFRESH_SECRET=$(openssl rand -hex 32)
make backend    # http://127.0.0.1:8080, миграции применятся сами
make frontend   # в другом окне: http://localhost:5173
```

Для календаря нужны ключи Google OAuth, для сложных фраз ключ OpenRouter или своя модель. Все переменные описаны в [docs/configuration.md](docs/configuration.md).

## Из чего сделано

| Часть | Технологии |
|---|---|
| `backend/` | Go, стандартный `net/http`, PostgreSQL, JWT, OAuth 2.0. Четыре прямые зависимости |
| `frontend/` | React 18, TypeScript, Vite, CSS Modules |
| `mobile/` | Flutter, приложение для Android и iPhone |
| `docs/` | Архитектура, API, база, настройка, планы |

## Проверки

```bash
make check
```

Нужен Node.js 24. Запускает то же, что CI на каждый push: форматирование, `go vet`, тесты Go с поиском гонок, проверку типов, тесты и сборку сайта. Лучше всего покрыта логика: разбор фраз 91%, планировщик 88%, работа с Google 81%, сценарии 80%. Слой HTTP и SQL тестами почти не покрыт, это ближайший долг.

## Безопасность

Токены Google зашифрованы AES-256-GCM, пароли хранятся как bcrypt, refresh-токен живёт в HttpOnly-cookie, частота запросов ограничена. С секретами по умолчанию или без ключа шифрования боевой сервер не запустится. Аккаунт можно удалить в профиле. Нашли уязвимость: [SECURITY.md](SECURITY.md).

## Состояние

Публичного сервера сейчас нет, посмотреть приложение можно в [демо](https://kasatken.github.io/PocketSecretaryLLM/). Известные ограничения: почту подтверждает и забытый пароль заменяет только вход через Google, повторяющиеся дела разбирает только модель, правила понимают только русский язык. Планы: [docs/growth.md](docs/growth.md).

## Автор

Евгений Касаткин, [github.com/Kasatken](https://github.com/Kasatken). Часть кода написана вместе с Claude Code.

Код открыт для изучения, все права защищены.

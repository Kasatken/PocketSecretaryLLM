<p align="center"><img src="frontend/public/icons/icon-192.png" width="88" alt=""></p>

<h1 align="center">Pocket Secretary</h1>

<p align="center">Write a task in plain Russian and it lands in your Google Calendar.</p>

<p align="center">
  <a href="https://github.com/Kasatken/PocketSecretaryLLM/actions/workflows/ci.yml"><img src="https://github.com/Kasatken/PocketSecretaryLLM/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <img src="https://img.shields.io/badge/Go-1.22+-00ADD8?logo=go&logoColor=white" alt="Go 1.22+">
  <img src="https://img.shields.io/badge/React-18-20232a?logo=react" alt="React 18">
  <img src="https://img.shields.io/badge/TypeScript-5.6-3178c6?logo=typescript&logoColor=white" alt="TypeScript 5.6">
  <img src="https://img.shields.io/badge/PostgreSQL-4169e1?logo=postgresql&logoColor=white" alt="PostgreSQL">
  <img src="https://img.shields.io/badge/Flutter-02569b?logo=flutter" alt="Flutter">
</p>

<h3 align="center"><a href="https://kasatken.github.io/PocketSecretaryLLM/">Open the live demo</a></h3>

<p align="center"><a href="README.md">Русский</a> · <b>English</b></p>

![Typing "call with Anya tomorrow at 15 for half an hour" in Russian: the app shows the parsed task live and adds it](docs/img/demo.webp)

Planners usually ask you to fill in a form. Here one phrase is enough. Simple phrases are parsed by rules in microseconds and for free. The language model steps in only when reasoning is needed, such as "spread my exam prep over the week".

Graduation project, winner of Demo Day at the Junior business incubator of Plekhanov University.

## How it works

```mermaid
flowchart LR
  P["Phrase"] --> Q{"quickadd<br/>rules in Go"}
  Q -- "fully understood" --> PL["planner<br/>free slots"]
  Q -- "not sure" --> L["LLM<br/>background job, 202"]
  L --> PL
  PL --> G["Google Calendar"]
```

Both paths meet in `planner`. The model suggests tasks, but ordinary code picks the time, so it cannot book over a busy hour.

- **Rules instead of a small neural net.** The same phrase always gives the same result, and a bug can be pinned by a test.
- **Doubt is cheaper than a mistake.** If a phrase is not fully understood, the app asks or passes it to the model.
- **One source of truth.** Events live in Google Calendar, everything else in PostgreSQL.
- **Safe retries.** Every insert carries its own id, so pressing the button twice creates one event.
- **Any OpenAI-compatible model.** Switch from OpenRouter to your own with `LLM_BASE_URL`.

## Quality and speed

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/accuracy-en-dark.svg">
  <img src="docs/img/accuracy-en-light.svg" alt="Simple phrases: 125 of 160 correct on the first run, 141 now. Complex: 38 of 40 passed to the LLM">
</picture>

The second set was written separately from the rules, with typos and tricky numbers. The honest score on unseen phrases is the first run, 125 of 160. Some errors were fixed afterwards, so 141 shows the current state, not accuracy on new phrases.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/img/speed-en-dark.svg">
  <img src="docs/img/speed-en-light.svg" alt="Parse time distribution, median about 10 microseconds">
</picture>

Reproduce the numbers and charts with `make metrics`.

## Try it

[The demo runs in your browser](https://kasatken.github.io/PocketSecretaryLLM/), nothing to install. The interface is in Russian. Try `завтра в 15 созвон на полчаса`.

To run it locally you only need Node.js 20+. The demo needs no server, keys or Google account. It runs the same Go parser compiled to WebAssembly.

```bash
git clone https://github.com/Kasatken/PocketSecretaryLLM.git
cd PocketSecretaryLLM
make demo
```

Open http://localhost:5173.

To run it with the server, see [docs/configuration.md](docs/configuration.md) (in Russian).

## Stack

| Part | Technologies |
|---|---|
| `backend/` | Go, standard `net/http`, PostgreSQL, JWT, OAuth 2.0 |
| `frontend/` | React 18, TypeScript, Vite, CSS Modules |
| `mobile/` | Flutter app for Android and iPhone |

## Status

There is no public server at the moment, the [demo](https://kasatken.github.io/PocketSecretaryLLM/) shows the interface. Known limits: email confirmation and account recovery work only through Google sign-in, recurring tasks go through the model, the rules understand Russian only. The HTTP and SQL layers have little test coverage, the core logic has 80–91%.

## Author

Evgeny Kasatkin, [github.com/Kasatken](https://github.com/Kasatken). Part of the code was written with Claude Code.

The code is public for reading, all rights reserved.

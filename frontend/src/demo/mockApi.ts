/**
 * Демо-режим (`vite build --mode demo`): перехватывает fetch('/api/…') и отвечает
 * вымышленными данными из памяти — без бэкенда, Google и ИИ. Состояние живёт до перезагрузки вкладки.
 */
import type { User } from '../auth/AuthContext'
import type { ApiCalendarEvent } from '../lib/calendarApi'
import type { BacklogIdea } from '../lib/backlogApi'
import type { Space, SpaceMember, TaskProposal } from '../lib/spacesApi'

const ME = 1
const DAY_MS = 24 * 60 * 60 * 1000

function at(dayOffset: number, h: number, m = 0): Date {
  const d = new Date()
  d.setHours(h, m, 0, 0)
  d.setDate(d.getDate() + dayOffset)
  return d
}

function startOfDay(dayOffset: number): Date {
  return at(dayOffset, 0, 0)
}

function ymd(d: Date): string {
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`
}

/** Стоковые портреты с Unsplash (как на лендинге) — бесплатная лицензия, грузятся по ссылке. */
function stockPhoto(id: string): string {
  return `https://images.unsplash.com/photo-${id}?w=240&h=240&fit=crop&crop=faces&q=80`
}

// ─── Пользователь ──────────────────────────────────────────────────────────

const user: User = {
  avatar_url: stockPhoto('1494790108377-be9c29b29330'),
  id: ME,
  email: 'alina@example.com',
  display_name: 'Алина',
  bio: 'Продуктовый дизайнер. Утром — глубокая работа, после обеда — встречи.',
  personalization_note: 'Не ставь созвоны раньше 11:00, по пятницам — без встреч после 16:00.',
  chronotype: 'morning',
  timezone: Intl.DateTimeFormat().resolvedOptions().timeZone || 'Europe/Moscow',
  experience_points: 1240,
  level: 13,
  plan: 'pro',
  created_at: new Date(Date.now() - 96 * DAY_MS).toISOString(),
  updated_at: new Date().toISOString(),
  last_login_at: new Date().toISOString(),
  smart_tasks_today: { used: 3, limit: 15, resets_at: startOfDay(1).toISOString() },
}

// ─── Календарь ─────────────────────────────────────────────────────────────

type Slot = [h: number, m: number, endH: number, endM: number, title: string, color: string, isBreak?: boolean]

const TODAY: Slot[] = [
  [8, 0, 8, 40, 'Утренняя пробежка', '10'],
  [9, 30, 10, 0, 'Планёрка с командой', '9'],
  [10, 0, 12, 0, 'Глубокая работа: макеты онбординга', '3'],
  [12, 0, 12, 15, '☕ Перерыв', '8', true],
  [13, 0, 14, 0, 'Обед с Машей', '5'],
  [14, 30, 15, 30, 'Созвон с заказчиком по редизайну', '11'],
  [15, 30, 15, 45, '☕ Перерыв', '8', true],
  [16, 0, 17, 30, 'Ревью дизайн-системы', '6'],
  [18, 0, 18, 30, 'Забрать посылку на почте', '2'],
  [19, 0, 20, 0, 'Английский — урок с преподавателем', '1'],
  [21, 30, 22, 0, 'Чтение перед сном', '7'],
]

const WEEKDAY_POOL: Slot[][] = [
  [
    [9, 30, 10, 0, 'Планёрка с командой', '9'],
    [10, 0, 12, 0, 'Глубокая работа: прототип', '3'],
    [13, 0, 14, 0, 'Обед', '5'],
    [15, 0, 16, 0, 'Интервью с пользователем', '11'],
    [19, 0, 20, 0, 'Йога', '10'],
  ],
  [
    [8, 0, 8, 40, 'Утренняя пробежка', '10'],
    [9, 30, 10, 0, 'Планёрка с командой', '9'],
    [11, 0, 12, 30, 'Воркшоп по CJM', '6'],
    [12, 30, 12, 45, '☕ Перерыв', '8', true],
    [14, 0, 15, 0, 'Синк с разработкой', '9'],
    [17, 0, 18, 0, 'Разобрать почту и задачи', '2'],
  ],
  [
    [9, 30, 10, 0, 'Планёрка с командой', '9'],
    [10, 0, 11, 30, 'Глубокая работа: иконки', '3'],
    [12, 0, 13, 0, 'Демо спринта', '11'],
    [16, 0, 17, 0, 'Стоматолог', '4'],
    [19, 0, 20, 0, 'Английский — урок с преподавателем', '1'],
  ],
  [
    [9, 30, 10, 0, 'Планёрка с командой', '9'],
    [10, 0, 12, 0, 'Глубокая работа: дизайн-система', '3'],
    [13, 30, 14, 30, 'Ретро команды', '6'],
    [18, 30, 20, 0, 'Ужин с родителями', '5'],
  ],
]

const WEEKEND_POOL: Slot[][] = [
  [
    [10, 0, 11, 30, 'Бассейн', '10'],
    [13, 0, 15, 0, 'Рынок и готовка на неделю', '5'],
    [18, 0, 21, 0, 'Кино с друзьями', '4'],
  ],
  [
    [11, 0, 13, 0, 'Прогулка в парке', '10'],
    [16, 0, 17, 0, 'Планирование недели', '2'],
  ],
]

let nextEventId = 1
const events: ApiCalendarEvent[] = []

function pushSlot(dayOffset: number, s: Slot, extra?: Partial<ApiCalendarEvent>) {
  const start = at(dayOffset, s[0], s[1])
  const end = at(dayOffset, s[2], s[3])
  events.push({
    id: `demo-${nextEventId++}`,
    title: s[4],
    start: start.toISOString(),
    end: end.toISOString(),
    all_day: false,
    color_id: s[5],
    is_break: s[6] === true,
    // Всё, что уже прошло, — выполнено: иначе поверх «Сегодня» всплывёт доводчик.
    completed: end.getTime() < Date.now(),
    ...extra,
  })
}

for (let off = -28; off <= 28; off++) {
  if (off === 0) {
    TODAY.forEach((s) => pushSlot(0, s))
    continue
  }
  const dow = startOfDay(off).getDay()
  const weekend = dow === 0 || dow === 6
  const pool = weekend ? WEEKEND_POOL : WEEKDAY_POOL
  pool[(off + 40) % pool.length].forEach((s) => pushSlot(off, s))
}

// Целодневные события
for (const [off, title, color] of [
  [3, 'День рождения Димы 🎂', '4'],
  [-5, 'Командировка в Казань', '7'],
  [12, 'Дедлайн релиза 2.0', '11'],
] as const) {
  events.push({
    id: `demo-${nextEventId++}`,
    title,
    start: startOfDay(off).toISOString(),
    end: startOfDay(off + 1).toISOString(),
    all_day: true,
    color_id: color,
    completed: off < 0,
  })
}

function findFreeHour(dayOffset: number, fromHour: number): number {
  for (let h = fromHour; h < 22; h++) {
    const s = at(dayOffset, h).getTime()
    const e = s + 60 * 60 * 1000
    const busy = events.some(
      (ev) => !ev.all_day && new Date(ev.start).getTime() < e && new Date(ev.end).getTime() > s,
    )
    if (!busy) return h
  }
  return fromHour
}

// ─── Бэклог ────────────────────────────────────────────────────────────────

let nextIdeaId = 1
const ideas: BacklogIdea[] = [
  ['Записаться на курс по моушн-дизайну', '9', 'Учёба'],
  ['Поменять резину на зимнюю', '6', 'Быт'],
  ['Собрать мудборд для нового лендинга', '3', 'Работа'],
  ['Сдать анализы и записаться к терапевту', '11', 'Здоровье'],
  ['Разобрать балкон', '5', 'Быт'],
  ['Написать статью про дизайн-токены', '1', 'Работа'],
  ['Подарок маме на годовщину', '2', 'Семья'],
].map(([body, color_id, tag], i) => ({
  id: `idea-${nextIdeaId++}`,
  body,
  color_id,
  tag,
  created_at: new Date(Date.now() - (i + 1) * 2 * DAY_MS).toISOString(),
}))

// ─── Пространства ──────────────────────────────────────────────────────────

const iso = (msAgo: number) => new Date(Date.now() - msAgo).toISOString()

const spaces: Space[] = [
  {
    id: 1, name: 'Команда продукта', space_type: 'work', policy: 'proposals_only', created_by: 2,
    created_at: iso(40 * DAY_MS), updated_at: iso(DAY_MS), my_role: 'member', my_share: 'partial',
  },
  {
    id: 2, name: 'Семья', space_type: 'personal', policy: 'open', created_by: ME,
    created_at: iso(70 * DAY_MS), updated_at: iso(3 * DAY_MS), my_role: 'coordinator', my_share: 'full',
  },
  {
    id: 3, name: 'Ремонт квартиры', space_type: 'custom', policy: 'open', created_by: ME,
    created_at: iso(20 * DAY_MS), updated_at: iso(5 * DAY_MS), my_role: 'coordinator', my_share: 'full',
  },
]

const people: Record<number, { display_name: string; email: string; avatar: string }> = {
  1: { display_name: 'Алина', email: 'alina@example.com', avatar: '1494790108377-be9c29b29330' },
  2: { display_name: 'Анна Смирнова', email: 'anna@example.com', avatar: '1438761681033-6461ffad8d80' },
  3: { display_name: 'Игорь', email: 'igor@example.com', avatar: '1500648767791-00dcc994a43e' },
  4: { display_name: 'Ксения', email: 'ksenia@example.com', avatar: '1544005313-94ddf0286df2' },
  5: { display_name: 'Мама', email: 'mama@example.com', avatar: '1508214751196-bcfd4ca60f91' },
  6: { display_name: 'Дима', email: 'dima@example.com', avatar: '1599566150163-29194dcaad36' },
  7: { display_name: 'Прораб Сергей', email: 'sergey@example.com', avatar: '1472099645785-5658abf4ff4e' },
}

const members: Record<number, Array<[number, string, string]>> = {
  1: [[2, 'coordinator', 'full'], [ME, 'member', 'partial'], [3, 'member', 'partial'], [4, 'observer', 'view_only']],
  2: [[ME, 'coordinator', 'full'], [5, 'member', 'full'], [6, 'member', 'partial']],
  3: [[ME, 'coordinator', 'full'], [7, 'member', 'partial']],
}

let nextProposalId = 1
const proposals: TaskProposal[] = []

function addProposal(
  space_id: number, author_id: number, assignee_id: number, title: string, description: string,
  start: Date | null, durMin: number, status: string, note = '',
): TaskProposal {
  const p: TaskProposal = {
    id: nextProposalId++, space_id, author_id, assignee_id, title, description,
    proposed_start: start?.toISOString(),
    proposed_end: start ? new Date(start.getTime() + durMin * 60 * 1000).toISOString() : undefined,
    payload: {}, status, assignee_note: note, google_event_id: '',
    created_at: iso((nextProposalId + 1) * 5 * 60 * 60 * 1000), updated_at: iso(60 * 60 * 1000),
  }
  proposals.push(p)
  return p
}

function acceptIntoCalendar(p: TaskProposal) {
  if (!p.proposed_start || !p.proposed_end) return
  const id = `demo-${nextEventId++}`
  events.push({
    id, title: p.title, start: p.proposed_start, end: p.proposed_end, all_day: false,
    color_id: '9', completed: new Date(p.proposed_end).getTime() < Date.now(),
    space_proposal_id: String(p.id),
  })
  p.google_event_id = id
}

addProposal(1, 2, ME, 'Подготовить макеты экрана оплаты', 'Два варианта: с Apple Pay и без. Нужны к демо в четверг.', at(1, 14), 120, 'pending')
addProposal(1, 2, ME, 'Провести юзабилити-тест онбординга', 'Пять респондентов, сценарий в Notion.', at(2, 11), 90, 'pending')
acceptIntoCalendar(addProposal(1, 2, ME, 'Обновить гайдлайн по иконкам', 'Перевести на 24px сетку.', at(1, 11), 60, 'accepted', 'Сделаю до обеда'))
addProposal(1, 3, ME, 'Созвон по анимациям', 'Обсудить переходы между экранами.', at(-2, 16), 30, 'declined', 'На этой неделе не успею, давай в понедельник')
addProposal(1, ME, 3, 'Сверстать новый хедер', 'Макеты в Figma, страница «Хедер v2».', at(3, 10), 180, 'accepted', 'Ок, беру')
addProposal(2, ME, 6, 'Вынести мусор и купить корм коту', '', at(0, 19), 30, 'accepted')
addProposal(2, ME, 5, 'Созвониться по поводу дачи', 'Решить, когда едем.', at(4, 18), 30, 'pending')
acceptIntoCalendar(addProposal(2, 5, ME, 'Позвонить бабушке', 'Она ждёт звонка после восьми.', at(0, 20, 15), 30, 'accepted', 'Позвоню'))
addProposal(2, 5, ME, 'Забрать бабушку с вокзала', 'Поезд прибывает в 17:40, вагон 7.', at(5, 17, 30), 60, 'pending')
addProposal(3, ME, 7, 'Замер кухни под столешницу', '', at(2, 9), 60, 'accepted', 'Буду в 9')
addProposal(3, ME, 7, 'Смета на электрику', 'Розетки + свет в коридоре.', null, 0, 'pending')

// ─── Утилиты ответа ────────────────────────────────────────────────────────

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

async function readBody(init?: RequestInit): Promise<Record<string, unknown>> {
  if (!init?.body || typeof init.body !== 'string') return {}
  try {
    return JSON.parse(init.body) as Record<string, unknown>
  } catch {
    return {}
  }
}

function overlaps(startIso: string, endIso: string, min: Date, max: Date): boolean {
  return new Date(startIso).getTime() < max.getTime() && new Date(endIso).getTime() > min.getTime()
}

function spaceMembers(spaceId: number): SpaceMember[] {
  return (members[spaceId] ?? []).map(([uid, role, share_access]) => ({
    user_id: uid, display_name: people[uid].display_name, email: people[uid].email, role, share_access,
  }))
}

function authPayload() {
  return { access_token: 'demo-token', user: { ...user } }
}

const smartJobs = new Map<string, { readyAt: number; result: Record<string, unknown> }>()

// ─── Маршруты ──────────────────────────────────────────────────────────────

async function handle(method: string, url: URL, init?: RequestInit): Promise<Response> {
  const path = url.pathname
  const q = url.searchParams
  let m: RegExpMatchArray | null

  // Auth / профиль
  if (path === '/api/auth/refresh' || path === '/api/auth/login' || path === '/api/auth/register') {
    return json(authPayload())
  }
  if (path === '/api/auth/logout') return json({ ok: true })
  if (path === '/api/auth/me' && method === 'PATCH') {
    Object.assign(user, await readBody(init))
    return json({ user: { ...user } })
  }
  if (path === '/api/auth/me/avatar') {
    const file = init?.body instanceof FormData ? init.body.get('avatar') : null
    if (file instanceof Blob) user.avatar_url = URL.createObjectURL(file)
    return json({ user: { ...user } })
  }
  if (path === '/api/auth/me/promo') {
    const already = user.plan === 'pro'
    user.plan = 'pro'
    return json({ user: { ...user }, already_pro: already })
  }
  if (path === '/api/auth/google/status') {
    return json({ configured: true, linked: true, google_email: 'alina@example.com' })
  }
  if (path === '/api/auth/me/stats') {
    return json({ smart_tasks_week: 14, completed_week: 31, total_completed: 412, streak: 9, hours_saved: 27 })
  }
  if (path === '/api/auth/me/xp-rank') return json({ rank: 12, total_users: 348 })

  // Календарь
  if (path === '/api/calendar/events' && method === 'GET') {
    const min = new Date(q.get('timeMin') ?? 0)
    const max = new Date(q.get('timeMax') ?? Date.now() + 365 * DAY_MS)
    const list = events
      .filter((e) => overlaps(e.start, e.end, min, max))
      .sort((a, b) => a.start.localeCompare(b.start))
    return json({ linked: true, events: list })
  }
  if ((m = path.match(/^\/api\/calendar\/events\/([^/]+)\/complete$/))) {
    const ev = events.find((e) => e.id === decodeURIComponent(m![1]))
    if (!ev) return json({ error: 'not found' }, 404)
    const already = ev.completed === true
    if (!already) {
      ev.completed = true
      user.experience_points += 25
      user.level = Math.floor(user.experience_points / 100) + 1
    }
    return json({ ok: true, already_completed: already, user: { ...user } })
  }
  if ((m = path.match(/^\/api\/calendar\/events\/([^/]+)$/))) {
    const idx = events.findIndex((e) => e.id === decodeURIComponent(m![1]))
    if (idx < 0) return json({ error: 'not found' }, 404)
    if (method === 'DELETE') {
      events.splice(idx, 1)
      return json({ ok: true })
    }
    if (method === 'PATCH') {
      const b = await readBody(init)
      if (typeof b.start === 'string') events[idx].start = b.start
      if (typeof b.end === 'string') events[idx].end = b.end
      return json({ ok: true })
    }
  }
  if (path === '/api/calendar/daily-advice') {
    return json({
      linked: true,
      cached: !q.has('refresh'),
      events_count: TODAY.length,
      advice:
        'Самое тяжёлое — макеты онбординга — уже стоит на утро, когда у тебя пик концентрации: ' +
        'закрой мессенджеры на эти два часа. После созвона с заказчиком сразу запиши три главных ' +
        'вывода, пока свежо. Вечером не засиживайся с ревью — английский в 19:00 лучше идёт на свежую голову.',
    })
  }
  if (path === '/api/calendar/smart-task' && method === 'POST') {
    const b = await readBody(init)
    const text = String(b.text ?? '').trim()
    if (!text) return json({ detail: 'Опишите задачу' }, 400)
    const dayOff = new Date().getHours() >= 20 ? 1 : 0
    const h = findFreeHour(dayOff, dayOff ? 10 : Math.max(9, new Date().getHours() + 1))
    const title = text.length > 70 ? `${text.slice(0, 67)}…` : text
    const start = at(dayOff, h)
    const end = at(dayOff, h + 1)
    events.push({
      id: `demo-${nextEventId++}`, title: title[0].toUpperCase() + title.slice(1),
      start: start.toISOString(), end: end.toISOString(), all_day: false, color_id: '3',
    })
    const st = user.smart_tasks_today!
    st.used = Math.min(st.limit, st.used + 1)
    const p = (n: number) => String(n).padStart(2, '0')
    const jobId = `job-${Date.now()}`
    smartJobs.set(jobId, {
      readyAt: Date.now() + 1800,
      result: {
        ok: true,
        smart_tasks_today: { ...st },
        tasks: [{
          title, date: ymd(start), time: `${p(h)}:00`, end_time: `${p(h + 1)}:00`,
          priority: 'medium', methodology: 'Поставил в первое свободное окно',
        }],
      },
    })
    return json({ job_id: jobId }, 202)
  }
  if (path === '/api/calendar/smart-task' && method === 'GET') {
    const job = smartJobs.get(q.get('job') ?? '')
    if (!job) return json({ status: 'error', http_status: 404, detail: 'Задача не найдена' })
    if (Date.now() < job.readyAt) return json({ status: 'running' })
    return json({ status: 'done', ...job.result })
  }

  // Бэклог
  if (path === '/api/backlog/ideas' && method === 'GET') return json({ ideas })
  if (path === '/api/backlog/ideas' && method === 'POST') {
    const b = await readBody(init)
    const idea: BacklogIdea = {
      id: `idea-${nextIdeaId++}`, body: String(b.body ?? ''), color_id: String(b.color_id ?? '9'),
      tag: String(b.tag ?? ''), created_at: new Date().toISOString(),
    }
    ideas.unshift(idea)
    return json({ idea })
  }
  if ((m = path.match(/^\/api\/backlog\/ideas\/([^/]+)\/schedule$/))) {
    const idx = ideas.findIndex((i) => i.id === decodeURIComponent(m![1]))
    if (idx < 0) return json({ error: 'Стикер уже удалён' }, 404)
    const b = await readBody(init)
    const date = new Date(`${String(b.date)}T00:00:00`)
    const dayOff = Math.round((date.getTime() - startOfDay(0).getTime()) / DAY_MS)
    const [sh, sm] = typeof b.start_time === 'string'
      ? b.start_time.split(':').map(Number)
      : [findFreeHour(dayOff, 10), 0]
    const start = at(dayOff, sh, sm)
    const end = typeof b.end_time === 'string'
      ? at(dayOff, ...(b.end_time.split(':').map(Number) as [number, number]))
      : new Date(start.getTime() + 60 * 60 * 1000)
    const id = `demo-${nextEventId++}`
    events.push({
      id, title: ideas[idx].body, start: start.toISOString(), end: end.toISOString(),
      all_day: false, color_id: ideas[idx].color_id,
    })
    ideas.splice(idx, 1)
    return json({ ok: true, event_id: id })
  }
  if ((m = path.match(/^\/api\/backlog\/ideas\/([^/]+)$/)) && method === 'DELETE') {
    const idx = ideas.findIndex((i) => i.id === decodeURIComponent(m![1]))
    if (idx < 0) return json({ error: 'not found' }, 404)
    ideas.splice(idx, 1)
    return json({ ok: true })
  }

  // Отчёт
  if (path === '/api/reports/weekly') {
    const upcoming = events
      .filter((e) => !e.all_day && !e.is_break && new Date(e.start).getTime() > Date.now())
      .sort((a, b) => a.start.localeCompare(b.start))
      .slice(0, 5)
      .map(({ id, title, start, end, all_day }) => ({ id, title, start, end, all_day }))
    return json({
      week_label: `${startOfDay(-6).toLocaleDateString('ru-RU', { day: 'numeric', month: 'short' })} — ${startOfDay(0).toLocaleDateString('ru-RU', { day: 'numeric', month: 'short' })}`,
      completed_this_week: 31,
      completed_last_week: 24,
      delta_pct: 29,
      smart_tasks_this_week: 14,
      streak: 9,
      best_day: { weekday: 'вт', count: 8 },
      completions_by_day: [
        { weekday: 'пн', count: 5 }, { weekday: 'вт', count: 8 }, { weekday: 'ср', count: 6 },
        { weekday: 'чт', count: 4 }, { weekday: 'пт', count: 5 }, { weekday: 'сб', count: 2 },
        { weekday: 'вс', count: 1 },
      ],
      upcoming_events: upcoming,
      ai_narrative:
        'Неделя получилась заметно продуктивнее прошлой: +29% закрытых дел, и девять дней подряд без пропусков. ' +
        'Лучше всего шёл вторник — утренние блоки глубокой работы реально срабатывают. ' +
        'В четверг встречи съели почти весь день: попробуй перенести синк с разработкой на вторую половину среды.',
      google_linked: true,
    })
  }

  // Пространства
  if (path === '/api/spaces' && method === 'GET') return json({ spaces })
  if (path === '/api/spaces' && method === 'POST') {
    const b = await readBody(init)
    const sp: Space = {
      id: spaces.length + 1, name: String(b.name ?? 'Новое пространство'),
      space_type: String(b.space_type ?? 'work'), policy: 'open', created_by: ME,
      created_at: new Date().toISOString(), updated_at: new Date().toISOString(),
      my_role: 'coordinator', my_share: 'full',
    }
    spaces.push(sp)
    members[sp.id] = [[ME, 'coordinator', 'full']]
    return json({ space: sp })
  }
  if (path === '/api/spaces/join') return json({ space: spaces[0] })
  if (path === '/api/spaces/pending-for-me') {
    const rows = spaces
      .map((sp) => {
        const mine = proposals
          .filter((p) => p.space_id === sp.id && p.assignee_id === ME && p.status === 'pending')
          .sort((a, b) => b.created_at.localeCompare(a.created_at))
        return mine.length
          ? { space_id: sp.id, space_name: sp.name, pending_count: mine.length, latest_title: mine[0].title, latest_created: mine[0].created_at }
          : null
      })
      .filter((r) => r !== null)
    return json({ total: rows.reduce((n, r) => n + r.pending_count, 0), spaces: rows })
  }
  if (path === '/api/spaces/calendar-overlays') {
    const min = new Date(q.get('time_min') ?? 0)
    const max = new Date(q.get('time_max') ?? Date.now() + 365 * DAY_MS)
    const overlays = proposals
      .filter((p) => p.assignee_id === ME && p.status === 'accepted' && p.google_event_id && p.proposed_start && p.proposed_end)
      .filter((p) => overlaps(p.proposed_start!, p.proposed_end!, min, max))
      .map((p) => ({
        proposal_id: p.id, space_id: p.space_id,
        space_name: spaces.find((s) => s.id === p.space_id)?.name ?? '',
        author_id: p.author_id, author_display_name: people[p.author_id]?.display_name ?? '',
        author_avatar_url: people[p.author_id] ? stockPhoto(people[p.author_id].avatar) : '', title: p.title, proposed_start: p.proposed_start!,
        proposed_end: p.proposed_end!, google_event_id: p.google_event_id,
      }))
    return json({ overlays })
  }
  if ((m = path.match(/^\/api\/spaces\/(\d+)(\/.*)?$/))) {
    const sid = Number(m[1])
    const sub = m[2] ?? ''
    const space = spaces.find((s) => s.id === sid)
    if (!space) return json({ error: 'space not found' }, 404)
    if (sub === '' && method === 'GET') return json({ space })
    if (sub === '' && method === 'DELETE') {
      spaces.splice(spaces.indexOf(space), 1)
      return json({ ok: true })
    }
    if (sub === '/members') return json({ members: spaceMembers(sid) })
    if (sub === '/invites') {
      return json({ token: `demo-invite-${sid}-${Date.now().toString(36)}`, expires_at: new Date(Date.now() + 7 * DAY_MS).toISOString() })
    }
    if (sub === '/proposals' && method === 'GET') {
      return json({ proposals: proposals.filter((p) => p.space_id === sid).sort((a, b) => b.created_at.localeCompare(a.created_at)) })
    }
    if (sub === '/proposals' && method === 'POST') {
      const b = await readBody(init)
      const start = typeof b.proposed_start === 'string' ? new Date(b.proposed_start) : null
      const end = typeof b.proposed_end === 'string' ? new Date(b.proposed_end) : null
      const dur = start && end ? (end.getTime() - start.getTime()) / 60000 : 60
      const p = addProposal(sid, ME, Number(b.assignee_id), String(b.title ?? ''), String(b.description ?? ''), start, dur, 'pending')
      p.created_at = new Date().toISOString()
      return json({ proposal: p })
    }
    if ((m = sub.match(/^\/proposals\/(\d+)\/respond$/))) {
      const p = proposals.find((x) => x.id === Number(m![1]))
      if (!p) return json({ error: 'proposal not found' }, 404)
      const b = await readBody(init)
      p.status = String(b.status)
      p.assignee_note = String(b.assignee_note ?? '')
      p.updated_at = new Date().toISOString()
      if (p.status === 'accepted') acceptIntoCalendar(p)
      return json({ ok: true, status: p.status, proposal: p, google_event_id: p.google_event_id })
    }
  }

  return json({ error: 'Недоступно в демо-версии' }, 404)
}

// ─── Установка ─────────────────────────────────────────────────────────────

export function installDemoApi() {
  const realFetch = window.fetch.bind(window)
  window.fetch = async (input: RequestInfo | URL, init?: RequestInit) => {
    const raw = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url
    const url = new URL(raw, window.location.origin)
    if (url.origin !== window.location.origin || !url.pathname.startsWith('/api/')) {
      return realFetch(input, init)
    }
    const method = (init?.method ?? (input instanceof Request ? input.method : 'GET')).toUpperCase()
    // Небольшая задержка — чтобы были видны состояния загрузки, как в живом приложении.
    await new Promise((r) => setTimeout(r, 120 + Math.random() * 180))
    return handle(method, url, init)
  }

  const badge = document.createElement('div')
  badge.textContent = 'Демо · данные вымышлены'
  badge.setAttribute(
    'style',
    'position:fixed;left:12px;bottom:12px;z-index:9999;padding:6px 12px;border-radius:999px;' +
      'font:500 12px/1.2 system-ui,sans-serif;color:#fff;background:rgba(20,20,30,.72);' +
      'backdrop-filter:blur(6px);pointer-events:none;',
  )
  document.body.appendChild(badge)
}

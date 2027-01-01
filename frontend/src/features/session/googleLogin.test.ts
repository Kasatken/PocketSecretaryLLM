import assert from 'node:assert/strict'
import { test } from 'node:test'
import { googleReturn, pathAfterLogin } from './googleLogin'

const saved = new Map<string, string>()
Object.assign(globalThis, { sessionStorage: { getItem: (k: string) => saved.get(k) ?? null } })

test('обычная страница входа — не возвращение от Google', () => {
  assert.equal(googleReturn(''), null)
  assert.equal(googleReturn('?new'), null)
})

test('незнакомая причина отказа показывается общей фразой, а не кодом', () => {
  assert.match(googleReturn('?google=error&reason=server_error')!.error!, /не получилось/)
  assert.match(googleReturn('?new=1&google=error&reason=no_account')!.error!, /согласия/)
})

test('о сброшенном пароле говорим, об обычном входе молчим', () => {
  assert.equal(googleReturn('?google=in')!.notice, null)
  assert.match(googleReturn('?google=in&reason=password_reset')!.notice!, /пароль/)
})

test('приглашение не теряется по дороге через Google', () => {
  saved.set('after-login', '/spaces?token=abc')
  assert.equal(pathAfterLogin('?google=in', null), '/spaces?token=abc')
  assert.equal(pathAfterLogin('?google=error&reason=access_denied', null), '/spaces?token=abc')
  assert.equal(pathAfterLogin('?google=error', { from: '/app?add' }), '/app?add')
})

test('старый адрес не всплывает при входе по почте, а чужой сайт не подставить', () => {
  saved.set('after-login', '/spaces?token=abc')
  assert.equal(pathAfterLogin('', null), null)
  saved.set('after-login', '//evil.test')
  assert.equal(pathAfterLogin('?google=in', null), null)
})

import { test as base, expect } from '@playwright/test'
import { spawn } from 'node:child_process'
import { randomBytes, randomUUID } from 'node:crypto'
import { createInterface } from 'node:readline'
import { once } from 'node:events'
import { join } from 'node:path'
import { setTimeout as delay } from 'node:timers/promises'
import pg from 'pg'

export { expect }
export const password = 'Test-only-2026'
export const button = (page, name) => page.getByRole('button', { name, exact: true })
export const link = (page, name) => page.getByRole('link', { name, exact: true })
export const dialog = (page) => page.getByRole('dialog')

export async function checkView(page, name, target = page) {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)
  expect(overflow, name + ' should fit the viewport').toBeLessThanOrEqual(1)
  if (!process.env.TEAMUP_E2E_SCREENS) return
  await page.evaluate(() => document.fonts.ready.then(() => true))
  await target.screenshot({
    path: join(process.env.TEAMUP_E2E_SCREENS, name + '.png'),
    animations: 'disabled',
    caret: 'hide',
  })
}

export const test = base.extend({
  app: async ({ browser, request, baseURL }, use) => {
    const adminURL = new URL(process.env.TEAMUP_E2E_POSTGRES)
    const root = new pg.Client({ connectionString: adminURL.href })
    await root.connect()
    const name = 'teamup_e2e_' + randomBytes(8).toString('hex')
    await root.query('CREATE DATABASE ' + name)
    const dbURL = new URL(adminURL)
    dbURL.pathname = '/' + name
    const db = new pg.Client({ connectionString: dbURL.href })
    const contexts = []
    const browserErrors = []
    const sockets = new Set()
    const requests = new Set()
    let server, exited
    try {
      await db.connect()
      server = spawn(process.env.TEAMUP_TEST_BIN, ['-test.run=^TestBrowserAPI$', '-test.timeout=3m'], {
        windowsHide: true,
        stdio: ['pipe', 'pipe', 'inherit'],
        env: { ...process.env, TEAMUP_E2E_DATABASE: dbURL.href },
      })
      exited = once(server, 'exit')
      const reader = createInterface({ input: server.stdout })[Symbol.asyncIterator]()
      async function control(command) {
        if (command) server.stdin.write(command + '\n')
        const { value, done } = await reader.next()
        if (done) throw new Error('Test API exited before replying')
        if (!value.startsWith('{')) {
          console.error(value)
          for (let i = 0; i < 8; i++) {
            const more = await reader.next()
            if (more.done) break
            console.error(more.value)
          }
          throw new Error('Test API failed to start')
        }
        const result = JSON.parse(value)
        if (result.error) throw new Error(result.error)
        return result
      }
      expect((await control()).ready).toBe(true)
      const tokens = new Map()
      async function api(user, path, data, method, expected) {
        const admin = typeof user === 'string' && user.startsWith('reviewer')
        const prefix = admin ? '/admin/api/v1' : '/api/v1'
        if (user && !tokens.has(user)) {
          const login = await request.post(prefix + '/auth/login', {
            data: admin ? { username: user, password } : { account: 'student' + user, password },
          })
          expect(login.status(), await login.text()).toBe(200)
          tokens.set(user, (await login.json()).access_token)
        }
        const headers = { 'Idempotency-Key': randomUUID() }
        if (user) headers.Authorization = 'Bearer ' + tokens.get(user)
        const r = await request.fetch(prefix + path, {
          headers,
          method: method || (data === undefined ? 'GET' : 'POST'),
          data,
        })
        if (expected) expect(r.status(), path + ' ' + (await r.text())).toBe(expected)
        else expect(r.ok(), path + ' ' + r.status() + ' ' + (await r.text())).toBeTruthy()
        return r.status() === 204 ? null : await r.json()
      }
      async function page(user, mobile = false, timezoneId = 'Asia/Shanghai') {
        if (typeof user === 'string' && user.startsWith('reviewer') && !process.env.TEAMUP_ADMIN_DIR)
          throw new Error('跨端测试需要将 TEAMUP_ADMIN_DIR 设为已构建的管理端仓库路径')
        const context = await browser.newContext({
          baseURL,
          timezoneId,
          locale: 'zh-CN',
          ...(mobile
            ? { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true }
            : { viewport: { width: 1366, height: 900 } }),
        })
        context.setDefaultTimeout(10000)
        contexts.push(context)
        if (user) {
          const admin = typeof user === 'string' && user.startsWith('reviewer')
          const r = await context.request.post((admin ? '/admin' : '') + '/api/v1/auth/login', {
            headers: { 'X-Session-Mode': 'cookie' },
            data: admin ? { username: user, password } : { account: 'student' + user, password },
          })
          expect(r.status(), await r.text()).toBe(200)
        }
        const tab = await context.newPage()
        tab.on('pageerror', (err) => browserErrors.push(err.message))
        tab.on('websocket', (socket) => {
          sockets.add(socket)
          socket.once('close', () => sockets.delete(socket))
        })
        tab.on('request', (req) => {
          if (req.url().includes('/api/v1/')) requests.add(req)
        })
        tab.on('requestfinished', (req) => requests.delete(req))
        tab.on('requestfailed', (req) => requests.delete(req))
        tab.on('response', (response) => {
          if (response.status() >= 500 && response.url().endsWith('/events/batch'))
            browserErrors.push('events/batch HTTP ' + response.status())
        })
        return tab
      }
      const rows = async (sql, params) => (await db.query(sql, params)).rows
      const row = async (...args) => (await rows(...args))[0]
      const publish = (overrides = {}, user = 1) =>
        api(user, '/recruitments', {
          category: 'SPORT',
          title: '周末球场约球',
          description: '周末到学校运动场一起踢足球。',
          time_type: 'FLEXIBLE',
          time_note: '周末等大家到齐后协调开场时间',
          deadline: new Date(Date.now() + 5 * 86400000).toISOString(),
          location_type: 'OFFLINE',
          location: '学校运动场',
          capacity: 2,
          external_count: 0,
          visibility: 'SCHOOL',
          join_mode: 'APPLICATION',
          fee_type: 'FREE',
          contacts: [{ type: 'WECHAT', value: 'campus-team' }],
          ...overrides,
        })
      await use({
        assetStatus: async (user, id) => {
          await api(user, '/me')
          const response = await request.get('/api/v1/assets/' + id + '/content', {
            headers: { Authorization: 'Bearer ' + tokens.get(user) },
          })
          return response.status()
        },
        upload: async (user, buffer, purpose = 'RECRUITMENT') => {
          await api(user, '/me')
          const response = await request.post('/api/v1/assets?purpose=' + purpose, {
            headers: { Authorization: 'Bearer ' + tokens.get(user) },
            multipart: { file: { name: 'test.png', mimeType: 'image/png', buffer } },
          })
          expect(response.status(), await response.text()).toBe(201)
          return (await response.json()).id
        },
        page,
        api,
        publish,
        rows,
        row,
        control,
        mail: () => control('mail'),
        jobs: () => control('jobs'),
      })
    } finally {
      await Promise.allSettled(
        contexts.flatMap((context) =>
          context
            .pages()
            .map((page) => page.evaluate(() => window.dispatchEvent(new PageTransitionEvent('pagehide')))),
        ),
      )
      // Finish outstanding HTTP traffic and the chat close handshake before
      // shutting down the disposable server. Do not delay the next test forever.
      const limit = Date.now() + 1500
      while ((sockets.size || requests.size) && Date.now() < limit) await delay(25)
      await Promise.allSettled(contexts.map((context) => context.close()))
      if (server && server.exitCode === null) {
        server.stdin.end('stop\n')
        const timer = setTimeout(() => server.kill(), 5000)
        await exited
        clearTimeout(timer)
      }
      await db.end()
      try {
        await root.query('DROP DATABASE ' + name)
      } finally {
        await root.end()
      }
    }
    expect(browserErrors, 'browser or event delivery errors').toEqual([])
  },
})

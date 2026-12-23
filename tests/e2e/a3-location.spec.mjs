import { test, expect, button, dialog, checkView } from './fixture.mjs'

const date = (days) => new Date(Date.now() + days * 86400000).toISOString().slice(0, 10)
const weekly = () => ({
  time_type: 'WEEKLY',
  start_at: date(10) + 'T19:00:00+08:00',
  end_at: date(10) + 'T21:00:00+08:00',
  weekday: new Date(date(10)).getUTCDay() || 7,
  repeat_until: date(24),
  capacity: 4,
  join_mode: 'DIRECT',
  location: '南区体育馆',
})
const sessions = async (app, user) => (await app.api(user, '/me/calendar')).items

test('A3 只换第一场，原请假保留，重确认后导出新场馆', async ({ app }) => {
  const r = await app.publish(weekly())
  for (const u of [2, 3]) await app.api(u, '/recruitments/' + r.id + '/join', { version: 1 })
  const [first, second, third] = await sessions(app, 2)
  const path = '/occurrences/' + first.id
  const url = '/me/calendar?focus=' + first.id
  await app.api(2, path + '/attendance', { version: first.version, response: 'GOING' })
  await app.api(3, path + '/attendance', { version: first.version, response: 'LEAVE' })
  const owner = await app.page(1, true)
  await owner.goto(url)
  await button(owner, '更换地点').click()
  await dialog(owner).getByLabel('活动地点', { exact: true }).fill('北区体育馆')
  await dialog(owner).getByLabel('成员集合说明', { exact: true }).fill('二楼东门集合')
  await button(owner, '预览变更').click()
  await expect(dialog(owner)).toContainText('南区体育馆')
  await expect(dialog(owner)).toContainText('北区体育馆')
  await checkView(owner, 'a3-preview')
  await button(owner, '确认更换').click()
  await expect(dialog(owner)).toHaveCount(0)
  const latest = await sessions(app, 2)
  expect(latest.map((o) => o.location)).toEqual(['北区体育馆', '南区体育馆', '南区体育馆'])
  expect(latest.slice(1).map((o) => o.version)).toEqual([second.version, third.version])
  expect(latest[0].response).toBe('PENDING')
  expect((await sessions(app, 3))[0].response).toBe('LEAVE')
  const open = await app.api(4, '/recruitments/' + r.id)
  expect(JSON.stringify(open)).not.toContain('二楼东门集合')
  const student = await app.page(2)
  await student.goto(url)
  await expect(student.getByText(/二楼东门集合/).first()).toBeVisible()
  await button(student, '确认参加').click()
  await expect(student.locator('.badge', { hasText: '已确认' })).toBeVisible()
  const [file] = await Promise.all([student.waitForEvent('download'), button(student, '导出本场').click()])
  const { readFile } = await import('node:fs/promises')
  const ics = (await readFile(await file.path(), 'utf8')).replaceAll('\r\n ', '')
  expect(ics).toContain('UID:' + first.id + '@')
  expect(ics).toContain('LOCATION:北区体育馆')
  expect(ics).not.toContain('二楼东门集合')
  await app.api(2, path + '/attendance', { response: 'GOING', version: first.version }, 'POST', 409)
})

test('A3 批量备注保留各场地点，回应、取消后旧预览作废，提醒指向新地点', async ({ app }) => {
  const r = await app.publish({ ...weekly(), join_mode: 'APPLICATION' })
  const apply = async (user) =>
    app.api(user, '/recruitments/' + r.id + '/applications', { version: 1, message: '一起练习' })
  const a = await apply(2)
  await app.api(1, '/applications/' + a.id + '/accept', {})
  await apply(3)
  const [one, two, three] = await sessions(app, 1)
  const path = (o) => '/occurrences/' + o.id
  const preview = async (o, values) => {
    const current = (await sessions(app, 1)).find((i) => i.id === o.id)
    const body = {
      version: current.version,
      team_version: current.team.version,
      scope: 'ONE',
      location: '北区体育馆',
      location_type: 'OFFLINE',
      ...values,
    }
    const plan = await app.api(1, path(o) + '/preview-location', body)
    return {
      plan,
      save: (code = 200) =>
        app.api(1, path(o) + '/location', { ...body, preview_token: plan.token }, 'POST', code),
    }
  }
  const initial = await preview(two)
  expect(initial.plan.applications).toBe(1)
  await initial.save()
  expect((await app.api(3, '/notifications?filter=pending'))[0].type).toBe('APPLICATION_RECONFIRM')
  const tasks = () => app.api(2, '/notifications?filter=pending')
  expect(await tasks()).toMatchObject([{ type: 'OCCURRENCE_RESPONSE', reference_id: two.id }])
  const page = await app.page(2, true)
  await page.goto('/me')
  await expect(page.getByText(/北区体育馆/)).toHaveCount(1)
  await page.getByText('请回应出席安排').click()
  await expect(page).toHaveURL(new RegExp('focus=' + two.id))
  const note = { scope: 'FUTURE', note_only: true, meeting_note: '带学生证', location: '南区体育馆' }
  const stale = await preview(one, note)
  await app.api(2, path(two) + '/attendance', { version: 2, response: 'GOING' })
  await stale.save(409)
  const notes = await preview(one, note)
  expect(notes.plan.changes.map((c) => c.moved)).toEqual([false, false, false])
  await notes.save()
  const current = await sessions(app, 2)
  expect(current.map((x) => x.location)).toEqual(['南区体育馆', '北区体育馆', '南区体育馆'])
  expect(current[1]).toMatchObject({ version: 2, response: 'GOING', meeting_note: '带学生证' })
  expect(await tasks()).toHaveLength(0)
  const future = { scope: 'FUTURE', location: '西区体育馆' }
  const cancelled = await preview(one, future)
  await app.api(1, path(three) + '/cancel', {
    version: 1,
    team_version: current[0].team.version,
    scope: 'ONE',
    confirm: true,
  })
  await cancelled.save(409)
  const change = await preview(one, future)
  expect(change.plan.changes.map((c) => c.id)).toEqual([one.id, two.id])
  await change.save()
  expect((await tasks()).filter((t) => t.type === 'OCCURRENCE_RESPONSE').map((t) => t.reference_id)).toEqual([
    one.id,
    two.id,
  ])
  for (let n = 0; n < 2; n++)
    await app.control('calendar:' + new Date(Date.parse(two.start_at) - 24 * 3600000).toISOString())
  const notices = await app.api(2, '/notifications')
  const reminders = notices.filter((n) => n.type === 'ACTIVITY_START' && n.reference_id === two.id)
  expect(reminders).toHaveLength(1)
  expect(reminders[0].place_summary).toContain('西区体育馆')
  expect(JSON.stringify(notices)).not.toContain('带学生证')
})

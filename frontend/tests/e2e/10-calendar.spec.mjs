import { readFile } from 'node:fs/promises'
import { test, expect, button, link, dialog, checkView } from './fixture.mjs'

const date = (n) => new Date(Date.now() + n * 86400000).toISOString().slice(0, 10)
const at = (n, time = '19:00') => new Date(date(n) + 'T' + time + ':00+08:00').toISOString()
const week = (n = 10) => ({
  time_type: 'WEEKLY',
  start_at: at(n),
  end_at: at(n, '20:30'),
  weekday: new Date(date(n)).getUTCDay() || 7,
  repeat_until: date(n + 14),
})
const fixed = (n, start = '19:00', end = '20:30') => ({
  time_type: 'FIXED',
  start_at: at(n, start),
  end_at: at(n, end),
})
const advance = (app, start, hours) =>
  app.control('calendar:' + new Date(Date.parse(start) - hours * 3600000).toISOString())
const cal = (app, user = 2) => app.api(user, '/me/calendar')
const detail = (app, user, o) => app.api(user, '/occurrences/' + o.id)
const respond = (app, o, status, user = 2) =>
  app.api(user, '/occurrences/' + o.id + '/attendance', { response: status, version: o.version })
const view = (page, o) => page.goto('/me/calendar?focus=' + o.id)
const download = async (page, label) => {
  const [file] = await Promise.all([page.waitForEvent('download'), button(page, label).click()])
  expect(file.suggestedFilename()).toMatch(/\.ics$/)
  return (await readFile(await file.path(), 'utf8')).replaceAll('\r\n ', '')
}

test('10 文字周期补齐三周，在另一时区请假、导出、改期、推进提醒与退队', async ({ app }) => {
  const old = await app.publish({
    title: '图书馆每周自习',
    time_note: '周二或周五晚上待定',
    time_type: 'RECURRING',
    start_at: at(9),
    join_mode: 'DIRECT',
    capacity: 3,
    external_count: 1,
  })
  const path = '/recruitments/' + old.id
  await app.api(2, path + '/join', { version: 1 })
  await app.api(3, path + '/waitlist', { version: 1 })
  const member = await app.page(2, true, 'America/Los_Angeles')
  const captain = await app.page(1)
  await member.goto('/me')
  await member.locator('a[href="/me/calendar"]').click()
  await expect(member.getByText(/周二或周五晚上待定/)).toBeVisible()
  expect((await cal(app)).items).toHaveLength(0)
  await captain.goto('/me/calendar')
  await link(captain, '补全活动时间').click()
  await button(captain, '活动时间').click()
  await button(captain, '每周重复').click()
  await captain.getByLabel('首次日期与开始时刻').fill(date(10) + 'T19:00')
  await captain.getByLabel('结束时刻').fill('20:30')
  await captain.getByLabel(/重复至（含当天）/).fill(date(24))
  await expect(captain.getByText(/每周一次 · 共 3 场/)).toBeVisible()
  await button(captain, '确定').click()
  await button(captain, '预览并更新').click()
  await button(captain, '确认更新').click()
  await expect(captain.getByText(/查看后续 3 场/)).toBeVisible()
  await member.reload()
  await expect(member.locator('.calendar-row')).toHaveCount(3)
  await expect(member.locator('.calendar-row').first()).toContainText('19:00–20:30')
  await checkView(member, '10-calendar')
  await button(member, '按日查看').click()
  await member.getByLabel('选择日期').fill(date(17))
  await expect(member.locator('.calendar-row')).toHaveCount(1)
  await button(member, '近期日程').click()
  const [first, second, third] = (await cal(app)).items
  expect(new Date(first.start_at).toISOString()).toBe(at(10))
  expect((await cal(app, 3)).items).toHaveLength(0)
  await app.api(3, '/occurrences/' + first.id, undefined, 'GET', 404)
  await app.api(3, '/occurrences/' + first.id + '/export', undefined, 'GET', 404)
  await member.locator('.calendar-row').first().click()
  await button(member, '确认参加').click()
  await expect(member.locator('.badge', { hasText: '已确认' })).toBeVisible()
  expect((await detail(app, 2, first)).roster).toBeUndefined()
  const single = await download(member, '导出本场')
  expect(single.match(/BEGIN:VEVENT/g)).toHaveLength(1)
  expect(single).toContain('DTSTART;TZID=Asia/Shanghai:' + date(10).replaceAll('-', '') + 'T190000')
  expect(single).toContain('DTEND;TZID=Asia/Shanghai:' + date(10).replaceAll('-', '') + 'T203000')
  expect(single).toContain('UID:' + first.id + '@')
  expect(single).toContain('SUMMARY:图书馆每周自习')
  expect(single).toContain('LOCATION:学校运动场')
  expect(single).toContain('/me/calendar?focus=' + first.id)
  expect(single).not.toMatch(/campus-team|陈队长|陆同学|ATTENDEE|ORGANIZER/)
  const series = await download(member, '导出剩余场次')
  expect(series.match(/BEGIN:VEVENT/g)).toHaveLength(3)
  const waitBefore = await app.rows('select id,status from wait_entries')
  await view(member, second)
  await button(member, '本次请假').click()
  await expect(dialog(member)).toContainText('仅本次请假，不会退出队伍')
  await button(member, '确认请假').click()
  await expect(button(member, '撤销请假')).toBeVisible()
  expect(await app.rows('select id,status from wait_entries')).toEqual(waitBefore)
  await view(captain, first)
  await expect(captain.getByText('已确认 1 人')).toBeVisible()
  await expect(captain.getByText(/平台外 1 人/)).toBeVisible()
  await view(captain, second)
  await expect(captain.getByText('已请假 1 人')).toBeVisible()
  await checkView(captain, '10-attendance')
  await expect(captain.getByText('陆同学')).toBeVisible()
  for (const slot of [first, second]) for (const hours of [24, 2, 2]) await advance(app, slot.start_at, hours)
  const reminders = () =>
    app.rows('select occurrence_id,hours::int from start_reminders where user_id=102 order by hours desc')
  expect(await reminders()).toEqual([24, 2].map((hours) => ({ occurrence_id: first.id, hours })))
  await respond(app, third, 'GOING')
  await view(captain, third)
  await button(captain, '调整时间').click()
  await captain.getByLabel('新开始时间').fill(date(24) + 'T20:00')
  await captain.getByLabel('新结束时间').fill(date(24) + 'T21:30')
  await button(captain, '确认改期本场').click()
  await expect(captain.getByText('未确认 2 人')).toBeVisible()
  expect((await detail(app, 2, third)).response).toBe('PENDING')
  expect((await detail(app, 2, first)).response).toBe('GOING')
  await advance(app, third.start_at, 2)
  await app.api(2, path + '/leave', {})
  await advance(app, at(24, '20:00'), 2)
  expect(await reminders()).toHaveLength(2)
  expect((await cal(app)).items).toHaveLength(0)
  await app.api(2, '/occurrences/' + third.id + '/export', undefined, 'GET', 404)
})

test('10 申请前可返回，首尾相接与请假不冲突，审批期间新增冲突仅本人可见', async ({ app }) => {
  const mine = await app.publish({ ...week(), title: '本人私密课程', join_mode: 'DIRECT' }, 4)
  await app.api(2, '/recruitments/' + mine.id + '/join', { version: 1 })
  const next = await app.publish({ ...week(), title: '模拟比赛报名', capacity: 4 })
  const path = '/recruitments/' + next.id
  const adjacent = await app.publish({ ...fixed(10, '20:30', '21:00'), title: '接续的活动' }, 3)
  expect(await app.api(2, '/recruitments/' + adjacent.id + '/conflicts')).toHaveLength(0)
  const [o] = (await cal(app)).items
  expect(await app.api(2, path + '/conflicts')).toHaveLength(3)
  await respond(app, o, 'LEAVE')
  expect(await app.api(2, path + '/conflicts')).toHaveLength(2)
  await app.api(2, path + '/applications', { version: 1, message: '我要来' }, 'POST', 409)
  const m = await app.page(2, true)
  await m.goto(path)
  await button(m, '申请加入').click()
  await expect(dialog(m)).toContainText('有 2 场时间冲突')
  await dialog(m).getByText('查看冲突详情').click()
  await expect(dialog(m)).toContainText('本人私密课程')
  await checkView(m, '10-conflict')
  await button(m, '关闭').click()
  await expect(dialog(m)).toHaveCount(0)
  expect(await app.rows('select id from applications where recruitment_id=$1', [next.id])).toHaveLength(0)
  await button(m, '申请加入').click()
  await m.getByLabel(/申请留言/).fill('可以参加晚场')
  await expect(button(m, '确认申请')).toBeDisabled()
  await m.getByLabel('已了解冲突，仍要继续').check()
  await button(m, '确认申请').click()
  await expect(m.getByText(/申请已提交/)).toBeVisible()
  const a = await app.api(3, path + '/applications', { version: 1, message: '我会准时出现' })
  expect((await cal(app, 3)).items).toHaveLength(1)
  await app.api(3, '/recruitments/' + mine.id + '/join', { version: 1 }, 'POST', 409)
  await app.publish({ ...fixed(17), title: '另外一场私有日程' }, 3)
  await app.api(1, '/applications/' + a.id + '/accept', {})
  const notices = await app.rows("select user_id from notifications where type='SCHEDULE_CONFLICT'")
  expect(notices).toEqual([{ user_id: '103' }])
  const owner = await app.page(1)
  await owner.goto(path + '/applications')
  await expect(owner.getByText('可以参加晚场')).toBeVisible()
  await expect(owner.locator('body')).not.toContainText('本人私密课程')
  await expect(owner.locator('body')).not.toContainText('另外一场私有日程')
  const other = await app.page(3)
  await other.goto('/messages')
  await button(other, '查看冲突').click()
  await expect(other.getByText(/已有「另外一场私有日程」/)).toBeVisible()
})

test('10 直接加入、定向邀请和保留席补位都需要本人确认冲突', async ({ app }) => {
  await app.publish({ ...week(), title: '组会原始日程' }, 2)
  const member = await app.page(2, true)
  const direct = await app.publish({ ...fixed(10), title: '直接加入练习', join_mode: 'DIRECT' })
  await member.goto('/recruitments/' + direct.id)
  await button(member, '直接加入').click()
  await expect(dialog(member)).toContainText('组会原始日程')
  await expect(button(member, '确认加入')).toBeDisabled()
  await member.getByLabel('已了解冲突，仍要继续').check()
  await button(member, '确认加入').click()
  await expect(link(member, '成员名单')).toBeVisible()
  const invite = await app.publish({ ...fixed(17), title: '收到校队邀请' })
  await app.api(
    2,
    '/me/card',
    {
      action: 'PUBLISH',
      scope: 'SCHOOL',
      categories: ['SPORT'],
      role: '守门员',
      skills: ['扑救'],
      version: 0,
    },
    'PUT',
  )
  const inv = await app.api(1, '/recruitments/' + invite.id + '/invitations', {
    user_id: '102',
    version: 1,
    role: '后卫',
  })
  await app.api(2, '/invitations/' + inv.id + '/accept', {}, 'POST', 409)
  await member.goto('/me/invitations')
  await expect(member.getByText(/已有「组会原始日程」/)).toBeVisible()
  await button(member, '查看并确认加入').click()
  await expect(button(dialog(member), '确认并加入')).toBeDisabled()
  await member.getByLabel('已了解冲突，仍要继续').check()
  await button(dialog(member), '确认并加入').click()
  await expect(link(member, '进入队伍')).toBeVisible()
  const reserve = await app.publish({ ...fixed(24), title: '候补等到补位', join_mode: 'DIRECT' })
  const path = '/recruitments/' + reserve.id
  await app.api(4, path + '/join', { version: 1 })
  await app.api(2, path + '/waitlist', { version: 1 })
  await app.api(4, path + '/leave', {})
  const [offer] = await app.api(2, '/me/waitlist')
  await app.api(
    2,
    '/waitlist/' + offer.id + '/accept',
    { action_id: offer.action_id, version: offer.version },
    'POST',
    409,
  )
  await member.goto('/me/applications?tab=waitlist')
  await button(member, '确认补位').click()
  await expect(dialog(member)).toContainText('有 1 场时间冲突')
  await expect(button(member, '确认并入队')).toBeDisabled()
  await member.getByLabel('已了解冲突，仍要继续').check()
  await button(member, '确认并入队').click()
  await expect(link(member, '进入队伍')).toBeVisible()
  expect((await cal(app)).items).toHaveLength(6)
})

test('10 只重置受影响的场次，单场取消和单独关闭提醒不波及其他周', async ({ app }) => {
  const team = await app.publish({ ...week(), join_mode: 'DIRECT' })
  const base = '/recruitments/' + team.id
  await app.api(2, base + '/join', { version: 1 })
  const [a, b, c] = (await cal(app)).items
  for (const o of [a, b, c]) await respond(app, o, 'GOING')
  const owner = await app.page(1)
  const m = await app.page(2, true)
  const input = {
    version: b.version,
    team_version: b.team.version,
    scope: 'FUTURE',
    start_at: at(18),
    end_at: at(18, '20:00'),
    confirm: true,
  }
  await app.api(2, '/occurrences/' + b.id + '/reschedule', input, 'POST', 404)
  await app.api(
    1,
    '/occurrences/' + b.id + '/reschedule',
    { ...input, start_at: at(9), end_at: at(9, '21:00') },
    'POST',
    422,
  )
  await view(owner, b)
  await button(owner, '调整时间').click()
  await owner.getByLabel('生效范围').selectOption('FUTURE')
  await owner.getByLabel('新开始时间').fill(date(18) + 'T19:00')
  await owner.getByLabel('新结束时间').fill(date(18) + 'T20:00')
  await button(owner, '确认改期本场及后续').click()
  await expect(owner.getByText('未确认 2 人')).toBeVisible()
  const moved = (await cal(app)).items
  expect(moved.map((o) => o.id)).toEqual([a.id, b.id, c.id])
  expect(moved.map((o) => o.response)).toEqual(['GOING', 'PENDING', 'PENDING'])
  expect(moved.map((o) => new Date(o.start_at).toISOString())).toEqual([at(10), at(18), at(25)])
  await app.api(2, '/occurrences/' + b.id + '/attendance', { version: 1, response: 'GOING' }, 'POST', 409)
  await button(owner, '取消场次').click()
  await button(owner, '确认取消本场').click()
  await expect(owner.getByText(/本场已取消/)).toBeVisible()
  await app.api(2, '/occurrences/' + b.id + '/export', undefined, 'GET', 409)
  await view(m, a)
  const text = await download(m, '导出剩余场次')
  expect(text).not.toContain('UID:' + b.id + '@')
  expect(text).toContain('UID:' + c.id + '@')
  expect(text).toContain('SEQUENCE:2')
  await m.goto('/me/calendar')
  await button(m, '提醒设置').click()
  await m.getByLabel('提前 24 小时').uncheck()
  await button(m, '保存提醒设置').click()
  await expect(dialog(m)).toHaveCount(0)
  for (const s of moved) for (const hours of [24, 2]) await advance(app, s.start_at, hours)
  expect(
    await app.rows('select occurrence_id,hours::int from start_reminders where user_id=102 order by due_at'),
  ).toEqual([
    { occurrence_id: a.id, hours: 2 },
    { occurrence_id: c.id, hours: 2 },
  ])
  expect(
    await app.rows("select id from notifications where type='OCCURRENCE_CANCELLED' and user_id=102"),
  ).toHaveLength(1)
  expect(
    await app.rows("select id from notifications where type='OCCURRENCE_CHANGED' and user_id=102"),
  ).toHaveLength(1)
  await app.jobs()
  const mail = await app.mail()
  expect(JSON.stringify(mail)).toContain('活动场次已取消')
  expect(JSON.stringify(mail)).not.toContain('活动即将开始')
})

test('10 订阅、发现、海报与编辑读取实际周次，延长截止不恢复已取消场次', async ({ app }) => {
  await app.api(3, '/me/subscriptions', { name: '最近一周活动', category: 'SPORT', time: 'week' })
  const t = await app.publish({
    ...week(3),
    visibility: 'PUBLIC',
    join_mode: 'DIRECT',
    title: '校队常规训练',
    capacity: 4,
  })
  const base = '/recruitments/' + t.id
  await app.api(2, base + '/join', { version: 1 })
  const [first, second, third] = (await cal(app)).items
  const upcoming = async () =>
    (await app.api(3, '/recruitments?time=week')).items.filter((o) => o.id === t.id)
  expect(await upcoming()).toHaveLength(1)
  expect(
    await app.rows("select id from notifications where type='SUBSCRIPTION_MATCH' and user_id=103"),
  ).toHaveLength(1)
  await respond(app, second, 'GOING')
  await app.api(1, '/occurrences/' + first.id + '/cancel', {
    version: 1,
    team_version: first.team.version,
    scope: 'ONE',
    confirm: true,
  })
  expect(await upcoming()).toHaveLength(0)
  const poster = await app.api(null, base + '/share')
  expect(poster.public.sessions).toHaveLength(1)
  expect(new Date(poster.public.sessions[0].start_at).toISOString()).toBe(at(10))
  const owner = await app.page(1)
  // The team may load before /me on a cold edit-page visit.
  let release
  const ready = new Promise((resolve) => {
    release = resolve
  })
  await owner.route(
    '**/api/v1/me',
    async (route) => {
      await ready
      await route.continue()
    },
    { times: 1 },
  )
  const loaded = owner.waitForResponse((res) => new URL(res.url()).pathname === '/api/v1' + base)
  await owner.goto(base + '/edit')
  await loaded
  try {
    await expect(button(owner, '预览并更新')).toHaveCount(0)
    await expect(owner.getByText(/请先完成校园认证/)).toHaveCount(0)
  } finally {
    release()
  }
  await button(owner, '活动时间').click()
  await owner.getByLabel(/重复至（含当天）/).fill(date(24))
  await expect(owner.getByText(/每周一次 · 共 3 场/)).toBeVisible()
  await button(owner, '确定').click()
  await button(owner, '预览并更新').click()
  await button(owner, '确认更新').click()
  await expect(owner.getByText(/查看后续 3 场/)).toBeVisible()
  const feed = await cal(app)
  expect(feed.items.map((o) => o.status)).toEqual(['CANCELLED', 'SCHEDULED', 'SCHEDULED', 'SCHEDULED'])
  expect(feed.items[1]).toMatchObject({ id: second.id, response: 'GOING' })
  expect(feed.items[2].id).toBe(third.id)
  await app.api(1, '/occurrences/' + second.id + '/cancel', {
    version: second.version,
    team_version: feed.items[1].team.version,
    scope: 'FUTURE',
    confirm: true,
  })
  expect((await app.api(2, base)).recruit_status).toBe('CLOSED')
  expect((await cal(app)).items.every((o) => o.status === 'CANCELLED')).toBe(true)
  expect(await upcoming()).toHaveLength(0)
})

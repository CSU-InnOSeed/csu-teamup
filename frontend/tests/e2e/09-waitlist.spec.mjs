import { test, expect, button, link, dialog, checkView } from './fixture.mjs'
import { edit } from './admissions.mjs'
const decision = (w) => ({ version: w.version, action_id: w.action_id })
const entries = (app, user) => app.api(user, '/me/waitlist')
const pending = (app, user) => app.api(user, '/notifications?filter=pending')
const baseInput = { version: 1 }
const ignoreKeys = new Set([
  'id',
  'owner_id',
  'school_id',
  'school_name',
  'city_id',
  'city_name',
  'campus_id',
  'campus_name',
  'reserved_count',
  'published_at',
  'updated_at',
  'member_count',
  'activity_status',
  'moderation_status',
  'recruit_status',
])
const update = (team, changes) => ({
  ...Object.fromEntries(Object.entries(team).filter(([key]) => !ignoreKeys.has(key))),
  confirm_changes: true,
  ...changes,
})

test('09 直接型四人队按顺序补位，超时后普通报名不能插队', async ({ app }) => {
  const team = await app.publish({
    join_mode: 'DIRECT',
    capacity: 4,
    external_count: 1,
    visibility: 'PUBLIC',
  })
  const path = '/recruitments/' + team.id
  for (const user of [4, 5]) await app.api(user, path + '/join', baseInput)
  const first = await app.page(2, true)
  await first.goto(path)
  await button(first, '加入候补').click()
  await expect(dialog(first).getByText(/30 分钟/)).toBeVisible()
  await button(first, '确认登记候补').click()
  await expect(first.getByText(/当前顺位 · 第 1 位/)).toBeVisible()
  await app.api(3, path + '/waitlist', baseInput)
  expect((await entries(app, 3))[0].position).toBe(2)
  await app.api(4, path + '/leave', {})
  const offer = (await entries(app, 2))[0]
  expect(offer.status).toBe('OFFERED')
  expect((await app.api(6, path)).reserved_count).toBe(1)
  expect((await app.api(6, path)).remaining_count).toBe(0)
  expect((await app.api(6, '/recruitments')).items).toHaveLength(0)
  await app.api(6, path + '/join', baseInput, 'POST', 409)
  await first.goto('/messages?filter=pending')
  await button(first, '查看候补').click()
  await expect(first.getByText(/北京时间.*剩余/)).toBeVisible()
  await checkView(first, '09-waitlist')
  expect(await pending(app, 2)).toHaveLength(1)
  await app.rows("UPDATE wait_entries SET expires_at=now()-interval '1 second' WHERE user_id=102")
  await app.api(6, path + '/join', baseInput, 'POST', 409)
  expect(await pending(app, 2)).toHaveLength(0)
  expect((await app.api(2, '/waitlist/' + offer.id + '/accept', decision(offer))).status).toBe('EXPIRED')
  const next = (await entries(app, 3))[0]
  expect(next.status).toBe('OFFERED')
  await app.jobs()
  await app.jobs()
  expect(
    await app.rows("select id from notifications where type='WAITLIST_OFFER' and user_id=103"),
  ).toHaveLength(1)
  const second = await app.page(3, true)
  await second.goto('/me/applications')
  await link(second, '候补').click()
  await button(second, '确认补位').click()
  await button(second, '确认并入队').click()
  await link(second, '进入队伍').click()
  await expect(link(second, '成员名单')).toBeVisible()
  expect((await app.api(3, '/waitlist/' + next.id + '/accept', decision(next))).status).toBe('ACCEPTED')
  expect(await pending(app, 3)).toHaveLength(0)
  expect(await app.api(1, path)).toMatchObject({ confirmed_count: 4, reserved_count: 0, remaining_count: 0 })
  expect(await app.rows('select id from memberships where user_id=103 and left_at is null')).toHaveLength(1)
})

test('09 保留申请自愿转候补、队长跳选后与普通邀请争最后一席', async ({ app }) => {
  const team = await app.publish({ visibility: 'PUBLIC' })
  const path = '/recruitments/' + team.id
  const a = await app.api(2, path + '/applications', { version: 1, message: '有空' })
  await app.api(1, '/applications/' + a.id + '/hold', {})
  const b = await app.api(4, path + '/applications', { version: 1, message: '周末有空' })
  await app.api(1, '/applications/' + b.id + '/accept', {})
  await app.api(2, path + '/waitlist', baseInput, 'POST', 409)
  const captain = await app.page(1)
  await captain.goto(path + '/applications?filter=PENDING')
  await button(captain, '询问是否候补').click()
  await expect(captain.getByText('已询问候补')).toBeVisible()
  const first = await app.page(2, true)
  await first.goto('/messages?filter=pending')
  await button(first, '查看申请').click()
  await button(first, '转为候补').click()
  await expect(dialog(first).getByText(/转候补将结束本次申请/)).toBeVisible()
  await first.getByLabel('候补角色').fill('前锋')
  await button(first, '确认登记候补').click()
  await expect(first.getByText('等待队长选择')).toBeVisible()
  expect(await app.row('select status,held,reason from applications where id=$1', [a.id])).toMatchObject({
    status: 'WITHDRAWN',
    held: false,
    reason: 'converted_to_waitlist',
  })
  expect(await pending(app, 1)).toHaveLength(0)
  await app.api(3, path + '/waitlist', { ...baseInput, role: '后卫', skills: ['盯人'] })
  await app.api(4, path + '/leave', {})
  await app.api(
    5,
    '/me/card',
    { version: 0, action: 'PUBLISH', role: '中锋', scope: 'CITY', categories: ['SPORT'] },
    'PUT',
  )
  const invite = await app.api(1, path + '/invitations', { ...baseInput, user_id: '105', role: '中锋' })
  await captain.goto('/messages?filter=pending')
  await button(captain, '挑选候补').click()
  const candidate = captain.locator('section').filter({ hasText: '宋同学' })
  await expect(candidate.getByText(/盯人/)).toBeVisible()
  await button(candidate, '发出补位邀约').click()
  await button(captain, '确认发出').click()
  await expect(captain.getByText(/邀约已发出/)).toBeVisible()
  expect(await pending(app, 1)).toHaveLength(0)
  expect((await entries(app, 2))[0].status).toBe('WAITING')
  const offer = (await entries(app, 3))[0]
  const [joined, full] = await Promise.all([
    app.api(3, '/waitlist/' + offer.id + '/accept', decision(offer)),
    app.api(5, '/invitations/' + invite.id + '/accept', {}),
  ])
  expect(joined.status).toBe('ACCEPTED')
  expect(full.status).toBe('FULL')
  expect(await pending(app, 3)).toHaveLength(0)
  expect(await app.rows("select id from applications where status='PENDING'")).toHaveLength(0)
  expect(
    await app.rows('select id from memberships where user_id in (103,105) and left_at is null'),
  ).toHaveLength(1)
  await app.api(1, path + '/cancel', { version: 1, reason: '活动取消' })
  await app.jobs()
  expect((await entries(app, 2))[0].status).toBe('INVALIDATED')
  expect(await pending(app, 1)).toHaveLength(0)
})

test('09 两席同步保留、容量保护、暂停和改期清理旧凭证', async ({ app }) => {
  const team = await app.publish({
    join_mode: 'DIRECT',
    capacity: 4,
    external_count: 2,
    visibility: 'PUBLIC',
  })
  const path = '/recruitments/' + team.id
  await app.api(4, path + '/join', baseInput)
  for (const u of [2, 3, 5]) await app.api(u, path + '/waitlist', baseInput)
  const added = await edit(app, team, { external_count: 0 })
  expect(added.reserved_count).toBe(2)
  expect((await entries(app, 5))[0].status).toBe('WAITING')
  const old = (await entries(app, 2))[0]
  await app.api(1, path, update(added, { capacity: 3 }), 'PATCH', 409)
  await app.api(1, path + '/pause', { version: 2 })
  expect((await app.api(1, path)).reserved_count).toBe(0)
  expect((await entries(app, 2))[0].status).toBe('WAITING')
  await app.api(1, path + '/resume', { version: 3 })
  await app.api(2, '/waitlist/' + old.id + '/accept', decision(old), 'POST', 409)
  const changed = await edit(app, added, { version: 4, time_note: '新的时间以周六上午十点为准' })
  expect(changed.reserved_count).toBe(0)
  expect((await entries(app, 5))[0].status).toBe('RECONFIRM')
  const page = await app.page(2)
  await page.goto('/me/applications?tab=waitlist')
  await button(page, '重新确认意向').click()
  await expect(dialog(page).getByText(/新的时间/)).toBeVisible()
  await button(page, '愿意继续候补').click()
  await expect(button(page, '确认补位')).toBeVisible()
  await button(page, '放弃名额').click()
  await button(page, '确认退出').click()
  await expect(page.locator('span.badge').getByText('已放弃')).toBeVisible()
  expect((await app.api(1, path)).remaining_count).toBe(2)
})

test('09 转让后重选，拉黑释放保留，取消后不再生成邀约', async ({ app }) => {
  const team = await app.publish({ capacity: 3, visibility: 'PUBLIC' })
  const path = '/recruitments/' + team.id
  for (const student of [4, 5]) {
    const a = await app.api(student, path + '/applications', { version: 1, message: '一起参加' })
    await app.api(1, '/applications/' + a.id + '/accept', {})
  }
  for (const student of [2, 3]) await app.api(student, path + '/waitlist', baseInput)
  await app.api(5, path + '/leave', {})
  const row = (await entries(app, 2))[0]
  const offered = await app.api(1, '/waitlist/' + row.id + '/offer', decision(row))
  const handoff = await app.api(1, path + '/transfers', { version: 1, user_id: '104' })
  await app.api(4, '/transfers/' + handoff.id + '/accept', {
    version: 1,
    contacts: [{ type: 'WECHAT', value: 'campus-team' }],
  })
  await app.api(1, path + '/waitlist', undefined, 'GET', 404)
  expect(await pending(app, 1)).toHaveLength(0)
  expect(await pending(app, 4)).toHaveLength(1)
  await app.api(2, '/waitlist/' + row.id + '/accept', decision(offered), 'POST', 409)
  const back = (await entries(app, 2))[0]
  expect(back.status).toBe('WAITING')
  await app.api(4, '/waitlist/' + row.id + '/offer', decision(back))
  await app.api(2, '/me/blocked-users/104', undefined, 'PUT', 204)
  expect((await entries(app, 2))[0].status).toBe('INVALIDATED')
  expect(await pending(app, 4)).toHaveLength(1)
  const captain = await app.page(4)
  await captain.goto(path + '/waitlist')
  await expect(captain.getByText('宋同学')).toBeVisible()
  await expect(captain.getByText('陆同学')).toHaveCount(0)
  await app.api(4, path + '/cancel', { reason: '当日下雨', version: 2 })
  await app.jobs()
  expect(await pending(app, 4)).toHaveLength(0)
  expect((await entries(app, 3))[0].status).toBe('INVALIDATED')
})

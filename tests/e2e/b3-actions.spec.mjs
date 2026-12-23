import { test, expect, button, link, checkView } from './fixture.mjs'
import { invite } from './admissions.mjs'

const pending = (app, user, offset = 0) =>
  app.api(user, '/notifications?filter=pending&limit=20&offset=' + offset)

test('B3 候补与普通邀请按真实截止排序，全部已读不代替处理', async ({ app }) => {
  const team = await app.publish({ join_mode: 'DIRECT' })
  const path = '/recruitments/' + team.id
  await app.api(3, path + '/join', { version: 1 })
  const page = await app.page(2, true)
  await page.goto(path)
  await button(page, '加入候补').click()
  await expect(page.getByText(/最多保留 30 分钟/)).toBeVisible()
  const email = page.getByLabel(/今后的候补/)
  await expect(email).not.toBeChecked()
  await email.check()
  await button(page, '确认登记候补').click()
  await expect(page.getByText(/当前顺位/)).toBeVisible()
  expect((await app.api(2, '/me/notification-preferences')).offers).toBe(true)
  await app.api(3, path + '/leave', {})
  const team2 = await app.publish({ title: '周四羽毛球双打' })
  await invite(app, team2, 2)
  const tasks = await pending(app, 2)
  expect(tasks.map((t) => t.type)).toEqual(['WAITLIST_OFFER', 'INVITATION_PENDING'])
  expect(tasks[0]).toMatchObject({ held: true, pending_total: 2 })
  await page.goto('/messages?filter=pending')
  await expect(page.locator('.notice-title h2').first()).toHaveText('候补名额待确认')
  await expect(page.getByText(/已留位 · 还剩/)).toBeVisible()
  await expect(page.getByText(/普通邀请 · 不留位/)).toBeVisible()
  await button(page, '全部已读').click()
  await expect(button(page, '全部已读')).toBeDisabled()
  await expect(page.locator('.unread-dot')).toHaveCount(0)
  await checkView(page, 'b3-deadlines')
  expect(await pending(app, 2)).toHaveLength(2)
  await app.rows("UPDATE invitations SET expires_at=now()+interval '5 minutes' WHERE user_id=102")
  expect((await pending(app, 2)).map((t) => t.type)).toEqual(['INVITATION_PENDING', 'WAITLIST_OFFER'])
  await button(page, '查看候补').click()
  await button(page, '确认补位').click()
  await button(page, '确认并入队').click()
  await expect(link(page, '进入队伍')).toBeVisible()
  expect((await pending(app, 2)).map((t) => t.type)).toEqual(['INVITATION_PENDING'])
})

test('B3 同队申请合并，人数、组数与本人待办一致', async ({ app }) => {
  const team = await app.publish({ capacity: 4 })
  const apply = (user) =>
    app.api(user, '/recruitments/' + team.id + '/applications', { version: 1, message: '我愿意参加' })
  const a = await apply(2)
  const b = await apply(3)
  const tasks = await pending(app, 1)
  expect(tasks).toHaveLength(1)
  expect(tasks[0]).toMatchObject({ group_size: 2, pending_total: 2, group_total: 1 })
  expect((await app.api(1, '/me')).pending_total).toBe(2)
  const page = await app.page(1)
  await page.goto('/me')
  await link(page, '全部待处理').click()
  await expect(page.getByRole('heading', { name: '2 人申请' })).toBeVisible()
  await checkView(page, 'b3-group')
  await button(page, '查看全部').click()
  await expect(button(page, '同意')).toHaveCount(2)
  await app.api(2, '/applications/' + a.id + '/withdraw', {})
  expect((await pending(app, 1))[0].group_size).toBe(1)
  await app.api(3, '/applications/' + b.id + '/withdraw', {})
  expect(await pending(app, 1)).toHaveLength(0)
})

test('B3 21 份申请加 20 场出席提醒，分组先于分页，申请内页可办理', async ({ app }) => {
  const team = await app.publish({ capacity: 4 })
  const path = '/recruitments/' + team.id + '/applications'
  // Create extra classmates only in this test's disposable database.
  await app.rows(`INSERT INTO users SELECT (jsonb_populate_record(NULL::users,to_jsonb(u)||
    jsonb_build_object('id',100+i,'username','student'||i,'email','student'||i||'@example.test','nickname','同学'||i))).*
    FROM users u CROSS JOIN generate_series(8,25) i WHERE u.id=102`)
  await app.rows(`INSERT INTO verifications SELECT (jsonb_populate_record(NULL::verifications,to_jsonb(v)||
    jsonb_build_object('id',1100+i,'user_id',100+i,'student_digest','student'||i))).*
    FROM verifications v CROSS JOIN generate_series(8,25) i WHERE v.user_id=102`)
  await app.rows(`INSERT INTO identities SELECT (jsonb_populate_record(NULL::identities,to_jsonb(v)||
    jsonb_build_object('verification_id',1100+i,'user_id',100+i,'student_digest','student'||i))).*
    FROM identities v CROSS JOIN generate_series(8,25) i WHERE v.user_id=102`)
  const students = [2, 3, 4, ...Array.from({ length: 18 }, (_, i) => 8 + i)]
  const ids = []
  for (const user of students)
    ids.push((await app.api(user, path, { version: 1, message: '申请入队练习' })).id)
  const start = Date.now() + 8 * 86400000
  const scheduled = await app.publish({
    time_type: 'FIXED',
    start_at: new Date(start).toISOString(),
    end_at: new Date(start + 3600000).toISOString(),
    title: '多场练习提醒',
  })
  await app.rows(
    `INSERT INTO occurrences SELECT (jsonb_populate_record(NULL::occurrences,to_jsonb(o)||
    jsonb_build_object('id',5000+i,'ordinal',i,'start_at',now()+i*interval '1 hour','end_at',now()+i*interval '1 hour'+interval '40 minutes'))).*
    FROM occurrences o CROSS JOIN generate_series(2,21) i WHERE o.recruitment_id=$1`,
    [scheduled.id],
  )
  const first = await pending(app, 1)
  const last = await pending(app, 1, 20)
  expect(first).toHaveLength(20)
  expect(first.every((item) => item.type === 'OCCURRENCE_RESPONSE')).toBe(true)
  expect(last).toMatchObject([
    { type: 'APPLICATION_PENDING', group_size: 21, pending_total: 41, group_total: 21 },
  ])
  const page = await app.page(1, true)
  await page.goto('/messages?filter=pending&offset=20')
  await button(page, '查看全部').click()
  await expect(button(page, '同意')).toHaveCount(20)
  await button(page, '下一页').click()
  await expect(button(page, '同意')).toHaveCount(1)
  await app.api(1, '/applications/' + ids[0] + '/accept', {})
  await app.api(3, '/applications/' + ids[1] + '/withdraw', {})
  expect((await pending(app, 1, 20))[0].group_size).toBe(19)
})

test('B3 提醒偏好保存失败单独重试，过期留位移除，免打扰后不发过期邮件', async ({ app }) => {
  const team = await app.publish({ join_mode: 'DIRECT' })
  const path = '/recruitments/' + team.id
  await app.api(3, path + '/join', { version: 1 })
  const page = await app.page(2)
  const pref = '/me/notification-preferences'
  const hhmm = (offset) => new Date(Date.now() + 8 * 3600000 + offset * 60000).toISOString().slice(11, 16)
  await app.api(
    2,
    pref,
    { ...(await app.api(2, pref)), quiet: true, from: hhmm(-30), until: hhmm(80) },
    'PUT',
  )
  let fail = true
  await page.route('**/api/v1' + pref, (route) => {
    if (route.request().method() === 'PUT' && fail) {
      fail = false
      return route.abort()
    }
    return route.continue()
  })
  await page.goto(path)
  await button(page, '加入候补').click()
  await page.getByLabel(/今后的候补/).check()
  await button(page, '确认登记候补').click()
  await expect(page.getByText(/你已在候补队列/)).toBeVisible()
  await button(page, '仅重试邮件设置').click()
  await expect(page.getByText(/当前顺位/)).toBeVisible()
  expect(await app.rows('SELECT id FROM wait_entries WHERE user_id=102')).toHaveLength(1)
  await app.api(3, path + '/leave', {})
  const [offer] = await app.api(2, '/me/waitlist')
  await app.jobs()
  expect(
    await app.row("SELECT status,quiet_delayed FROM mail_tasks WHERE user_id=102 AND kind='WAITLIST_OFFER'"),
  ).toMatchObject({ status: 'QUEUED', quiet_delayed: true })
  await app.rows("UPDATE wait_entries SET expires_at=now()+interval '3 seconds' WHERE user_id=102")
  await page.goto('/messages?filter=pending')
  await expect(page.getByText(/不足 1 分钟/)).toBeVisible()
  await expect(page.getByText('暂无待处理事项')).toBeVisible()
  const result = await app.api(2, '/waitlist/' + offer.id + '/accept', {
    version: offer.version,
    action_id: offer.action_id,
  })
  expect(result.status).toBe('EXPIRED')
  expect(await app.rows('SELECT id FROM memberships WHERE user_id=102')).toHaveLength(0)
  await app.api(2, pref, { ...(await app.api(2, pref)), quiet: false }, 'PUT')
  await app.rows("UPDATE mail_tasks SET due_at=now()-interval '1 second' WHERE user_id=102")
  await app.jobs()
  expect(
    await app.row("SELECT status FROM mail_tasks WHERE user_id=102 AND kind='WAITLIST_OFFER'"),
  ).toMatchObject({ status: 'SKIPPED' })
  expect(JSON.stringify((await app.mail()).notices)).not.toContain('有候补名额等待确认')
})

test('B3 打开的确认弹窗到期停用，转让在其他设备撤回后刷新', async ({ app }) => {
  const team = await app.publish({ join_mode: 'DIRECT' })
  const path = '/recruitments/' + team.id
  await app.api(3, path + '/join', { version: 1 })
  await app.api(2, path + '/waitlist', { version: 1 })
  await app.api(3, path + '/leave', {})
  const peer = await app.page(2, true)
  await peer.goto('/me/applications?tab=waitlist')
  await button(peer, '确认补位').click()
  await expect(button(peer, '确认并入队')).toBeEnabled()
  await app.rows("UPDATE wait_entries SET expires_at=now()+interval '2 seconds' WHERE user_id=102")
  await peer.evaluate(() => window.dispatchEvent(new Event('focus')))
  await expect(peer.getByText(/状态可能已变/)).toBeVisible()
  await expect(button(peer, '确认并入队')).not.toBeEnabled()
  expect(await app.rows('SELECT id FROM memberships WHERE user_id=102')).toHaveLength(0)
  const other = await app.publish({ join_mode: 'DIRECT', title: '另一支队伍' })
  await app.api(2, '/recruitments/' + other.id + '/join', { version: 1 })
  const transfer = await app.api(1, '/recruitments/' + other.id + '/transfers', {
    user_id: '102',
    version: 1,
  })
  const url = '/transfers/' + transfer.id
  await peer.goto(url)
  await expect(button(peer, '拒绝')).toBeEnabled()
  await app.api(1, url + '/withdraw', { version: transfer.version })
  await peer.evaluate(() => window.dispatchEvent(new Event('focus')))
  await expect(button(peer, '拒绝')).toHaveCount(0)
  expect(await pending(app, 2)).toHaveLength(0)
})

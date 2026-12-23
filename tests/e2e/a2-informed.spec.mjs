import { test, expect, button, link, dialog, checkView } from './fixture.mjs'
import { invite, edit, consent } from './admissions.mjs'

const day = (n) => new Date(Date.now() + n * 86400000).toISOString().slice(0, 10)
const fixed = (n = 10) => ({
  time_type: 'FIXED',
  time_note: '',
  start_at: day(n) + 'T19:00:00+08:00',
  end_at: day(n) + 'T21:00:00+08:00',
  location: '南区体育馆',
})
const week = () => ({
  ...fixed(),
  time_type: 'WEEKLY',
  weekday: new Date(day(10)).getUTCDay() || 7,
  repeat_until: day(24),
  title: '羽毛球双打',
  requirements: '自备球拍',
  fee_type: 'AA',
  fee_note: '场地费每人约 20 元',
})
const get = async (app, x) => (await app.api(2, '/me/invitations?focus=' + x.id))[0]
const count = async (app, team) =>
  (
    await app.rows('SELECT id FROM memberships WHERE user_id=102 AND recruitment_id=$1 AND left_at IS NULL', [
      team.id,
    ])
  ).length
const accept = (x) => '/invitations/' + x.id + '/accept'
const open = (page, x) => page.goto('/me/invitations?focus=' + x.id)

test('A2 同学并发接受两个重叠邀请，后一个必须重新查看冲突再确认', async ({ app }) => {
  const firstTeam = await app.publish(fixed())
  const secondTeam = await app.publish({ ...fixed(), title: '另一场羽毛球' })
  const x = await invite(app, firstTeam, 2)
  const y = await app.api(1, '/recruitments/' + secondTeam.id + '/invitations', {
    version: 1,
    user_id: '102',
    role: '队友',
  })
  const first = await get(app, x)
  const second = await get(app, y)
  expect([first.terms.needs_confirmation, second.terms.needs_confirmation]).toEqual([false, false])

  // Let both requests enter their transactions before the first membership
  // can be inserted. Count blocked sessions in this disposable database only.
  const waiting = async () =>
    Number(
      (
        await app.row(`SELECT count(DISTINCT w.pid) AS count
    FROM pg_locks w JOIN pg_locks held ON held.pid=w.pid
    WHERE NOT w.granted AND held.relation='users'::regclass
    AND held.database=(SELECT oid FROM pg_database WHERE datname=current_database())`)
      ).count,
    )
  const attempts = []
  await app.rows('BEGIN')
  try {
    await app.rows('LOCK TABLE memberships IN SHARE MODE')
    attempts.push(app.api(2, accept(x), consent(first.terms)))
    await expect.poll(waiting).toBe(1)
    // Other team writes may need a foreign-key check on this student while
    // holding a team lock. A student row locked FOR UPDATE would block it.
    await app.rows('SELECT id FROM users WHERE id=102 FOR KEY SHARE NOWAIT')
    attempts.push(app.api(2, accept(y), consent(second.terms), 'POST', 409))
    await expect.poll(waiting).toBe(2)
  } finally {
    await app.rows('ROLLBACK')
    await Promise.allSettled(attempts)
  }
  const [joined, stale] = await Promise.all(attempts)
  expect(joined.status).toBe('ACCEPTED')
  expect(stale.code).toBe('review_changed')
  expect(await count(app, firstTeam)).toBe(1)
  expect(await count(app, secondTeam)).toBe(0)
  const refreshed = await get(app, y)
  expect(refreshed.status).toBe('PENDING')
  expect(refreshed.terms.conflicts).toHaveLength(1)
  expect((await app.api(2, accept(y), consent(refreshed.terms))).status).toBe('ACCEPTED')
  expect(await count(app, secondTeam)).toBe(1)
})

test('A2 三周安排、收费确认和陈旧页面重读，重复确认只入队一次', async ({ app }) => {
  const team = await app.publish(week())
  const x = await invite(app, team, 2)
  const old = await get(app, x)
  expect(old.terms.sessions).toHaveLength(3)
  expect(old.terms).toMatchObject({
    fee_note: '场地费每人约 20 元',
    needs_confirmation: true,
    fee_confirmation: true,
  })
  await app.api(2, accept(x), {}, 'POST', 409)
  await app.api(2, accept(x), { ...consent(old.terms), confirm_fee: false }, 'POST', 409)
  const student = await app.page(2, true)
  await open(student, x)
  await expect(student.getByText(/余 3 场/)).toBeVisible()
  await expect(student.getByText(/南区体育馆/).first()).toBeVisible()
  await expect(student.getByText(/自备球拍/)).toBeVisible()
  await expect(student.getByText(/每人约 20 元/)).toBeVisible()
  await checkView(student, 'a2-paid-mobile')
  await button(student, '查看并确认加入').click()
  const modal = dialog(student)
  const agree = modal.getByLabel('我已了解费用和安排')
  await expect(agree).not.toBeChecked()
  await expect(button(modal, '确认并加入')).toBeDisabled()
  await button(modal, '返回').click()
  expect(await count(app, team)).toBe(0)
  await button(student, '查看并确认加入').click()
  await agree.check()
  await edit(app, team, { fee_note: '场地费每人约 30 元' })
  await button(modal, '确认并加入').click()
  await expect(modal.getByText(/每人约 30 元/).first()).toBeVisible()
  await expect(agree).not.toBeChecked()
  expect(await count(app, team)).toBe(0)
  await checkView(student, 'a2-updated-modal')
  await agree.check()
  await button(modal, '确认并加入').click()
  await expect(link(student, '进入队伍')).toBeVisible()
  await expect(link(student, '下次安排')).toBeVisible()
  expect((await app.api(2, accept(x), consent(old.terms))).status).toBe('ACCEPTED')
  expect(await count(app, team)).toBe(1)
  expect(await app.api(1, '/recruitments/' + team.id + '/applications?status=PENDING')).toHaveLength(0)
  expect(
    await app.rows(
      "SELECT type FROM notifications WHERE type IN ('INVITATION_JOINED','INVITATION_ACCEPTED')",
    ),
  ).toHaveLength(2)
})

test('A2 免费明确一次加入，冲突只对本人可见，旧勾选不得跨冲突集合使用', async ({ app }) => {
  const team = await app.publish(fixed())
  const x = await invite(app, team, 2)
  const student = await app.page(2)
  await open(student, x)
  await expect(student.getByText(/未填写额外要求/)).toBeVisible()
  await checkView(student, 'a2-free-desktop')
  await button(student, '接受并加入').click()
  await expect(link(student, '进入队伍')).toBeVisible()
  expect(await count(app, team)).toBe(1)
  const next = await app.publish({ ...fixed(), title: '另一场羽毛球', fee_type: 'OTHER', fee_note: '自理' })
  const y = await app.api(1, '/recruitments/' + next.id + '/invitations', {
    version: 1,
    user_id: '102',
    role: '队友',
  })
  const read = await get(app, y)
  expect(read.terms.conflicts).toHaveLength(1)
  const [sent] = await app.api(1, '/me/invitations?sent=1&focus=' + y.id)
  expect(sent.terms.conflicts).toBeUndefined()
  expect(sent.terms.review_token).toBeUndefined()
  await app.api(2, '/recruitments/' + team.id + '/leave', {})
  await app.api(2, accept(y), consent(read.terms), 'POST', 409)
  expect(await count(app, next)).toBe(0)
  await open(student, y)
  await button(student, '拒绝').click()
  await expect(student.locator('.badge')).toHaveText('已拒绝')
})

test('A2 时间和地点待定再确认，末席被占只能自愿候补，失权旧卡移除地点', async ({ app }) => {
  const team = await app.publish({ location: '场地待定' })
  const x = await invite(app, team, 2)
  const student = await app.page(2)
  await open(student, x)
  await expect(student.getByText(/时间待定/)).toBeVisible()
  await expect(student.getByText(/地点待定/)).toBeVisible()
  await button(student, '查看并确认加入').click()
  expect(await count(app, team)).toBe(0)
  const a = await app.api(3, '/recruitments/' + team.id + '/applications', { version: 1, message: '我先来' })
  await app.api(1, '/applications/' + a.id + '/accept', {})
  await button(dialog(student), '接受待定安排并加入').click()
  await expect(student.getByText('名额已满，未加入')).toBeVisible()
  await expect(button(student, '申请候补')).toBeVisible()
  expect(await app.rows('SELECT id FROM wait_entries')).toHaveLength(0)
  const next = await app.publish(fixed(12))
  const y = await app.api(1, '/recruitments/' + next.id + '/invitations', {
    version: 1,
    user_id: '102',
    role: '队友',
    message: '南区体育馆',
  })
  const stale = await get(app, y)
  await app.api(2, '/me/card', { action: 'CLOSE', version: 1 }, 'PUT')
  const hidden = await get(app, y)
  expect(hidden.status).toBe('INVALIDATED')
  expect(JSON.stringify(hidden)).not.toContain('南区体育馆')
  await open(student, y)
  await expect(student.getByText('邀请已失效')).toBeVisible()
  await expect(student.locator('body')).not.toContainText('南区体育馆')
  expect((await app.api(2, accept(y), consent(stale.terms))).status).toBe('INVALIDATED')
})

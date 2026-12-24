import { test, expect, button, link, checkView } from './fixture.mjs'

test('04 合并待审邮件、取消订阅及临时失败后重试', async ({ app }) => {
  const owner = await app.page(1, true)
  let release
  const me = new Promise((resolve) => {
    release = resolve
  })
  await owner.route('**/api/v1/me', async (route) => {
    await me
    await route.continue()
  })
  await owner.goto('/me/settings')
  await expect(owner.getByRole('heading', { name: '账号与隐私' })).toBeVisible()
  await expect(owner.getByText('未绑定')).toHaveCount(0)
  await expect(button(owner, '绑定邮箱')).toHaveCount(0)
  release()
  await button(owner, '管理邮件提醒').click()
  await expect(owner.getByLabel('校园认证结果')).toBeChecked()
  await expect(owner.getByLabel('申请处理与入队结果')).toBeChecked()
  await expect(owner.getByLabel('活动取消或改期')).toBeChecked()
  await expect(owner.getByLabel(/私聊 30/)).not.toBeChecked()
  await expect(owner.getByText('发送到 s***@example.test')).toBeVisible()
  await owner
    .getByRole('heading', { name: '通知偏好' })
    .evaluate((el) => el.scrollIntoView({ block: 'start' }))
  await checkView(owner, '04-preferences')
  await owner.getByLabel(/收到申请或催办/).check()
  await button(owner, '保存通知偏好').click()
  await expect(owner.getByText('通知偏好已保存')).toBeVisible()
  const quiet = await app.page(3)
  await quiet.goto('/me/settings')
  await button(quiet, '管理邮件提醒').click()
  await quiet.getByLabel('申请处理与入队结果').uncheck()
  await button(quiet, '保存通知偏好').click()
  await expect(quiet.getByText('通知偏好已保存')).toBeVisible()
  const team = await app.publish({ capacity: 3 })
  const approvals = '/recruitments/' + team.id + '/applications'
  const ids = []
  for (const user of [2, 3, 4])
    ids.push((await app.api(user, approvals, { version: 1, message: '报名试试' })).id)
  await app.api(4, '/applications/' + ids[2] + '/withdraw', {})
  await app.rows("update mail_tasks set due_at=now()-interval '1 second'")
  await app.jobs()
  const merged = (await app.mail()).notices
  expect(merged).toHaveLength(1)
  expect(merged[0].subject).toContain('2 条')
  expect(merged[0].body).not.toContain(team.title)
  await app.control('mail-down')
  for (const id of ids.slice(0, 2)) await app.api(1, '/applications/' + id + '/accept', {})
  await app.jobs()
  expect(
    (await app.row("select status from mail_tasks where user_id=102 and kind='APPLICATION_ACCEPTED'")).status,
  ).toBe('RETRY')
  await quiet.goto('/messages')
  await expect(quiet.getByText('你的申请已通过')).toBeVisible()
  await app.control('mail-up')
  await app.rows("update mail_tasks set due_at=now()-interval '1 second' where status='RETRY'")
  await app.jobs()
  await app.jobs()
  const delivered = (await app.mail()).notices
  expect(delivered).toHaveLength(2)
  expect(delivered[1].to).toBe('student2@example.test')
  const student = await app.page()
  const url = delivered[1].body.match(/https?:\/\/\S+/)[0]
  await student.goto(url)
  await student.getByPlaceholder('用户名或邮箱').fill('student2')
  await student.locator('[autocomplete=current-password]').fill('Test-only-2026')
  await student.locator('form button.primary').click()
  await expect(link(student, '前往队伍')).toBeVisible()
  expect(await app.rows('select id from memberships where user_id=102 and left_at is null')).toHaveLength(1)
})

test('04 首条催办失效后定位仍待处理的申请，无新申请时不重发旧申请', async ({ app }) => {
  const team = await app.publish({ capacity: 4 })
  const apply = (user) =>
    app.api(user, '/recruitments/' + team.id + '/applications', { version: 1, message: '想参加周末的足球赛' })
  const first = await apply(2)
  const previous = await apply(4)
  const path = '/me/notification-preferences'
  await app.api(1, path, { ...(await app.api(1, path)), applications: true }, 'PUT')
  await app.rows("UPDATE applications SET created_at=now()-interval '25 hours'")
  const remind = (id) => app.api(id === first.id ? 2 : 4, '/applications/' + id + '/nudge', {})
  await remind(first.id)
  const second = await apply(3)
  await app.api(2, '/applications/' + first.id + '/withdraw', {})
  const deliver = async () => {
    await app.rows("UPDATE mail_tasks SET due_at=now()-interval '1 second' WHERE status='QUEUED'")
    await app.jobs()
    return (await app.mail()).notices
  }
  const notices = await deliver()
  expect(notices).toHaveLength(1)
  expect(notices[0].subject).toContain('2 条')
  expect(notices[0].body).toContain('focus=' + second.id)
  const captain = await app.page(1, true)
  await captain.goto(notices[0].body.match(/https?:\/\/\S+/)[0])
  await expect(captain.getByText('宋同学').first()).toBeVisible()
  await remind(previous.id)
  await app.api(4, '/applications/' + previous.id + '/withdraw', {})
  expect(await deliver()).toHaveLength(1)
  expect(
    await app.rows("SELECT id FROM mail_tasks WHERE status='SKIPPED' AND reason='obsolete'"),
  ).toHaveLength(1)
})

test('04 免打扰延迟投递，换绑、停用和退订后不发旧邮件', async ({ app }) => {
  const path = '/me/notification-preferences'
  const defaults = await app.api(2, path)
  const hhmm = (offset) => new Date(Date.now() + 8 * 3600000 + offset * 60000).toISOString().slice(11, 16)
  await app.api(2, path, { ...defaults, quiet: true, from: hhmm(-30), until: hhmm(90) }, 'PUT')
  const team = await app.publish({ join_mode: 'DIRECT', capacity: 4 })
  const join = async (u) => app.api(u, '/recruitments/' + team.id + '/join', { version: 1 })
  await join(2)
  await app.jobs()
  expect((await app.mail()).notices).toHaveLength(0)
  expect(
    await app.row(
      "SELECT status,quiet_delayed, due_at>now()+interval '80 minutes' AS later FROM mail_tasks WHERE user_id=102",
    ),
  ).toMatchObject({ status: 'QUEUED', quiet_delayed: true, later: true })
  await app.api(2, path, defaults, 'PUT')
  await join(3)
  await join(4)
  await app.api(4, path, { ...defaults, results: false }, 'PUT')
  await app.rows("UPDATE users SET email='new-box@example.test' WHERE id=102")
  await app.rows("UPDATE users SET status='DISABLED' WHERE id=103")
  await app.rows("UPDATE mail_tasks SET due_at=now()-interval '1 second' WHERE status='QUEUED'")
  await app.jobs()
  expect((await app.mail()).notices).toHaveLength(0)
  expect(
    (await app.rows("SELECT reason FROM mail_tasks WHERE status='SKIPPED' ORDER BY user_id")).map(
      (row) => row.reason,
    ),
  ).toEqual(['binding_changed', 'binding_changed', 'unsubscribed'])
  const profile = await app.page(4)
  await profile.goto('/me/settings')
  await button(profile, '管理邮件提醒').click()
  await expect(profile.getByLabel('申请处理与入队结果')).not.toBeChecked()
  await profile.goto('/messages')
  await expect(profile.getByText(/已.*加入队伍/).first()).toBeVisible()
})

test('04 私聊满半小时按会话通知，每日限一封，已读或静音后取消', async ({ app }) => {
  const team = await app.publish()
  const path = '/me/notification-preferences'
  await app.api(1, path, { ...(await app.api(1, path)), chat: true }, 'PUT')
  const conversations = await Promise.all(
    [2, 3, 4].map((u) => app.api(u, '/recruitments/' + team.id + '/conversations', {})),
  )
  const chat = (u) => '/conversations/' + conversations[u - 2].id
  const send = (u, key) => app.api(u, chat(u) + '/messages', { body: '请勿写入业务邮件', client_id: key })
  await send(2, 'one')
  await send(2, 'two')
  await send(3, 'already-seen')
  await send(4, 'no-reminder')
  const jobs = () => app.rows("SELECT status,reason FROM mail_tasks WHERE kind='CHAT_UNREAD'")
  expect(await jobs()).toHaveLength(3)
  await app.jobs()
  expect((await app.mail()).notices).toHaveLength(0)
  const captain = await app.page(1, true)
  await captain.goto('/messages/' + conversations[1].id)
  await expect(captain.getByText('请勿写入业务邮件')).toBeVisible()
  await expect.poll(async () => (await app.api(1, chat(3))).unread_count).toBe(0)
  await app.api(1, chat(4) + '/mute', { muted: true }, 'PUT')
  const age = async () => {
    await app.rows("UPDATE chat_messages SET created_at=now()-interval '31 minutes'")
    await app.rows(
      "UPDATE mail_tasks SET created_at=now()-interval '31 minutes',due_at=now()-interval '1 minute' WHERE status='QUEUED'",
    )
    await app.jobs()
  }
  await age()
  const notices = (await app.mail()).notices
  expect(notices).toHaveLength(1)
  expect(notices[0].body).not.toContain('请勿写入业务邮件')
  expect(notices[0].body).toContain('/messages/' + conversations[0].id)
  expect((await jobs()).filter((j) => j.status === 'SKIPPED')).toHaveLength(2)
  await send(2, 'same-day')
  await age()
  expect((await app.mail()).notices).toHaveLength(1)
})

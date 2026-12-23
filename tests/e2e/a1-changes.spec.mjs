import { test, expect, button, dialog, checkView } from './fixture.mjs'
import { input, invite, edit, consent } from './admissions.mjs'

test('A1 拉黑限制私聊和催办，原申请仍可在扩招和改费后确认、审批', async ({ app }) => {
  const team = await app.publish({ capacity: 3 })
  const path = '/recruitments/' + team.id
  const a = await app.api(2, path + '/applications', { version: 1, message: '申请同队踢球' })
  await app.api(2, path + '/conversations', {})
  await app.api(1, '/me/blocked-users/102', {}, 'PUT')
  await app.rows("UPDATE applications SET created_at=now()-interval '25 hours' WHERE id=$1", [a.id])
  const preview = await app.api(1, path + '/preview-edit', input(team, { capacity: 4 }))
  expect(preview).toMatchObject({
    applications: 1,
    removed_applications: 0,
    after: { join_mode: 'APPLICATION' },
  })
  const bigger = await edit(app, team, { capacity: 4 })
  await edit(app, bigger, { fee_type: 'AA', fee_note: '每人约 20 元' })
  const [pending] = await app.api(2, '/me/applications')
  expect(pending).toMatchObject({ status: 'RECONFIRM', id: a.id })
  const ref = '/applications/' + a.id
  await app.api(2, ref + '/reconfirm', consent(pending.terms))
  const [confirmed] = await app.api(2, '/me/applications')
  expect(confirmed).toMatchObject({ status: 'PENDING', id: a.id, can_chat: false, can_nudge: false })
  await app.api(2, ref + '/nudge', {}, 'POST', 409)
  const accepted = await app.api(1, ref + '/accept', { version: confirmed.terms_version })
  expect(accepted.status).toBe('ACCEPTED')
})

test('A1 改费通知只发给预览中的队员，连续编辑后逐次显示差异，离队后隐藏', async ({ app }) => {
  const team = await app.publish({ capacity: 3, join_mode: 'DIRECT' })
  const path = '/recruitments/' + team.id
  await app.api(3, path + '/join', { version: 1 })
  const fee = { fee_type: 'AA', fee_note: '每人约 20 元' }
  const preview = await app.api(1, path + '/preview-edit', input(team, fee))
  expect(preview).toMatchObject({ members: 1, after: { join_mode: 'DIRECT' } })
  const aa = await edit(app, team, fee)
  const changes = async (user) =>
    (await app.api(user, '/notifications')).filter(
      (n) => n.type === 'RECRUITMENT_CHANGED' && n.recruitment_id === team.id,
    )
  expect(await changes(1)).toHaveLength(0)
  expect(await changes(3)).toHaveLength(preview.members)
  const latest = await edit(app, aa, { fee_note: '每人约 30 元', requirements: '自备球拍' })
  const notices = await changes(3)
  expect(notices).toHaveLength(2)
  expect(notices[0].terms_summary).toMatch(/费用.*每人约 20 元.*每人约 30 元.*参与要求.*自备球拍/)
  expect(notices[1].terms_summary).toMatch(/费用.*免费.*每人约 20 元/)
  expect(notices[1].terms_summary).not.toContain('30 元')
  expect(JSON.stringify(notices)).not.toContain('campus-team')
  const student = await app.page(3, true)
  await student.goto('/messages')
  await expect(student.getByText(notices[0].terms_summary)).toBeVisible()
  const start = Date.now() + 10 * 86400000
  const updated = await edit(app, latest, {
    time_type: 'FIXED',
    time_note: '',
    location: '南区体育馆',
    fee_note: '每人约 40 元',
    start_at: new Date(start).toISOString(),
    end_at: new Date(start + 3600000).toISOString(),
  })
  const [rescheduled] = await app.api(3, '/notifications')
  expect(rescheduled.type).toBe('ACTIVITY_RESCHEDULED')
  expect(rescheduled.terms_summary).toMatch(
    /时间.*时间待定.*地点.*南区体育馆.*费用.*每人约 30 元.*每人约 40 元/,
  )
  await app.api(3, path + '/leave', {})
  const summaries = async () => (await app.api(3, '/notifications')).filter((n) => n.terms_summary)
  expect(await summaries()).toHaveLength(0)
  await app.api(3, path + '/join', { version: updated.version })
  expect(await summaries()).toHaveLength(0)
})

test('A1 扩招保留原申请、暂时保留与普通邀请，过期预览不提交', async ({ app }) => {
  const team = await app.publish({ capacity: 3 })
  const path = '/recruitments/' + team.id
  const apply = (user) =>
    app.api(user, path + '/applications', { version: 1, message: '我愿意参加', intended_role: '搭档' })
  const one = await apply(2)
  const x = await invite(app, team, 4)
  const change = input(team, { capacity: 4 })
  const preview = () => app.api(1, path + '/preview-edit', change)
  const first = await preview()
  expect(first).toMatchObject({ applications: 1, invitations: 1, critical: false })
  const two = await apply(3)
  await app.api(1, '/applications/' + two.id + '/hold', {})
  const save = (token, expected) =>
    app.api(1, path, { ...change, preview_token: token, confirm_changes: true }, 'PATCH', expected)
  expect(await save(first.token, 409)).toMatchObject({ code: 'preview_changed' })
  expect((await app.api(1, path)).capacity).toBe(3)
  const impact = await preview()
  expect(impact).toMatchObject({ applications: 2, invitations: 1, critical: false })
  expect(await save(impact.token)).toMatchObject({ capacity: 4 })
  const apps = await app.api(1, path + '/applications?status=PENDING')
  expect(apps).toHaveLength(2)
  for (const [i, row] of [one, two].entries()) {
    expect(apps[i]).toMatchObject({ id: row.id, message: row.message, intended_role: row.intended_role })
    expect(Date.parse(apps[i].created_at)).toBe(Date.parse(row.created_at))
  }
  expect(apps[1].held).toBe(true)
  const [inv] = await app.api(4, '/me/invitations')
  expect(inv).toMatchObject({ id: x.id, role: x.role, message: x.message, status: 'PENDING' })
  expect(Date.parse(inv.expires_at)).toBe(Date.parse(x.expires_at))
  expect(Date.parse(inv.created_at)).toBe(Date.parse(x.created_at))
})

test('A1 连续改费只能确认最新版本，恢复原保留申请，截止未确认与撤回分别记录', async ({ app }) => {
  const team = await app.publish({ capacity: 4 })
  const path = '/recruitments/' + team.id
  const apply = (user) => app.api(user, path + '/applications', { version: 1, message: '我想参加' })
  const a = await apply(2)
  const b = await apply(3)
  const c = await apply(4)
  const base = '/applications/' + a.id
  await app.api(1, base + '/hold', {})
  await app.rows("UPDATE applications SET created_at=now()-interval '25 hours' WHERE user_id=102")
  await app.api(2, base + '/nudge', {})
  const aa = await edit(app, team, { fee_type: 'AA', fee_note: '每人约 20 元' })
  const get = async () => (await app.api(2, '/me/applications'))[0]
  const old = await get()
  expect(old.status).toBe('RECONFIRM')
  expect(old.terms.previous.fee_type).toBe('FREE')
  expect(await app.api(1, path + '/applications?status=PENDING')).toHaveLength(0)
  expect(await app.api(1, '/notifications?filter=pending')).toHaveLength(0)
  for (const action of ['accept', 'reject', 'ask-waitlist'])
    await app.api(1, base + '/' + action, {}, 'POST', 409)
  await app.api(1, base + '/reconfirm', consent(old.terms), 'POST', 404)
  await edit(app, aa, { fee_note: '每人约 30 元' })
  await app.api(2, base + '/reconfirm', consent(old.terms), 'POST', 409)
  const current = await get()
  expect(current.terms.previous.fee_type).toBe('FREE')
  expect(current.terms.fee_note).toBe('每人约 30 元')
  expect(await app.api(2, '/notifications?filter=pending')).toHaveLength(1)
  await app.api(2, base + '/reconfirm', consent(current.terms))
  expect(await get()).toMatchObject({
    status: 'PENDING',
    id: a.id,
    can_nudge: false,
    nudged_at: old.nudged_at,
  })
  expect((await app.api(1, path + '/applications?status=PENDING'))[0]).toMatchObject({ held: true, id: a.id })
  expect(await app.api(1, '/notifications?filter=pending')).toHaveLength(1)
  await app.api(1, base + '/accept', { version: 1 }, 'POST', 409)
  await app.api(3, '/applications/' + b.id + '/withdraw', {})
  await app.rows("UPDATE recruitments SET deadline=now()-interval '1 second' WHERE id=$1", [team.id])
  await app.jobs()
  expect(await app.row('SELECT status FROM applications WHERE id=$1', [b.id])).toMatchObject({
    status: 'WITHDRAWN',
  })
  expect(await app.row('SELECT status,reason FROM applications WHERE id=$1', [c.id])).toMatchObject({
    status: 'INVALIDATED',
    reason: 'unconfirmed_deadline',
  })
})

test('A1 缩小范围只结束失去资格的记录，延长报名不延长邀请', async ({ app }) => {
  const team = await app.publish({ capacity: 4, visibility: 'CITY' })
  const path = '/recruitments/' + team.id
  for (const user of [2, 5]) await app.api(user, path + '/applications', { version: 1, message: '愿意参加' })
  const x = await invite(app, team, 3)
  const shorter = await edit(app, team, { deadline: new Date(Date.now() + 40 * 60000).toISOString() })
  const school = await edit(app, shorter, { visibility: 'SCHOOL', deadline: team.deadline })
  expect((await app.api(2, '/me/applications'))[0].status).toBe('PENDING')
  const [hidden] = await app.api(5, '/me/applications')
  expect(hidden.status).toBe('INVALIDATED')
  expect(hidden.team).toBeUndefined()
  await app.api(5, path, undefined, 'GET', 404)
  const [kept] = await app.api(3, '/me/invitations')
  expect(kept).toMatchObject({ id: x.id, status: 'PENDING' })
  expect(Date.parse(kept.expires_at)).toBe(Date.parse(shorter.deadline))
  await edit(app, school, { visibility: 'SCHOOL' })
  expect(
    await app.rows("SELECT id FROM notifications WHERE type='APPLICATION_INVALIDATED' AND user_id=105"),
  ).toHaveLength(1)
})

test('A1 队长预览后记录变化要再确认，学生从通知恢复原申请并获批', async ({ app }) => {
  const team = await app.publish({ capacity: 3 })
  const path = '/recruitments/' + team.id
  const submit = (user) => app.api(user, path + '/applications', { version: 1, message: '周末都有时间' })
  const a = await submit(2)
  await invite(app, team, 4)
  const owner = await app.page(1, true)
  await owner.goto(path + '/edit')
  await owner.getByRole('spinbutton', { name: '招募人数' }).fill('3')
  await button(owner, '预览并更新').click()
  await expect(owner.getByText('新增 1 个名额，保留 1 份申请和 1 封邀请')).toBeVisible()
  const b = await submit(3)
  await app.api(1, '/applications/' + b.id + '/hold', {})
  await button(owner, '确认更新').click()
  await expect(owner.getByText('新增 1 个名额，保留 2 份申请和 1 封邀请')).toBeVisible()
  await checkView(owner, 'a1-capacity-mobile')
  await button(owner, '返回编辑').click()
  await expect(owner.getByRole('spinbutton', { name: '招募人数' })).toHaveValue('3')
  await button(owner, '预览并更新').click()
  await button(owner, '确认更新').click()
  await expect(owner).toHaveURL(new RegExp(path + '$'))
  const stale = await app.page(1)
  await stale.goto(path + '/applications')
  await expect(button(stale, '同意')).toHaveCount(2)
  await owner.goto(path + '/edit')
  await owner.locator('#composer-settings summary').click()
  await owner.getByRole('combobox', { name: '费用' }).selectOption('AA')
  await owner.getByLabel(/费用项目/).fill('每人 20 元')
  await button(owner, '预览并更新').click()
  await expect(owner.getByText('2 人需重新确认申请，1 封邀请需确认新条件')).toBeVisible()
  expect(await app.api(1, path + '/applications?status=PENDING')).toHaveLength(2)
  await button(owner, '确认更新').click()
  await expect(owner).toHaveURL(new RegExp(path + '$'))
  stale.once('dialog', (d) => d.accept())
  const [blocked] = await Promise.all([
    stale.waitForResponse((r) => r.url().endsWith('/applications/' + a.id + '/accept')),
    button(stale, '同意').first().click(),
  ])
  expect(blocked.status()).toBe(409)
  await expect(stale.getByText('等学生确认', { exact: true }).filter({ visible: true })).toHaveCount(2)
  await expect(button(stale, '同意')).toHaveCount(0)
  const student = await app.page(2, true)
  await student.goto('/messages?filter=pending')
  await expect(student.getByText('费用有变化，等你确认')).toBeVisible()
  await button(student, '查看申请').click()
  await expect(student.getByText(/每人 20 元/).first()).toBeVisible()
  await expect(student.getByText(/免费/)).toBeVisible()
  await checkView(student, 'a1-review-mobile')
  await button(student, '确认并继续申请').click()
  await expect(student.locator('.badge')).toHaveText('待处理')
  await stale.reload()
  stale.once('dialog', (d) => d.accept())
  await button(stale, '同意').click()
  await button(stale, '暂不发送').click()
  const other = await app.page(3)
  await other.goto('/me/applications')
  await checkView(other, 'a1-review-desktop')
  await button(other, '撤回申请').click()
  await button(dialog(other), '确认撤回').click()
  await expect(other.locator('.badge')).toHaveText('已撤回')
  const [x] = await app.api(4, '/me/invitations')
  await app.api(4, '/invitations/' + x.id + '/accept', consent(x.terms))
  expect(
    (await app.rows('SELECT user_id FROM memberships WHERE left_at IS NULL ORDER BY user_id')).map((r) =>
      Number(r.user_id),
    ),
  ).toEqual([101, 102, 104])
})

import { test, expect, button, dialog, checkView, password } from './fixture.mjs'
import { consent, edit, input } from './admissions.mjs'

const plan = {
  category: 'COMPETITION',
  title: '竞赛分工小队',
  capacity: 3,
  visibility: 'PUBLIC',
  role_plan: [
    { name: '编程', target: 1 },
    { name: '设计', target: 1, skills: '交互设计' },
  ],
}
const submit = (app, team, user, index = 0, flexible = false) =>
  app.api(user, '/recruitments/' + team.id + '/applications', {
    version: team.version,
    message: '周日可参与',
    role_id: team.role_plan[index].id,
    flexible,
  })

test('B5 同一岗位的两次并发审批只有一次成功，其他岗位不占用', async ({ app, request }) => {
  const team = await app.publish(plan)
  const path = '/recruitments/' + team.id
  const a = await submit(app, team, 2)
  const b = await submit(app, team, 3)
  const session = await request.post('/api/v1/auth/login', { data: { account: 'student1', password } })
  const headers = { Authorization: 'Bearer ' + (await session.json()).access_token }
  const decide = (id) =>
    request.post('/api/v1/applications/' + id + '/accept', { data: { version: 1 }, headers })
  const outcomes = await Promise.all([decide(a.id), decide(b.id)])
  expect(outcomes.map((r) => r.status()).sort()).toEqual([200, 409])
  expect(await outcomes.find((r) => r.status() === 409).json()).toMatchObject({ code: 'role_full' })
  const fresh = await app.api(1, path)
  expect(fresh.remaining_count).toBe(1)
  expect(fresh.role_availability).toMatchObject([
    { name: '编程', members: 1, remaining: 0 },
    { name: '设计', members: 0, remaining: 1 },
    { id: 'general', members: 1, remaining: 0 },
  ])
  expect(await app.api(1, path + '/applications?status=PENDING')).toHaveLength(1)
  const ordinary = await app.publish({ join_mode: 'DIRECT' })
  expect((await app.api(2, '/recruitments/' + ordinary.id + '/join', { version: 1 })).status).toBe('ACCEPTED')
})

const offer = (app, team, a, index = 1) =>
  app.api(1, '/recruitments/' + team.id + '/role-offers', {
    version: team.version,
    application_id: a.id,
    to_id: team.role_plan[index].id,
    message: '负责首页交互和原型演示',
  })
const myApp = async (app, user) => (await app.api(user, '/me/applications'))[0]
const approval = (app, a) => app.api(1, '/applications/' + a.id + '/accept', { version: a.terms_version })
const choose = (app, user, proposal, action = 'accept') =>
  app.api(user, '/role-offers/' + proposal.id + '/' + action, {
    to_id: proposal.to_id,
    ...(proposal.terms ? consent(proposal.terms) : { terms_version: proposal.terms_version }),
  })

test('B5 调剂须本人确认，拒绝或撤回意愿保留留言，候补留位优先于普通提议', async ({ app }) => {
  const team = await app.publish(plan)
  const path = '/recruitments/' + team.id
  const a = await submit(app, team, 2)
  const b = await submit(app, team, 3, 0, true)
  await approval(app, a)
  await offer(app, team, b)
  expect(await app.api(1, path + '/applications?status=PENDING')).toHaveLength(0)
  await app.api(1, '/applications/' + b.id + '/accept', { version: 1 }, 'POST', 409)
  let proposal = (await myApp(app, 3)).role_offer
  expect(proposal).toMatchObject({
    from_name: '编程',
    to_name: '设计',
    skills: '交互设计',
    status: 'PENDING',
  })
  expect((await app.api(3, path)).remaining_count).toBe(1)
  await app.api(
    2,
    '/role-offers/' + proposal.id + '/accept',
    { to_id: proposal.to_id, ...consent(proposal.terms) },
    'POST',
    404,
  )
  await app.api(
    3,
    '/role-offers/' + proposal.id + '/accept',
    { to_id: a.role_id, ...consent(proposal.terms) },
    'POST',
    409,
  )
  await choose(app, 3, proposal, 'decline')
  expect(await myApp(app, 3)).toMatchObject({ message: b.message, status: 'PENDING', flexible: false })
  await app.api(3, '/applications/' + b.id + '/flexibility', { flexible: true })
  await offer(app, team, b)
  proposal = (await myApp(app, 3)).role_offer
  await app.api(3, '/applications/' + b.id + '/flexibility', { flexible: false })
  expect((await choose(app, 3, proposal)).status).toBe('WITHDRAWN')
  await app.api(3, '/applications/' + b.id + '/flexibility', { flexible: true })
  await offer(app, team, b)
  proposal = (await myApp(app, 3)).role_offer
  const c = await submit(app, team, 4, 1)
  await approval(app, c)
  const w = await app.api(6, path + '/waitlist', { version: 1, role_id: c.role_id })
  await app.api(4, path + '/leave', {})
  const held = await app.api(1, '/waitlist/' + w.id + '/offer', { version: 1 })
  expect((await app.api(3, path)).role_availability[1]).toMatchObject({ reserved: 1, remaining: 0 })
  expect((await choose(app, 3, proposal)).status).toBe('FULL')
  expect(await myApp(app, 3)).toMatchObject({ message: b.message, status: 'PENDING' })
  expect(await app.rows('SELECT id FROM memberships WHERE user_id=103')).toHaveLength(0)
  await app.api(6, '/waitlist/' + w.id + '/withdraw', { version: held.version, action_id: held.action_id })
  expect((await app.api(3, path)).role_availability[1]).toMatchObject({ reserved: 0, remaining: 1 })
})

test('B5 岗位改名保留标识，只让受影响的申请人确认，删除需重选，旧提议无效', async ({ app }) => {
  const team = await app.publish(plan)
  const path = '/recruitments/' + team.id
  const a = await submit(app, team, 2, 0, true)
  const b = await submit(app, team, 3, 1)
  await offer(app, team, a)
  const old = (await myApp(app, 2)).role_offer
  const junior = await edit(app, team, {
    role_plan: [{ ...team.role_plan[0], name: '算法', skills: 'Go' }, team.role_plan[1]],
  })
  expect(junior.role_plan[0].id).toBe(a.role_id)
  expect((await choose(app, 2, old)).status).toBe('INVALIDATED')
  let current = await myApp(app, 2)
  expect(current).toMatchObject({ id: a.id, status: 'RECONFIRM', message: a.message, intended_role: '编程' })
  expect(await myApp(app, 3)).toMatchObject({ id: b.id, status: 'PENDING' })
  const changed = await edit(app, junior, { role_plan: [team.role_plan[1]] })
  current = await myApp(app, 2)
  await app.api(
    2,
    '/applications/' + a.id + '/reconfirm',
    { ...consent(current.terms), role_id: a.role_id },
    'POST',
    409,
  )
  await app.api(2, '/applications/' + a.id + '/reconfirm', { ...consent(current.terms), role_id: 'general' })
  expect(await myApp(app, 2)).toMatchObject({ role_id: 'general', message: a.message, status: 'PENDING' })
  await approval(app, await myApp(app, 3))
  await app.api(1, path + '/preview-edit', input(changed, { role_plan: [] }), 'POST', 409)
})

test('B5 直接加入按匹配岗位候补、转岗本人确认、队长交接保留分工并终止未完成提议', async ({ app }) => {
  const team = await app.publish({ ...plan, join_mode: 'DIRECT' })
  const path = '/recruitments/' + team.id
  const [dev, design] = team.role_plan
  const join = (user, role) => app.api(user, path + '/join', { version: 1, role_id: role.id })
  const wait = (user, role) => app.api(user, path + '/waitlist', { version: 1, role_id: role.id })
  await join(2, dev)
  await join(3, design)
  const first = await wait(4, dev)
  const second = await wait(5, design)
  await app.api(3, path + '/leave', {})
  expect((await app.api(4, '/me/waitlist'))[0]).toMatchObject({ id: first.id, status: 'WAITING' })
  const held = (await app.api(5, '/me/waitlist'))[0]
  expect(held).toMatchObject({ id: second.id, status: 'OFFERED', role: '设计' })
  await app.api(
    5,
    '/waitlist/' + second.id + '/accept',
    { version: held.version, action_id: held.action_id, role_id: dev.id },
    'POST',
    409,
  )
  await app.api(5, '/waitlist/' + second.id + '/accept', {
    version: held.version,
    action_id: held.action_id,
    role_id: design.id,
  })
  await app.api(5, path + '/leave', {})
  expect((await app.api(1, path)).remaining_count).toBe(1)
  const m = (await app.api(1, path + '/members')).find((m) => m.user_id === '102')
  const send = () =>
    app.api(1, path + '/role-offers', {
      membership_id: m.id,
      version: 1,
      to_id: design.id,
      message: '改做设计',
    })
  let o = await send()
  await choose(app, 2, o, 'decline')
  expect((await app.api(1, path + '/members'))[1].role_id).toBe(dev.id)
  o = await send()
  await choose(app, 2, o)
  expect(await app.api(1, path)).toMatchObject({ confirmed_count: 2, reserved_count: 1 })
  expect((await app.api(1, path + '/members'))[1].role_id).toBe(design.id)
  const next = (await app.api(4, '/me/waitlist'))[0]
  await app.api(4, '/waitlist/' + next.id + '/withdraw', { version: next.version, action_id: next.action_id })
  const back = await app.api(1, path + '/role-offers', {
    membership_id: m.id,
    version: 1,
    to_id: dev.id,
    message: '改回编程',
  })
  const transfer = await app.api(1, path + '/transfers', { user_id: '102', version: 1 })
  await app.api(2, '/transfers/' + transfer.id + '/accept', {
    version: 1,
    contacts: [{ type: 'WECHAT', value: 'new-owner' }],
  })
  expect((await choose(app, 2, back)).status).toBe('INVALIDATED')
  expect((await app.api(2, path + '/members'))[1]).toMatchObject({ role_id: design.id, role: 'OWNER' })
})

test('B5 浏览器发布、五处缺口、两次本人确认及离队释放', async ({ app }) => {
  const owner = await app.page(1)
  await owner.goto('/publish?category=COMPETITION')
  await owner.locator('#field-title input').fill('设计编程创意竞赛')
  await owner.locator('#field-description textarea').fill('线上同学一起设计有趣的作品参赛。')
  await button(owner, '活动时间').click()
  await button(owner, '时间协商').click()
  await owner.locator('#field-time_note input').fill('周末下午大家一起商议时间')
  await button(owner, '确定').click()
  await button(owner, '活动地点').click()
  await owner.locator('#field-location input').fill('科技楼')
  await button(owner, '确定').click()
  await owner.getByRole('spinbutton', { name: '招募人数' }).fill('2')
  await owner.locator('#composer-settings summary').click()
  await owner.getByLabel('按角色招募').check()
  await owner
    .getByLabel(/角色名/)
    .first()
    .fill('编程')
  await button(owner, '添加岗位').click()
  await owner
    .getByLabel(/角色名/)
    .last()
    .fill('编程')
  await expect(owner.getByText('角色名重复，请换一个名称')).toHaveCount(2)
  await owner
    .getByLabel(/角色名/)
    .last()
    .fill('设计')
  await owner
    .getByLabel(/技能要求/)
    .last()
    .fill('交互设计')
  await button(owner, '填写外部联系方式').click()
  await owner.locator('#field-contacts input').first().fill('campus-team')
  await checkView(owner, 'b5-editor-desktop')
  await button(owner, '预览并发布').click()
  await expect(owner.getByText(/队长暂不分岗/)).toBeVisible()
  const [published] = await Promise.all([
    owner.waitForResponse((r) => r.url().endsWith('/api/v1/recruitments') && r.request().method() === 'POST'),
    button(owner, '确认发布').click(),
  ])
  expect(published.status()).toBe(201)
  const team = await published.json()
  const path = '/recruitments/' + team.id
  await expect(owner).toHaveURL(new RegExp(path + '$'))
  const a = await submit(app, team, 2)
  await approval(app, a)
  const b = await app.page(3, true)
  const c = await app.page(4)
  const gaps = '编程已齐，设计缺 1'
  await b.goto('/')
  await expect(b.getByText(gaps, { exact: true })).toBeVisible()
  await app.api(
    3,
    '/me/card',
    { action: 'PUBLISH', scope: 'SCHOOL', categories: ['COMPETITION'], role: '设计', version: 0 },
    'PUT',
  )
  await owner.goto('/team-cards/103')
  await expect(owner.getByText(gaps, { exact: true })).toBeVisible()
  await owner.getByLabel(/邀请角色/).selectOption(team.role_plan[1].id)
  await button(owner, '预览邀请').click()
  await expect(dialog(owner).getByText(gaps, { exact: true })).toBeVisible()
  await checkView(owner, 'b5-invite-desktop')
  const apply = async (page, message) => {
    await page.goto(path)
    await expect(page.getByText(gaps, { exact: true })).toBeVisible()
    await button(page, '申请加入').click()
    await dialog(page)
      .getByLabel(/意向角色/)
      .selectOption(team.role_plan[0].id)
    await expect(dialog(page).getByText('编程已齐，仍缺设计 1 人')).toBeVisible()
    await expect(button(page, '改报设计')).toBeVisible()
    await expect(page.getByLabel(/申请调剂/)).not.toBeChecked()
    await page.getByLabel(/申请调剂/).check()
    await dialog(page)
      .getByLabel(/申请留言/)
      .fill(message)
    await checkView(page, page === b ? 'b5-apply-mobile' : 'b5-apply-desktop')
    await button(page, '确认申请').click()
    await expect(page.getByText(/申请已提交/)).toBeVisible()
  }
  await apply(b, '我愿意尝试别的岗位')
  await apply(c, '我也可以做交互设计')
  const propose = async (user) => {
    const a = await myApp(app, user)
    await owner.goto(path + '/applications?focus=' + a.id)
    await expect(owner.getByText(gaps, { exact: true })).toBeVisible()
    await expect(button(owner, '同意')).toBeDisabled()
    await button(owner, '提议调剂').click()
    await dialog(owner)
      .getByLabel(/建议岗位/)
      .selectOption(team.role_plan[1].id)
    await dialog(owner)
      .getByLabel(/工作说明/)
      .fill('完成交互原型')
    await expect(dialog(owner).getByText(/对方同意且仍有名额即加入/)).toBeVisible()
    await checkView(owner, 'b5-propose-desktop')
    await button(owner, '发送提议').click()
    await expect(button(owner, '撤回提议')).toBeVisible()
  }
  await propose(3)
  await b.goto('/messages?filter=pending')
  await button(b, '查看角色').click()
  await expect(b).toHaveURL(new RegExp(path + '$'))
  await expect(b.getByText('调剂 · 编程 → 设计')).toBeVisible()
  await button(b, '拒绝调剂').scrollIntoViewIfNeeded()
  await checkView(b, 'b5-respond-mobile')
  await button(b, '拒绝调剂').click()
  await expect(b.getByText(/已拒绝，原分工或申请保留/)).toBeVisible()
  expect(await myApp(app, 3)).toMatchObject({
    status: 'PENDING',
    message: '我愿意尝试别的岗位',
    current_member: false,
  })
  await propose(4)
  await c.goto('/me/applications')
  await button(c, '接受调剂并加入').click()
  await expect(c.locator('.badge')).toHaveText('已通过')
  const m = await app.row('SELECT role_id FROM memberships WHERE user_id=104 AND left_at IS NULL')
  expect(m.role_id).toBe(team.role_plan[1].id)
  await app.api(4, path + '/leave', {})
  await owner.goto(path)
  await expect(owner.getByText(gaps, { exact: true })).toBeVisible()
  await owner.setViewportSize({ width: 360, height: 780 })
  await owner.goto(path + '/edit')
  await expect(owner.getByLabel(/角色名/).last()).toHaveValue('设计')
  await owner
    .getByLabel(/角色名/)
    .last()
    .scrollIntoViewIfNeeded()
  await checkView(owner, 'b5-editor-mobile')
})

test('B5 受邀岗位先满不会改岗，队外与队长分工不重复计入人数，模板移除分配', async ({ app }) => {
  const team = await app.publish({
    ...plan,
    capacity: 5,
    external_count: 1,
    role_plan: [
      { name: '编程', target: 2, owner: true, external_count: 1 },
      { name: '设计', target: 1, skills: '交互设计' },
    ],
  })
  const path = '/recruitments/' + team.id
  const [dev, design] = team.role_plan
  const detail = await app.api(1, path)
  expect(detail).toMatchObject({ remaining_count: 3, confirmed_count: 2 })
  expect(detail.role_availability).toMatchObject([
    { name: '编程', members: 1, owner: true, external_count: 1, remaining: 0 },
    { name: '设计', remaining: 1 },
    { id: 'general', remaining: 2 },
  ])
  const copy = await app.api(1, path + '/reuse')
  expect(copy.role_plan[0]).toEqual({ name: '编程', target: 2, external_count: 0 })
  await app.api(
    2,
    '/me/card',
    { action: 'PUBLISH', scope: 'SCHOOL', categories: ['COMPETITION'], role: '设计', version: 0 },
    'PUT',
  )
  const x = await app.api(1, path + '/invitations', { user_id: '102', version: 1, role_id: design.id })
  const [invite] = await app.api(2, '/me/invitations')
  expect(invite).toMatchObject({ id: x.id, role_id: design.id, role: '设计' })
  await approval(app, await submit(app, team, 3, 1))
  const accept = '/invitations/' + x.id + '/accept'
  await app.api(2, accept, { ...consent(invite.terms), role_id: 'general' }, 'POST', 409)
  expect(await app.api(2, accept, consent(invite.terms), 'POST', 409)).toMatchObject({ code: 'role_full' })
  expect(await app.rows('SELECT id FROM memberships WHERE user_id=102')).toHaveLength(0)
  const peer = await app.page(2, true)
  await peer.goto('/me/invitations')
  await expect(button(peer, '结束邀请')).toBeVisible()
  await checkView(peer, 'b5-invite-full-mobile')
  await button(peer, '结束邀请').click()
  await expect(peer.locator('.badge')).toHaveText('已拒绝')
  const general = await app.api(2, path + '/applications', {
    version: 1,
    message: '愿意先加入团队',
    role_id: 'general',
  })
  await approval(app, general)
  const update = input(team, { role_plan: [dev, { ...design, external_count: 1 }] })
  await app.api(1, path + '/preview-edit', update, 'POST', 409)
  expect((await app.api(1, path)).remaining_count).toBe(1)
})

test('B5 审批候补跨岗保留由本人确认，过期释放并保留原意向', async ({ app }) => {
  const team = await app.publish(plan)
  const path = '/recruitments/' + team.id
  const [dev, design] = team.role_plan
  await approval(app, await submit(app, team, 2, 0))
  await approval(app, await submit(app, team, 3, 1))
  const wait = (user) => app.api(user, path + '/waitlist', { version: 1, role_id: dev.id })
  const w = await wait(4)
  const other = await wait(5)
  await app.api(3, path + '/leave', {})
  const send = (entry) =>
    app.api(1, '/waitlist/' + entry.id + '/offer', { version: entry.version, role_id: design.id })
  const initial = await send(other)
  expect(initial).toMatchObject({ role_id: dev.id, proposed_id: design.id })
  await app.rows("UPDATE wait_entries SET expires_at=now()-interval '1 second' WHERE id=$1", [other.id])
  await app.jobs()
  expect((await app.api(1, path)).role_availability[1]).toMatchObject({ remaining: 1, reserved: 0 })
  const owner = await app.page(1)
  await owner.goto(path + '/waitlist')
  await button(owner, '发出补位邀约').click()
  await owner.getByLabel(/补位岗位/).selectOption(design.id)
  await button(owner, '确认发出').click()
  await expect(owner.getByText(/本次补位岗位 · 设计/)).toBeVisible()
  const peer = await app.page(4, true)
  await peer.goto('/me/applications?tab=waitlist&focus=' + w.id)
  await expect(peer.getByText('编程已齐，设计 1 席待确认', { exact: true })).toBeVisible()
  await button(peer, '确认补位').click()
  await expect(dialog(peer).getByText('确认补位 · 编程 → 设计')).toBeVisible()
  await checkView(peer, 'b5-waitlist-mobile')
  await button(peer, '确认并入队').click()
  await expect(peer.locator('.badge')).toHaveText('已加入')
  expect(
    await app.row('SELECT role_id FROM memberships WHERE user_id=104 AND left_at IS NULL'),
  ).toMatchObject({ role_id: design.id })
})

test('B5 过期提议不能加入，双方注销时抹去分工说明，历史队伍清理时删除提议', async ({ app }) => {
  const team = await app.publish(plan)
  const path = '/recruitments/' + team.id
  const a = await submit(app, team, 2, 0, true)
  const b = await submit(app, team, 3, 0, true)
  await offer(app, team, a)
  await offer(app, team, b)
  const stale = (await myApp(app, 2)).role_offer
  const receipt = () =>
    app.row(
      "SELECT response FROM idempotencies WHERE action LIKE '%/role-offers/%' AND response->>'id'=$1 AND actor='student:101'",
      [stale.id],
    )
  expect((await receipt()).response).not.toHaveProperty('message')
  await app.rows(
    `UPDATE idempotencies SET response=response||'{"message":"old","skills":"x","from_name":"a","to_name":"b"}'::jsonb
     WHERE action LIKE '%/role-offers/%' AND response->>'id'=$1`,
    [stale.id],
  )
  await app.rows("UPDATE role_offers SET expires_at=now()-interval '1 second' WHERE id=$1", [stale.id])
  await app.jobs()
  expect((await choose(app, 2, stale)).status).toBe('EXPIRED')
  expect(await myApp(app, 2)).toMatchObject({ status: 'PENDING', current_member: false })
  await app.api(1, path + '/end', { version: 1 })
  const erase = async (user) => {
    await app.rows(
      "UPDATE users SET status='DELETION_PENDING',deletion_requested_at=now()-interval '8 days' WHERE id=$1",
      [user],
    )
    await app.jobs()
    expect(await app.row('SELECT status FROM users WHERE id=$1', [user])).toMatchObject({ status: 'DELETED' })
  }
  const offers = () =>
    app.rows('SELECT from_name,to_name,message,skills FROM role_offers WHERE recruitment_id=$1 ORDER BY id', [
      team.id,
    ])
  const wiped = { from_name: '', to_name: '', message: '', skills: '' }
  await erase(102)
  const cleaned = (await receipt()).response
  expect(cleaned.id).toBe(stale.id)
  for (const key of ['message', 'skills', 'from_name', 'to_name']) expect(cleaned).not.toHaveProperty(key)
  expect(await offers()).toMatchObject([wiped, { from_name: '编程', to_name: '设计' }])
  await erase(101)
  expect(await offers()).toEqual([wiped, wiped])
  await app.rows("UPDATE recruitments SET updated_at=now()-interval '2 years' WHERE id=$1", [team.id])
  await app.jobs()
  expect(await offers()).toEqual([])
})

test('B5 调剂日程冲突变化须重新同意，页面按服务端剩余时间停止确认', async ({ app }) => {
  const starts = Date.now() + 2 * 86400000
  const fixed = {
    time_type: 'FIXED',
    start_at: new Date(starts).toISOString(),
    end_at: new Date(starts + 3600000).toISOString(),
    deadline: new Date(starts - 3600000).toISOString(),
  }
  const team = await app.publish({ ...plan, ...fixed, fee_type: 'AA', fee_note: '每人十元' })
  const a = await submit(app, team, 2, 0, true)
  const proposal = await offer(app, team, a)
  const student = await app.page(2, true)
  await student.goto('/me/applications?focus=' + a.id)
  const agreed = student.getByLabel(/我已核对费用和时间冲突/)
  await agreed.check()
  const accept = button(student, '接受调剂并加入')
  await expect(accept).toBeEnabled()
  const other = await app.publish({ ...fixed, join_mode: 'DIRECT', title: '同时间的另一支队伍' }, 3)
  await app.api(2, '/recruitments/' + other.id + '/join', { version: 1, confirm_conflict: true })
  const refresh = async () => {
    const response = student.waitForResponse((r) => r.url().includes('/me/applications?focus='))
    await student.evaluate(() => window.dispatchEvent(new Event('focus')))
    const payload = await (await response).json()
    return payload[0].role_offer
  }
  const current = await refresh()
  expect(current.terms.conflicts).toHaveLength(1)
  await expect(agreed).not.toBeChecked()
  await expect(accept).toBeDisabled()
  await app.rows("UPDATE role_offers SET expires_at=now()+interval '3 seconds' WHERE id=$1", [proposal.id])
  const ending = await refresh()
  expect(Date.parse(ending.expires_at) - Date.parse(ending.server_time)).toBeLessThanOrEqual(3000)
  await agreed.check()
  await expect(accept).toBeEnabled()
  await expect(student.getByText('提议已过期')).toBeVisible()
  await expect(accept).toHaveCount(0)
  expect((await app.api(2, '/me/applications?focus=' + a.id))[0].current_member).toBe(false)
})

test('B5 直接加入由本人改报可选岗位，转岗从成员页明确接受且人数不变', async ({ app }) => {
  const team = await app.publish({ ...plan, join_mode: 'DIRECT' })
  const path = '/recruitments/' + team.id
  const [dev, design] = team.role_plan
  await app.api(2, path + '/join', { role_id: dev.id, version: 1 })
  const direct = await app.page(3, true)
  await direct.goto(path)
  await button(direct, '直接加入').click()
  await dialog(direct)
    .getByLabel(/意向角色/)
    .selectOption(dev.id)
  await expect(button(direct, '确认加入')).toBeDisabled()
  await button(direct, '改报设计').click()
  await expect(button(direct, '确认加入')).toBeEnabled()
  await expect(dialog(direct).getByText(/本次选择 · 设计/)).toBeVisible()
  await expect(dialog(direct).getByLabel(/申请调剂/)).toHaveCount(0)
  await checkView(direct, 'b5-direct-mobile')
  await button(direct, '确认加入').click()
  await expect(direct.getByRole('link', { name: '成员名单' })).toBeVisible()
  expect(
    await app.row('SELECT role_id FROM memberships WHERE user_id=103 AND left_at IS NULL'),
  ).toMatchObject({ role_id: design.id })
  await app.api(3, path + '/leave', {})
  const owner = await app.page(1)
  await owner.goto(path + '/members')
  await button(owner, '提出转岗').click()
  await dialog(owner)
    .getByLabel(/建议岗位/)
    .selectOption(design.id)
  await dialog(owner)
    .getByLabel(/工作说明/)
    .fill('负责页面交互和任务流程设计')
  await button(owner, '发送提议').click()
  await expect(button(owner, '撤回提议')).toBeVisible()
  const member = await app.page(2, true)
  await member.goto(path + '/members')
  await expect(member.getByText('当前分工 · 编程')).toBeVisible()
  await expect(member.getByText('转岗 · 编程 → 设计')).toBeVisible()
  await checkView(member, 'b5-transfer-mobile')
  await button(member, '接受转岗').click()
  await expect(member.getByText('当前分工 · 设计')).toBeVisible()
  await expect(member.getByText('编程缺 1，设计已齐', { exact: true })).toBeVisible()
  expect(await app.api(1, path)).toMatchObject({ confirmed_count: 2, remaining_count: 1 })
})

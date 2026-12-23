import { test, expect, button, link, dialog, checkView } from './fixture.mjs'

async function apply(page, id, blank = false) {
  await page.goto('/recruitments/' + id)
  await button(page, '申请加入').click()
  const form = dialog(page)
  const submit = form.locator('form button.primary')
  if (blank) {
    await form.locator('[name=message]').fill('   ')
    await submit.click()
    await expect(form.getByText(/不能只有空格/)).toBeVisible()
  }
  await form.locator('[name=intended_role]').fill('后卫')
  await form.locator('[name=message]').fill('周末都有时间，可以踢后卫。')
  await submit.click()
  await expect(page.getByText(/申请已提交/)).toBeVisible()
}

test('02 申请保留、单次提醒、私聊与同意', async ({ app }) => {
  const team = await app.publish()
  const student = await app.page(2, true)
  await apply(student, team.id, true)
  await app.rows("UPDATE applications SET created_at=now()-interval '25 hours' WHERE user_id=102")
  await student.goto('/me/applications')
  await expect(student.getByRole('heading', { name: team.title })).toBeVisible()
  await expect(student.getByText(/招募截止/)).toBeVisible()
  await button(student, '提醒队长').click()
  await expect(student.getByText('已提醒')).toBeVisible()
  await checkView(student, '02-application')
  const owner = await app.page(1)
  await owner.goto('/messages')
  await expect(owner.getByText('申请人提醒你处理加入申请')).toBeVisible()
  await button(owner, '查看申请').first().click()
  await expect(owner).toHaveURL(/applications.*focus=/)
  await button(owner, '查看全部申请').click()
  await owner.getByPlaceholder('按角色筛选').fill('后卫')
  await button(owner, '暂时保留').click()
  await expect(button(owner, '取消保留')).toBeVisible()
  await owner.getByText('只看暂时保留').click()
  await button(owner, '私聊申请人').click()
  await expect(owner).toHaveURL(/messages\/\d+/)
  await owner.getByLabel('消息内容').fill('欢迎，周六见。')
  await button(owner, '发送').click()
  await expect.poll(async () => Number((await app.row('select count(*) from chat_messages')).count)).toBe(1)
  await owner.goBack()
  owner.once('dialog', (d) => d.accept())
  await button(owner, '同意').click()
  await button(owner, '暂不发送').click()
  await student.goto('/messages')
  await button(student, '查看队伍状态').click()
  await expect(link(student, '成员名单')).toBeVisible()
  await student.reload()
  await expect(link(student, '成员名单')).toBeVisible()
  expect(
    Number((await app.row('select member_count from recruitments where id=$1', [team.id])).member_count),
  ).toBe(2)
  expect(await app.api(1, '/notifications?filter=pending')).toHaveLength(0)
  expect(await app.rows('select id from chat_conversations')).toHaveLength(1)
})

test('02 最后一席只通过一人', async ({ app }) => {
  const team = await app.publish()
  const path = '/recruitments/' + team.id
  for (const user of [2, 3]) await app.api(user, path + '/applications', { version: 1, message: '周末有空' })
  const pages = await Promise.all([app.page(1), app.page(1, true)])
  // Wait for both devices to see the same two candidates before either
  // can approve. Hold both real POSTs at the browser boundary, then release.
  const gate = Promise.withResolvers()
  const attempts = []
  const approve = /\/api\/v1\/applications\/\d+\/accept$/
  await Promise.all(
    pages.map(async (p) => {
      await p.goto(path + '/applications')
      await expect(button(p, '同意')).toHaveCount(2)
      await p.route(approve, async (route) => {
        attempts.push(route.request().url())
        if (attempts.length === pages.length) gate.resolve()
        await gate.promise
        await route.continue()
      }, { times: 1 })
    }),
  )
  const replies = await Promise.all(
    pages.map(async (p, i) => {
      p.once('dialog', (d) => d.accept())
      const [reply] = await Promise.all([
        p.waitForResponse((r) => approve.test(r.url()) && r.request().method() === 'POST'),
        button(p, '同意').nth(i).click(),
      ])
      return reply
    }),
  )
  expect(new Set(attempts).size).toBe(2)
  expect(replies.map((r) => r.status()).sort()).toEqual([200, 409])
  expect(await replies.find((r) => r.status() === 409).json()).toMatchObject({ code: 'recruitment_full' })
  await expect
    .poll(async () =>
      Number((await app.row("select count(*) from applications where status='ACCEPTED'")).count),
    )
    .toBe(1)
  await expect
    .poll(async () => Promise.all(pages.map((p) => p.locator('body').innerText())).then((b) => b.join(' ')))
    .toContain('名额已满')
  expect(await app.rows("select id from applications where status='PENDING'")).toHaveLength(1)
  expect(await app.rows('select id from memberships where user_id in (102,103) and left_at is null')).toHaveLength(1)
  expect(Number((await app.row('select member_count from recruitments where id=$1', [team.id])).member_count)).toBe(2)
  expect(await app.rows("select id from notifications where type='APPLICATION_ACCEPTED'")).toHaveLength(1)
})

test('02 转让后新队长接手申请，旧链接、旧私聊和旧邀请互相隔离', async ({ app }) => {
  const team = await app.publish({ capacity: 4 })
  const path = '/recruitments/' + team.id
  const apply = (id, message) => app.api(id, path + '/applications', { message, version: 1 })
  const captain = await apply(4, '愿意带队')
  await app.api(1, '/applications/' + captain.id + '/accept', {})
  const a = await apply(2, '周四课后可以过来踢球')
  const application = '/applications/' + a.id
  await app.api(1, application + '/hold', {})
  const chat = await app.api(1, application + '/conversation', {})
  const history = '/conversations/' + chat.id
  await app.api(1, history + '/messages', { body: '仅原队长知道的安排', client_id: 'before-transfer' })
  await app.api(
    3,
    '/me/card',
    { action: 'PUBLISH', scope: 'SCHOOL', categories: ['SPORT'], role: '后卫', skills: ['停球'], version: 0 },
    'PUT',
  )
  const invitation = await app.api(1, path + '/invitations', { user_id: '103', role: '后卫', version: 1 })
  const handoff = await app.api(1, path + '/transfers', { version: 1, user_id: '104' })
  await app.api(4, '/transfers/' + handoff.id + '/accept', {
    version: 1,
    contacts: [{ type: 'WECHAT', value: 'campus-team' }],
  })
  await app.api(1, application + '/accept', {}, 'POST', 404)
  await app.api(1, application + '/conversation', {}, 'POST', 404)
  await app.api(4, history + '/messages', undefined, 'GET', 404)
  expect((await app.api(3, '/invitations/' + invitation.id + '/accept', {})).status).toBe('INVALIDATED')
  expect(await app.api(1, '/notifications?filter=pending')).toHaveLength(0)
  expect(await app.api(4, '/notifications?filter=pending')).toHaveLength(1)
  const current = await app.page(4, true)
  await current.goto('/messages?filter=pending')
  await button(current, '查看申请').click()
  await expect(current.getByText(/周四课后/)).toBeVisible()
  await expect(button(current, '取消保留')).toHaveCount(0)
  const newChat = await app.api(4, application + '/conversation', {})
  expect(newChat.id).not.toBe(chat.id)
  await current.goto('/messages/' + newChat.id)
  await expect(current.getByLabel('消息内容')).toBeEnabled()
  await expect(current.locator('body')).not.toContainText('仅原队长知道的安排')
  await app.api(4, application + '/accept', {})
  expect(await app.rows('SELECT id FROM memberships WHERE user_id=102 AND left_at IS NULL')).toHaveLength(1)
  expect(await app.api(4, '/notifications?filter=pending')).toHaveLength(0)
})

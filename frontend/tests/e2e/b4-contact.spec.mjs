import { PNG } from 'pngjs'
import { test, expect, button, link, dialog, checkView } from './fixture.mjs'

test('B4 默认站内，验证外部联系后切回站内，加入后联系现任队长', async ({ app }) => {
  const owner = await app.page(1, true)
  await owner.goto('/publish')
  await expect(owner.locator('#composer-settings summary')).toContainText('站内联系')
  await button(owner.locator('#field-category'), '运动').click()
  await owner.locator('#field-title input').fill('站内自习小队')
  await owner.locator('#field-description textarea').fill('一起去本校图书馆看书学习，为期末做准备。')
  const day = new Date(Date.now() + 7 * 86400000).toISOString().slice(0, 10)
  await button(owner, '活动时间').click()
  await owner.locator('#field-start_at input').fill(day + 'T19:00')
  await owner.locator('#field-end_at input').fill(day + 'T21:00')
  await button(owner, '确定').click()
  await button(owner, '活动地点').click()
  await owner.locator('#field-location input').fill('校图书馆')
  await button(owner, '确定').click()
  await owner.locator('#composer-settings summary').click()
  await button(owner, '填写外部联系方式').click()
  await owner.getByLabel('加入方式').selectOption('DIRECT')
  await owner.locator('#composer-settings summary').click()
  await button(owner, '预览并发布').click()
  await expect(owner.locator('#field-contacts .field-error')).toBeVisible()
  await button(owner, '仅站内联系').click()
  await button(owner, '预览并发布').click()
  await expect(owner.getByText(/仅站内联系/)).toBeVisible()
  await button(owner, '确认发布').click()
  await expect(owner).toHaveURL(/recruitments\/\d+$/)
  const { id, contact_mode } = await app.row('SELECT id,contact_mode FROM recruitments')
  expect(contact_mode).toBe('IN_APP')
  expect(await app.rows('SELECT * FROM contacts')).toHaveLength(0)
  const student = await app.page(2, true)
  const access = []
  student.on('request', (r) => {
    if (new URL(r.url()).pathname.endsWith('/contacts')) access.push(r.url())
  })
  await student.goto('/recruitments/' + id)
  await button(student, '直接加入').click()
  await dialog(student).locator('form button.primary').click()
  await expect(link(student, '查看下次安排')).toBeVisible()
  await checkView(student, 'b4-members')
  await button(student, '联系队长').click()
  await expect(student).toHaveURL(/messages\/\d+/)
  expect(access).toEqual([])
  expect(await app.rows('SELECT * FROM chat_messages')).toHaveLength(0)
})
test('B4 不能以空入口偷换模式，撤销外部值及转让同步完成', async ({ app }) => {
  const r = await app.publish({ join_mode: 'DIRECT', capacity: 4 })
  const path = '/recruitments/' + r.id
  await app.api(2, path + '/join', { version: 1 })
  const change = (contacts, contact_mode, code) =>
    app.api(1, path + '/contacts', { contacts, contact_mode, version: 1 }, 'PUT', code)
  await change([], undefined, 422)
  await change([{ type: 'WECHAT', value: 'private-id' }], 'IN_APP', 422)
  await change([], 'IN_APP', 204)
  expect(await app.api(2, path + '/contacts')).toEqual([])
  await app.api(
    1,
    path + '/contacts',
    { version: 2, contact_mode: 'EXTERNAL', contacts: [{ type: 'QQ', value: '1234567' }] },
    'PUT',
    204,
  )
  const t = await app.api(1, path + '/transfers', { user_id: '102', version: 3 })
  await app.api(2, '/transfers/' + t.id + '/accept', {
    version: t.version,
    contact_mode: 'IN_APP',
    contacts: [],
  })
  expect(await app.api(1, path + '/contacts')).toEqual([])
  expect((await app.api(1, path)).owner.id).toBe('102')
})

test('B4 转让失败保留二维码，成功后旧图失效，站内联系只找现任队长', async ({ app }) => {
  const image = new PNG({ width: 240, height: 240 })
  image.data.fill(151)
  const qr = await app.upload(1, PNG.sync.write(image), 'CONTACT')
  const team = await app.publish({
    join_mode: 'DIRECT',
    capacity: 4,
    contacts: [{ type: 'WECHAT_QR', asset_id: qr }],
  })
  const path = '/recruitments/' + team.id
  for (const user of [2, 3]) await app.api(user, path + '/join', { version: 1 })
  const student = await app.page(3, true)
  const readQr = () => app.assetStatus(3, qr)
  const original = await app.api(3, path + '/conversations', {})
  expect(await readQr()).toBe(200)
  const t = await app.api(1, path + '/transfers', { user_id: '102', version: 1 })
  const accept = (mode, code) =>
    app.api(
      2,
      '/transfers/' + t.id + '/accept',
      { version: t.version, contact_mode: mode, contacts: [] },
      'POST',
      code,
    )
  await accept('EXTERNAL', 422)
  expect((await app.api(3, path)).owner.id).toBe('101')
  expect(await readQr()).toBe(200)
  await accept('IN_APP')
  expect([403, 404]).toContain(await readQr())
  await student.goto(path)
  await button(student, '联系队长').click()
  await expect(student).toHaveURL(/messages\/\d+$/)
  const current = await app.api(3, path + '/conversations', {})
  expect(current.id).not.toBe(original.id)
  expect(current.peer.id).toBe('102')
  await app.api(2, '/me/blocked-users/103', {}, 'PUT')
  await student.goto(path)
  await button(student, '联系队长').click()
  await expect(student.getByText(/暂时无法私聊/)).toBeVisible()
  expect(await app.rows('SELECT id FROM chat_messages')).toHaveLength(0)
})

test('B4 审批入队后仅站内入口直接联系队长，离队后撤下', async ({ app }) => {
  const team = await app.publish({ contact_mode: 'IN_APP', contacts: [] })
  const path = '/recruitments/' + team.id
  const a = await app.api(2, path + '/applications', { version: 1, message: '周末想一起打球' })
  await app.api(1, '/applications/' + a.id + '/accept', {})
  const page = await app.page(2)
  await page.goto('/me/applications')
  await expect(button(page, '联系队长')).toBeVisible()
  await expect(link(page, '查看队伍')).toBeVisible()
  await app.api(2, path + '/leave', {})
  await page.reload()
  await expect(page.getByText('已离队')).toBeVisible()
  await expect(button(page, '联系队长')).toHaveCount(0)
})

test('B4 两台设备同时编辑，刷新后仍用打开编辑时的版本', async ({ app }) => {
  const team = await app.publish()
  const path = '/recruitments/' + team.id
  const first = await app.page(1, true)
  await first.goto(path)
  await button(first, '查看联系方式').click()
  await button(first, '更新联系入口').click()
  first.once('dialog', (d) => d.dismiss())
  await button(first, '仅站内联系').click()
  await expect(dialog(first).locator('input').first()).toHaveValue('campus-team')
  first.once('dialog', (d) => d.accept())
  await button(first, '仅站内联系').click()
  await app.api(
    1,
    path + '/contacts',
    { version: 1, contacts: [{ type: 'QQ', value: '22446688' }], contact_mode: 'EXTERNAL' },
    'PUT',
    204,
  )
  await first.evaluate(() => window.dispatchEvent(new Event('focus')))
  await expect(dialog(first).getByText(/重新核对联系入口/)).toBeVisible()
  await expect(button(first, '保存联系入口')).toBeDisabled()
  expect((await app.api(1, path + '/contacts'))[0].value).toBe('22446688')
  await expect(
    app.rows("UPDATE recruitments SET contact_mode='UNKNOWN' WHERE id=$1", [team.id]),
  ).rejects.toMatchObject({ code: '23514' })
})

test('B4 队伍详情先于联系入口返回时，旧数据不能发起编辑', async ({ app }) => {
  const team = await app.publish()
  const path = '/recruitments/' + team.id
  const page = await app.page(1)
  await page.goto(path)
  await button(page, '查看联系方式').click()
  await expect(button(page, '更新联系入口')).toBeEnabled()
  const change = { version: 1, contacts: [{ type: 'QQ', value: '22557711' }], contact_mode: 'EXTERNAL' }
  await app.api(1, path + '/contacts', change, 'PUT', 204)
  let resume
  const hold = new Promise((resolve) => {
    resume = resolve
  })
  await page.route('**/contacts*', async (route) => {
    await hold
    await route.continue()
  })
  try {
    const incoming = page.waitForRequest((request) => {
      const url = new URL(request.url())
      return url.pathname.endsWith('/contacts') && url.searchParams.get('version') === '2'
    })
    await page.evaluate(() => window.dispatchEvent(new Event('focus')))
    await incoming
    await expect(button(page, '更新联系入口')).toHaveCount(0)
  } finally {
    resume()
  }
  await button(page, '更新联系入口').click()
  await expect(dialog(page).locator('input').first()).toHaveValue('22557711')
})

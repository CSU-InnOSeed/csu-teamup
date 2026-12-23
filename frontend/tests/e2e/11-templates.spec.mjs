import { test, expect, button, link, dialog, checkView } from './fixture.mjs'
import { PNG } from 'pngjs'

test('11 历史复用到个人模板、保存草稿和幂等发布', async ({ app }) => {
  const photo = new PNG({ width: 280, height: 360 })
  photo.data.fill(200)
  const image = await app.upload(1, PNG.sync.write(photo))
  const original = await app.publish({
    title: '上周末篮球交流',
    visibility: 'CITY',
    capacity: 4,
    external_count: 1,
    asset_ids: [image],
    join_mode: 'DIRECT',
    time_type: 'FIXED',
    start_at: new Date(Date.now() + 6 * 86400000).toISOString(),
    end_at: new Date(Date.now() + 7 * 86400000).toISOString(),
  })
  const path = '/recruitments/' + original.id
  await app.api(2, path + '/join', { version: 1 })
  await app.api(3, path + '/join', { version: 1 })
  await app.api(4, path + '/waitlist', { version: 1 })
  await app.api(1, path + '/end', { version: 1 })
  const past = await app.rows('SELECT * FROM occurrences WHERE recruitment_id=$1', [original.id])
  expect(past).toHaveLength(1)
  await app.api(2, '/me/subscriptions', { name: '周末篮球', category: 'SPORT', q: '篮球' })
  const historicalQueue = await app.rows('SELECT id,status FROM wait_entries WHERE recruitment_id=$1', [
    original.id,
  ])
  expect(historicalQueue).toHaveLength(1)
  expect(historicalQueue[0].status).toBe('INVALIDATED')
  const oldContacts = await app.rows('SELECT id FROM contacts WHERE recruitment_id=$1', [original.id])
  const oldMembers = await app.rows('SELECT id FROM memberships WHERE recruitment_id=$1 ORDER BY id', [
    original.id,
  ])
  await app.api(2, path + '/reuse', undefined, 'GET', 404)
  const owner = await app.page(1)
  await owner.goto('/me/owned')
  await button(owner, '已结束').click()
  await link(owner, '再次发布').click()
  await expect(owner.locator('#field-title input')).toHaveValue(original.title)
  await button(owner, '活动时间').click()
  await expect(owner.locator('#field-start_at input')).toHaveValue('')
  await expect(owner.locator('#field-end_at input')).toHaveValue('')
  await button(owner, '关闭').click()
  await expect(owner.locator('#composer-settings input[type=number]')).toHaveValue('0')
  await expect(owner.locator('#field-contacts input')).toHaveCount(0)
  await expect(owner.locator('footer').getByText('保存为模板')).toBeVisible()
  await button(owner, '保存为模板').click()
  await dialog(owner).locator('input[name=name]').fill('常用球局')
  await button(owner, '确认保存模板').click()
  await expect(owner.getByText('模板已保存')).toBeVisible()
  expect(await app.api(2, '/me/templates')).toHaveLength(0)
  const [template] = await app.api(1, '/me/templates')
  expect(template.payload).not.toHaveProperty('contacts')
  expect(template.payload).not.toHaveProperty('asset_ids')
  expect(template.payload).not.toHaveProperty('visibility')
  const again = await app.page(1, true)
  await again.goto('/me/templates')
  await link(again, '使用模板').click()
  const days = new Date(Date.now() + 4 * 86400000).toISOString().slice(0, 10)
  await button(again, '活动时间').click()
  await again.locator('#field-start_at input').fill(days + 'T15:00')
  await again.locator('#field-end_at input').fill(days + 'T17:00')
  await button(again, '确定').click()
  await again.locator('#composer-settings summary').click()
  await button(again, '填写外部联系方式').click()
  await button(again, '预览并发布').click()
  await expect(again.getByText(/请填写至少一个完整/)).toBeVisible()
  await again.locator('#field-contacts input').first().fill('new-contact')
  await button(again, '保存草稿').click()
  await expect(again.getByText('已保存', { exact: true })).toBeVisible()
  await again.goto('/me/drafts')
  await link(again, '继续编辑').click()
  await button(again, '预览并发布').click()
  await expect(again.getByText(/已确认 1 人 · 可招募 3 人/)).toBeVisible()
  await checkView(again, '11-template')
  expect(await app.rows('SELECT id FROM recruitments')).toHaveLength(1)
  let replayID
  await again.route('**/api/v1/recruitments', async (route) => {
    if (route.request().method() !== 'POST') return route.continue()
    const original = await route.fetch()
    const replay = await route.fetch()
    replayID = (await replay.json()).id
    return route.fulfill({ response: original })
  })
  await button(again, '确认发布').click()
  await expect(again.getByText(/招募已发布/)).toBeVisible()
  await expect(again).toHaveURL(new RegExp('/recruitments/' + replayID))
  const rows = await app.rows('select * from recruitments order by id')
  expect(rows).toHaveLength(2)
  expect(rows[0].activity_status).toBe('ENDED')
  expect(Number(rows[0].external_count)).toBe(1)
  expect(rows[1].visibility).toBe('SCHOOL')
  expect(Number(rows[1].member_count)).toBe(1)
  expect(await app.rows('SELECT id,status FROM wait_entries')).toEqual(historicalQueue)
  expect(await app.rows('SELECT id FROM occurrences WHERE recruitment_id=$1', [replayID])).toHaveLength(1)
  expect(await app.rows('SELECT * FROM occurrences WHERE recruitment_id=$1', [original.id])).toEqual(past)
  expect(
    await app.rows(
      "SELECT recruitment_id FROM notifications WHERE user_id=102 AND type='SUBSCRIPTION_MATCH'",
    ),
  ).toEqual([{ recruitment_id: replayID }])
  await expect
    .poll(async () => (await app.api('reviewer1', '/stats/weekly')).publishing)
    .toEqual([expect.objectContaining({ category: 'SPORT', channel: 'DRAFT', sample: 1 })])
  expect(await app.api(1, '/me/templates')).toHaveLength(1)
  expect(await app.api(1, '/me/drafts')).toHaveLength(0)
  expect((await app.api(1, '/recruitments/' + replayID + '/contacts'))[0].value).toBe('new-contact')
  expect(await app.rows('SELECT id FROM contacts WHERE recruitment_id=$1', [original.id])).toEqual(
    oldContacts,
  )
  expect(
    await app.rows('SELECT id FROM memberships WHERE recruitment_id=$1 ORDER BY id', [original.id]),
  ).toEqual(oldMembers)
})
test('11 停用分类与模板版本冲突', async ({ app }) => {
  const template = await app.api(1, '/me/templates', {
    name: '临时',
    payload: { category: 'SPORT', title: '周末球场约球' },
  })
  const owner = await app.page(1)
  await owner.goto('/me/templates')
  await button(owner, '重命名').click()
  await app.api(1, '/me/templates/' + template.id, { name: '另一台设备的名字', version: 1 }, 'PATCH')
  await dialog(owner).locator('[name=name]').fill('请求覆盖')
  await button(owner, '确认重命名').click()
  await expect(dialog(owner).getByText(/已被修改/)).toBeVisible()
  await app.api('reviewer1', '/categories/SPORT', { name: '运动', enabled: false }, 'PATCH')
  await owner.goto('/publish?example=SPORT')
  await expect(owner.getByText(/来源已清理/)).toBeVisible()
  await owner.goto('/publish?template=' + template.id)
  await expect(owner.locator('#field-title input')).toHaveValue('周末球场约球')
  await button(owner, '预览并发布').click()
  await expect(owner.getByText('请选择招募分类')).toBeVisible()
  expect(await app.rows('select id from recruitments')).toHaveLength(0)
})

test('11 选择模板不展示内置示例，重新空白发布前保护未保存内容', async ({ app }) => {
  const owner = await app.page(1)
  await owner.goto('/publish?blank=1')
  const title = owner.locator('#field-title input')
  await title.fill('周末羽毛球双打')
  await owner.locator('#composer-settings summary').click()
  await button(owner, '选择模板').click()
  await expect(owner.getByText('内置示例')).toHaveCount(0)
  await expect(owner.locator('a[href*="example="]')).toHaveCount(0)
  await link(owner, '空白发布').click()
  await button(owner, '继续编辑').click()
  await expect(title).toHaveValue('周末羽毛球双打')
  await link(owner, '空白发布').click()
  await button(owner, '放弃修改').click()
  await expect(title).toHaveValue('')
})

test('草稿箱从顶部展开，最近保存优先，切换时保护当前编辑', async ({ app }) => {
  const page = await app.page(1, true)
  await page.setViewportSize({ width: 393, height: 852 })
  await page.goto('/publish')
  await button(page, '草稿箱').click()
  await expect(dialog(page).getByText(/暂无草稿/)).toBeVisible()
  await button(page, '关闭').click()
  const title = page.locator('#field-title input')
  for (const name of ['第一份自习招募', '第二份自习招募']) {
    await page.goto('/publish?category=STUDY')
    await title.fill(name)
    await page.getByLabel('活动说明').fill('准备期末考试，一起去图书馆学习。')
    await button(page, '保存草稿').click()
    await expect(page.getByText('已保存', { exact: true })).toBeVisible()
  }
  await page.goto('/publish?category=COMPETITION')
  await expect(button(page, '更多发布工具')).toHaveCount(0)
  await expect(button(page, '竞赛')).toHaveAttribute('aria-pressed', 'true')
  await checkView(page, 'draft-home')
  await button(page, '草稿箱').click()
  const items = page.locator('.draft-list button')
  await expect(items).toHaveCount(2)
  await expect(items.first()).toContainText('第二份')
  await checkView(page, 'draft-picker')
  await items.last().click()
  await expect(title).toHaveValue('第一份自习招募')
  await title.fill('修改后的第一份')
  await button(page, '草稿箱').click()
  await items.first().click()
  await button(page, '继续编辑').click()
  await expect(title).toHaveValue('修改后的第一份')
  await button(page, '草稿箱').click()
  await items.first().click()
  await button(page, '保存并离开').click()
  await expect(title).toHaveValue('第二份自习招募')
  await button(page, '草稿箱').click()
  await expect(items.first()).toContainText('修改后的第一份')
})

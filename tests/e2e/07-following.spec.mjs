import { test, expect, button, dialog, link, password, checkView } from './fixture.mjs'

const name = '校园羽毛球训练'
const scope = '/?scope=school&category=SPORT&q=' + encodeURIComponent('羽毛球')
const count = async (app, type, user = 102) =>
  Number(
    (await app.row('select count(*) from notifications where user_id=$1 and type=$2', [user, type])).count,
  )

async function add(page, title) {
  await button(page, '订阅此类招募').click()
  await dialog(page).getByLabel('订阅名称').fill(title)
  await button(page, '保存订阅').click()
  await expect(page.getByRole('heading', { name: title })).toBeVisible()
}

test('07 空结果订阅与去重，跨设备收藏，候补释放后才提醒', async ({ app }) => {
  const phone = await app.page(2, true)
  await phone.goto(scope)
  await expect(phone.getByText(/没有找到.*羽毛球/)).toBeVisible()
  await checkView(phone, '07-subscribe')
  await add(phone, '本校羽毛球')
  await expect
    .poll(async () => (await app.api('reviewer1', '/stats/weekly')).empty)
    .toMatchObject({ sample: 1, success: 1 })
  await phone.goto('/?category=SPORT')
  await add(phone, '所有运动')
  const existing = await app.api(2, '/me/subscriptions', {
    name: '同样条件',
    category: 'SPORT',
    q: ' 羽毛球 ',
    school_id: '3001',
  })
  expect(existing.existing).toBe(true)
  await app.api(5, '/me/subscriptions', { name: '运动', category: 'SPORT' })
  const team = await app.publish({ title: name, join_mode: 'DIRECT' })
  const path = '/recruitments/' + team.id
  expect(await count(app, 'SUBSCRIPTION_MATCH')).toBe(1)
  expect(await count(app, 'SUBSCRIPTION_MATCH', 105)).toBe(0)
  expect(await app.rows('select * from subscription_matches where user_id=102')).toHaveLength(2)
  await phone.goto('/messages')
  await expect(phone.getByText('发现符合订阅的新招募')).toBeVisible()
  await button(phone, '查看招募').click()
  await button(phone, '收藏').click()
  await expect(button(phone, '收藏')).toHaveAttribute('aria-pressed', 'true')
  const desktop = await app.page(2)
  await desktop.goto('/me/favorites')
  await expect(desktop.getByRole('heading', { name })).toBeVisible()
  await expect(desktop.getByLabel('重新开放')).toBeChecked()
  await checkView(desktop, '07-favorites')
  await app.api(3, path + '/join', { version: 1 })
  await app.api(4, path + '/waitlist', { version: 1 })
  await app.api(3, path + '/leave', {})
  expect(await count(app, 'FAVORITE_OPEN')).toBe(0)
  const w = (await app.api(4, '/me/waitlist'))[0]
  await app.api(4, '/waitlist/' + w.id + '/withdraw', { action_id: w.action_id, version: w.version })
  expect(await count(app, 'FAVORITE_OPEN')).toBe(1)
  await desktop.reload()
  await link(desktop, '查看招募').click()
  await button(desktop, '直接加入').click()
  await button(desktop, '确认加入').click()
  await expect(link(desktop, '成员名单')).toBeVisible()
  await desktop.goto('/me/favorites')
  await button(desktop, '取消收藏').click()
  await expect(desktop.getByText('还没有收藏')).toBeVisible()
  await desktop.goto('/me/subscriptions')
  for (let i = 2; i > 0; i--) {
    await expect(button(desktop, '删除订阅')).toHaveCount(i)
    await button(desktop, '删除订阅').first().click()
    await expect(dialog(desktop).getByText(/本校羽毛球|所有运动/)).toBeVisible()
    await button(desktop, '确认删除').click()
  }
  await expect(desktop.getByText('暂无订阅')).toBeVisible()
  await app.publish({ title: '羽毛球再出发' })
  expect(await count(app, 'SUBSCRIPTION_MATCH')).toBe(1)
  expect((await app.api('reviewer1', '/stats/weekly')).matches).toMatchObject({ sample: 1, success: 1 })
  expect(await app.api(2, '/me/favorites')).toHaveLength(0)
})

test('07 游客收藏登录回原筛选、重复收藏、权限变更后可移除', async ({ app }) => {
  const team = await app.publish({ title: name, visibility: 'PUBLIC' })
  const page = await app.page(null, true)
  await page.goto('/?q=' + encodeURIComponent('羽毛球'))
  await button(page, '收藏 ' + name).click()
  await page.getByPlaceholder('用户名或邮箱').fill('student2')
  await page.locator('[autocomplete=current-password]').fill(password)
  await page
    .locator('form')
    .filter({ has: page.getByPlaceholder('用户名或邮箱') })
    .locator('button.primary')
    .click()
  await expect(dialog(page).getByText(name)).toBeVisible()
  expect(await app.api(2, '/me/favorites')).toHaveLength(0)
  await button(page, '确认收藏').click()
  await expect(button(page, '收藏 ' + name)).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByLabel('搜索活动、角色或技能')).toHaveValue('羽毛球')
  await button(page, '收藏 ' + name).click()
  await expect(button(page, '收藏 ' + name)).toHaveAttribute('aria-pressed', 'false')
  expect(new URL(page.url()).pathname).toBe('/')
  const key = '/me/favorites/' + team.id
  await Promise.all([app.api(7, key, {}, 'PUT'), app.api(7, key, {}, 'PUT')])
  expect(await app.api(7, '/me/favorites?open=1')).toHaveLength(1)
  const hidden = await app.publish({ title: '校内限定羽毛球' })
  await app.api(7, '/me/favorites/' + hidden.id, {}, 'PUT', 404)
  await app.api(2, '/me/favorites/' + hidden.id, {}, 'PUT')
  await app.rows('update identities set revoked_at=now() where user_id=102')
  await page.goto('/me/favorites')
  await expect(page.getByText('招募已不可见')).toBeVisible()
  await expect(page.getByText(hidden.title)).toHaveCount(0)
  await button(page, '取消收藏').click()
  await expect(page.getByText('还没有收藏')).toBeVisible()
})

test('07 暂停不补发、条件失效与最后一席和截止去重', async ({ app }) => {
  const page = await app.page(2)
  await app.publish({ title: name })
  await page.goto(scope)
  await add(page, '运动订阅')
  expect(await count(app, 'SUBSCRIPTION_MATCH')).toBe(0)
  await button(page, '暂停订阅').click()
  await expect(button(page, '恢复订阅')).toBeVisible()
  await page.reload()
  await app.publish({ title: '羽毛球俱乐部' })
  await button(page, '恢复订阅').click()
  await expect(button(page, '暂停订阅')).toBeVisible()
  expect(await count(app, 'SUBSCRIPTION_MATCH')).toBe(0)
  const team = await app.publish({
    title: '体育馆练习赛',
    extra: { sport: '羽毛球' },
    capacity: 3,
    join_mode: 'DIRECT',
  })
  expect(await count(app, 'SUBSCRIPTION_MATCH')).toBe(1)
  const path = '/recruitments/' + team.id
  await app.api(2, '/me/favorites/' + team.id, {}, 'PUT')
  await app.api(3, path + '/join', { version: 1 })
  expect(await count(app, 'FAVORITE_LOW')).toBe(1)
  await app.api(4, path + '/join', { version: 1 })
  await app.api(4, path + '/leave', {})
  expect(await count(app, 'FAVORITE_OPEN')).toBe(0)
  await app.rows(
    "update recruitments set deadline=now()+interval '24 hours'-interval '30 seconds' where id=$1",
    [team.id],
  )
  await app.rows(
    "update favorites f set due_at=r.deadline-interval '24 hours' from recruitments r where r.id=f.recruitment_id",
  )
  await app.jobs()
  await app.jobs()
  expect(await count(app, 'FAVORITE_DEADLINE')).toBe(1)
  await app.rows('update schools set enabled=false where id=3001')
  await page.reload()
  await expect(page.getByText('条件需更新')).toBeVisible()
  await app.publish({ title: '羽毛球后续训练' })
  expect(await count(app, 'SUBSCRIPTION_MATCH')).toBe(1)
})

test('07 发送前再核对重叠订阅、取消收藏与成员身份', async ({ app }) => {
  const prefs = await app.api(2, '/me/notification-preferences')
  await app.api(2, '/me/notification-preferences', { ...prefs, subscriptions: true, favorites: true }, 'PUT')
  const sport = await app.api(2, '/me/subscriptions', { name: '球赛', category: 'SPORT' })
  const other = await app.api(2, '/me/subscriptions', { name: '训练', q: '训练' })
  const first = await app.publish({ title: name })
  await app.api(2, '/me/subscriptions/' + sport.id, { version: sport.version }, 'DELETE')
  await app.jobs()
  expect((await app.mail()).notices.filter((m) => m.subject.includes('订阅'))).toHaveLength(1)
  const next = await app.publish({ title: '夜间羽毛球训练', join_mode: 'DIRECT', capacity: 3 })
  const key = '/me/favorites/' + next.id
  await app.api(2, key, {}, 'PUT')
  await app.api(3, '/recruitments/' + next.id + '/join', { version: 1 })
  await app.api(2, key, {}, 'DELETE')
  await app.api(2, '/recruitments/' + next.id + '/join', { version: 1 })
  await app.jobs()
  expect(
    (await app.mail()).notices.filter((m) => m.subject.includes('订阅') || m.subject.includes('收藏')),
  ).toHaveLength(1)
  const page = await app.page(2)
  await page.goto('/me/subscriptions?focus=' + other.id)
  await button(page, '修改条件').click()
  await dialog(page).getByLabel('关键词').fill('足球')
  await button(page, '保存订阅').click()
  await expect(page.getByText('订阅已更新')).toBeVisible()
  await link(page, '打开发现页').click()
  await expect(page.getByLabel('搜索活动、角色或技能')).toHaveValue('足球')
  expect(first.id).not.toBe(next.id)
})

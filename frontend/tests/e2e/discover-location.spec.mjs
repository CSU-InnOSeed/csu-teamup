import { test, expect, button, link } from './fixture.mjs'

async function discovery(app, user, allowed = true) {
  await app.rows("update cities set name='长沙' where id=2001")
  const page = await app.page(user, true)
  await page.context().setGeolocation({ longitude: 112.9388, latitude: 28.2282 })
  await page.context().grantPermissions(allowed ? ['geolocation'] : [])
  const feeds = []
  page.on('request', (request) => {
    const url = new URL(request.url())
    if (url.pathname === '/api/v1/recruitments') feeds.push(Object.fromEntries(url.searchParams))
  })
  return { page, feeds }
}

test('未认证时按设备所在城市筛选，旧链接、搜索和分类不会覆盖定位', async ({ app }) => {
  const { page, feeds } = await discovery(app, 7)
  const nearby = await app.publish({ title: '球场约球', visibility: 'PUBLIC' })
  const distant = await app.publish({ title: '异地约球', visibility: 'PUBLIC' }, 6)
  await page.goto('/?scope=city&city_id=2002&q=球')
  await expect(page.locator('.school-picker')).toHaveText('长沙')
  await expect(link(page, nearby.title)).toBeVisible()
  await expect(link(page, distant.title)).toHaveCount(0)
  await button(page, '运动').click()
  await expect.poll(() => feeds).toEqual([
    { scope: 'city', city_id: '2001', q: '球' },
    { scope: 'city', city_id: '2001', q: '球', category: 'SPORT' },
  ])
  await page.locator('.school-picker').click()
  await expect(page.locator('dialog .discover-option-list button')).toHaveText(['全国', '本城市（长沙）'])
  await button(page, '全国').click()
  await expect(link(page, distant.title)).toBeVisible()
  expect(feeds.at(-1)).toEqual({ scope: 'all', category: 'SPORT', q: '球' })
  await expect(page).not.toHaveURL(/city_id/)
  await page.locator('.school-picker').click()
  await button(page, '本城市（长沙）').click()
  await expect.poll(() => feeds.at(-1)).toEqual({ scope: 'city', city_id: '2001', category: 'SPORT', q: '球' })
  await expect(link(page, nearby.title)).toBeVisible()
  await expect(link(page, distant.title)).toHaveCount(0)
})

test('已认证时跳过设备定位，直接按认证校区所在城市筛选', async ({ app }) => {
  const { page, feeds } = await discovery(app, 6)
  await page.addInitScript(() => {
    navigator.geolocation.getCurrentPosition = () => { window.locationRequested = true }
  })
  await page.goto('/?scope=city&city_id=2001')
  await expect(page.locator('.school-picker')).toHaveText('南江市')
  await expect(page.locator('.feed-empty')).toBeVisible()
  expect(await page.evaluate(() => window.locationRequested)).toBeUndefined()
  expect(feeds).toEqual([{ scope: 'city', city_id: '2002' }])
  await page.goto('/?scope=school&school_id=3003&campus_id=4003')
  await expect(page.getByText('本校区暂时没有招募')).toBeVisible()
  await page.locator('.school-picker').click()
  await button(page, '全国').click()
  await expect(page).toHaveURL(/\?scope=all$/)
  await expect.poll(() => feeds.at(-1)).toEqual({ scope: 'all' })
  await page.locator('.school-picker').click()
  await button(page, '校区所在城市（南江市）').click()
  await expect.poll(() => feeds.at(-1)).toEqual({ scope: 'city', city_id: '2002' })
  expect(await page.evaluate(() => window.locationRequested)).toBeUndefined()
})

test('已认证用户可切换四个范围，本校涵盖异地校区，本校区只匹配认证校区', async ({ app }) => {
  const { page, feeds } = await discovery(app, 2)
  await app.rows("insert into campuses (id, school_id, city_id, name, enabled) values (4004, 3001, 2002, '异地校区', true)")
  await app.rows('update identities set campus_id=4004, city_id=2002 where user_id=103')
  const local = await app.publish({ title: '本部约球' })
  const remote = await app.publish({ title: '异地校区约球' }, 3)
  const neighbor = await app.publish({ title: '同城高校约球', visibility: 'PUBLIC' }, 5)
  await page.goto('/?category=SPORT')
  await expect(link(page, local.title)).toBeVisible()
  await expect(link(page, neighbor.title)).toBeVisible()
  await expect(link(page, remote.title)).toHaveCount(0)
  await page.locator('.school-picker').click()
  await expect(page.locator('dialog .discover-option-list button')).toHaveText([
    '全国', '校区所在城市（长沙）', '本校（麓山大学）', '本校区（本部）',
  ])
  await button(page, '本校（麓山大学）').click()
  await expect(page.locator('.school-picker')).toHaveText('麓山大学')
  await expect(link(page, remote.title)).toBeVisible()
  await expect(link(page, local.title)).toBeVisible()
  await expect(link(page, neighbor.title)).toHaveCount(0)
  const school = { scope: 'school', school_id: '3001', category: 'SPORT' }
  expect(feeds.at(-1)).toEqual(school)
  await page.locator('.school-picker').click()
  await button(page, '本校区（本部）').click()
  await expect(page.locator('.school-picker')).toHaveText('本部')
  await expect.poll(() => feeds.at(-1)).toEqual({ ...school, campus_id: '4001' })
  await page.reload()
  await expect(link(page, local.title)).toBeVisible()
  await expect(link(page, remote.title)).toHaveCount(0)
  expect(feeds.at(-1)).toEqual({ ...school, campus_id: '4001' })
  await button(page, '订阅此类招募').click()
  await expect(page.getByLabel('地区范围')).toHaveValue('school')
  await expect(page.getByRole('combobox', { name: '校区', exact: true })).toHaveValue('4001')
})

test('游客手动选择全国后，切换分类、搜索和刷新均保留全国且不再定位', async ({ app }) => {
  const { page, feeds } = await discovery(app, null)
  await page.goto('/')
  await expect(page.locator('.school-picker')).toHaveText('长沙')
  await page.locator('.school-picker').click()
  await button(page, '全国').click()
  await button(page, '运动').click()
  await page.getByRole('searchbox').fill('球')
  await page.getByRole('searchbox').press('Enter')
  const expected = { scope: 'all', category: 'SPORT', q: '球' }
  await expect.poll(() => feeds.at(-1)).toEqual(expected)
  await page.addInitScript(() => {
    navigator.geolocation.getCurrentPosition = () => { window.locationRequested = true }
  })
  await page.reload()
  await expect(page.locator('.feed-empty')).toBeVisible()
  await expect(page.locator('.school-picker')).toHaveText('全国')
  expect(feeds.at(-1)).toEqual(expected)
  expect(await page.evaluate(() => window.locationRequested)).toBeUndefined()
})

test('游客拒绝定位时浏览全国公开招募，重新授权后切换为所在城市', async ({ app }) => {
  const { page, feeds } = await discovery(app, null, false)
  await page.goto('/?scope=school&school_id=3001')
  await expect(page.locator('.school-picker')).toHaveText('全国')
  await expect(page.locator('.feed-empty')).toBeVisible()
  expect(feeds).toEqual([{ scope: 'all' }])
  await page.locator('.school-picker').click()
  await expect(page.locator('dialog .discover-option-list button')).toHaveText(['全国', '本城市（未定位）'])
  await expect(button(page, '全国')).toHaveAttribute('aria-pressed', 'true')
  await button(page, '本城市（未定位）').click()
  await expect(page.locator('.school-picker')).toHaveText('全国')
  await page.context().grantPermissions(['geolocation'])
  await expect(page.locator('.school-picker')).toHaveText('长沙')
  await expect.poll(() => feeds.at(-1)).toEqual({ scope: 'city', city_id: '2001' })
})

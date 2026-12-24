import { test, expect, checkView, button } from './fixture.mjs'

async function expectAboveNav(page, target) {
  await page.evaluate(() => document.fonts.ready.then(() => true))
  const bottom = await target.evaluate((el) => el.getBoundingClientRect().bottom)
  const navTop = await page.locator('.bottom-nav').evaluate((el) => el.getBoundingClientRect().top)
  expect(bottom).toBeLessThanOrEqual(navTop)
}

test('手机发现页的公开招募引导在底栏上方完整显示', async ({ app }) => {
  const page = await app.page(null, true)
  await page.setViewportSize({ width: 393, height: 760 })
  await page.goto('/')
  await expect(button(page, '了解认证')).toBeVisible()
  await expect(button(page, '继续浏览公开招募')).toHaveCount(0)
  await checkView(page, 'public-empty')
  await expectAboveNav(page, button(page, '订阅此类招募'))
  await page.setViewportSize({ width: 320, height: 640 })
  await checkView(page, 'public-small')
  await expectAboveNav(page, button(page, '订阅此类招募'))
})

test('招募卡片的中文、数字和英文混排适配不同宽度', async ({ app }) => {
  await app.publish(
    {
      category: 'STUDY',
      title: '图书馆自习搭子，一起备考六级',
      time_note: '工作日晚七点到九点，时间可调整',
      location: '图书馆三楼',
      extra: { subject: '英语六级' },
    },
    4,
  )
  await app.publish(
    {
      category: 'COMPETITION',
      title: '数学建模校赛，找一位编程队友',
      time_note: '工作日晚上和周末下午都可以',
      location: '图书馆研讨室',
      extra: { name: '数学建模', role: '编程手', skills: 'Python · 数据分析' },
      capacity: 3,
      external_count: 1,
    },
    3,
  )
  await app.publish(
    {
      title: '周末羽毛球双打，还差两位',
      time_note: '周六下午两点左右，具体时间群里定',
      location: '南校体育馆',
      capacity: 4,
      external_count: 1,
      extra: { level: '新手友好' },
    },
    1,
  )
  const page = await app.page(2, true)
  await page.setViewportSize({ width: 393, height: 852 })
  await page.goto('/')
  await expect(page.locator('.team-card')).toHaveCount(3)
  const families = await page.evaluate(async () => {
    await document.fonts.ready
    return Array.from(document.fonts)
      .filter((font) => font.status === 'loaded')
      .map((font) => font.family.replace(/["']/g, ''))
  })
  expect(families).toEqual(expect.arrayContaining(['Inter Variable', 'Noto Sans SC Variable']))
  await checkView(page, 'discover')
  await expectAboveNav(page, page.locator('.team-card').last())
  for (const width of [320, 736]) {
    await page.setViewportSize({ width, height: width === 320 ? 640 : 901 })
    const stars = page.locator('.team-top .favorite-toggle')
    await expect(stars).toHaveCount(3)
    const aligned = await stars.evaluateAll((buttons) =>
      buttons.every((button) => {
        const star = button.getBoundingClientRect()
        const status = button.parentElement.querySelector('strong').getBoundingClientRect()
        return star.top <= status.top && star.bottom >= status.bottom
      }),
    )
    expect(aligned, '收藏与名额应在同一行').toBe(true)
    await checkView(page, 'discover-' + width)
  }
  await page.setViewportSize({ width: 393, height: 852 })
  await page.goto('/publish?category=COMPETITION')
  await expect(button(page, '队伍招人')).toBeVisible()
  await checkView(page, 'publish')
  await page.goto('/messages')
  await expect(button(page, '收到的邀请')).toBeVisible()
  await expect(page.getByText('暂无消息')).toBeVisible()
  await checkView(page, 'messages')
})

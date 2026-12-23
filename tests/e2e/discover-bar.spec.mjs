import { test, expect, button, dialog, checkView, link } from './fixture.mjs'

test('地区保持原位，排序、日期、快捷选项与分组面板同步', async ({ app }) => {
  const page = await app.page(1, true)
  await page.setViewportSize({ width: 393, height: 852 })
  await page.goto('/')
  await expect(button(page, '运动')).toBeVisible()
  await expect(page.getByText('最新招募')).toHaveCount(0)
  await expect(button(page, '刷新')).toHaveCount(0)
  await expect(page.locator('.discover-query .school-picker')).toBeVisible()
  await expect(page.locator('.quick-filters button')).toHaveText(['智能排序', '时间'])
  await checkView(page, 'new-home')
  await button(page, '智能排序').click()
  await button(dialog(page), '最近开始').click()
  await expect(page).toHaveURL(/sort=start/)
  await button(page, '时间').click()
  await checkView(page, 'new-time')
  await button(dialog(page), '明天').click()
  await expect(page).toHaveURL(/time=tomorrow/)
  await button(page, '筛选 (2)').click()
  await expect(button(dialog(page), '明天')).toHaveAttribute('aria-pressed', 'true')
  await button(dialog(page), '免费').click()
  await button(dialog(page), '直接加入').click()
  await checkView(page, 'new-filter')
  await button(dialog(page), '完成（4）').click()
  await expect(page).toHaveURL(/join_mode=DIRECT/)
  await expect(page).toHaveURL(/fee_type=FREE/)
  await button(page, '筛选 (4)').click()
  await button(dialog(page), '重置').click()
  await page.keyboard.press('Escape')
  await expect(button(page, '筛选 (4)')).toBeVisible()
  await button(page, '筛选 (4)').click()
  await button(dialog(page), '晚上 18:00 起').click()
  await button(dialog(page), '时间待定').click()
  await expect(button(dialog(page), '晚上 18:00 起')).toBeDisabled()
  await button(dialog(page), '重置').click()
  await button(dialog(page), '完成').click()
  await expect(button(page, '时间')).toBeVisible()
  await button(page, '竞赛').click()
  await expect(button(page, '找队伍')).toHaveAttribute('aria-pressed', 'true')
  await button(page, '求组队').click()
  await expect(page).toHaveURL(/seeking=true/)
  await button(page, '学习').click()
  await expect(button(page, '智能排序')).toBeVisible()
  await page.setViewportSize({ width: 320, height: 640 })
  await button(page, '筛选').click()
  await checkView(page, 'new-small')
  await button(dialog(page), '完成').click()
})

test('顶部下拉刷新保持当前分类，横向手势不触发刷新', async ({ app }) => {
  const page = await app.page(2, true)
  await page.goto('/?category=SPORT')
  await expect(page.locator('.feed-empty')).toBeVisible()
  // The initial guest feed can render before the authenticated school feed replaces it.
  await expect(link(page.locator('.feed-empty'), '发起招募')).toBeVisible()
  const team = await app.publish()
  const pull = async (dx, dy) =>
    page.locator('.discover-feed').evaluate(
      (target, [x, y]) => {
        const send = (type, a, b) => {
          const point = new Touch({ target, identifier: 1, clientX: a, clientY: b })
          target.dispatchEvent(
            new TouchEvent(type, {
              touches: type === 'touchend' ? [] : [point],
              bubbles: true,
              cancelable: true,
            }),
          )
        }
        send('touchstart', 80, 300)
        send('touchmove', 80 + x, 300 + y)
        send('touchend', 80 + x, 300 + y)
      },
      [dx, dy],
    )
  await pull(125, 15)
  await expect(page.locator('.feed-empty')).toBeVisible()
  await pull(0, 125)
  await expect(link(page, team.title)).toBeVisible()
  await expect(page).toHaveURL(/category=SPORT/)
  await checkView(page, 'new-results')
})

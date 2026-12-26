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

test('竞赛快捷筛选单行横滑，筛选按钮固定，选定时间自动露出', async ({ app }) => {
  const page = await app.page(2, true)
  const day = new Date(Date.now() + 8 * 86400000).toISOString().slice(0, 10)
  await page.goto('/?category=COMPETITION&time=' + day + '&start_after=14%3A00')
  const row = page.locator('.discover-bar .quick-filters')
  const filter = button(page, '筛选 (2)')
  const left = button(page, '向左查看快捷筛选')
  const right = button(page, '向右查看快捷筛选')
  await expect(left).toBeVisible()
  await expect(page.locator('.feed-empty')).toBeVisible()
  const visibleTime = () => row.evaluate(el => {
    const rect = el.lastElementChild.getBoundingClientRect()
    return rect.right <= el.getBoundingClientRect().right + 1 && rect.left >= el.getBoundingClientRect().left
  })
  const unobstructedSort = () => button(row, '智能排序').evaluate(el => {
    const { left, right, top, height } = el.getBoundingClientRect()
    return [left + 1, right - 1].every(x => el.contains(document.elementFromPoint(x, top + height / 2)))
  })
  await expect.poll(visibleTime).toBe(true)
  await expect.poll(unobstructedSort).toBe(true)
  const initial = await filter.boundingBox()
  await checkView(page, 'competition-time')
  await left.tap()
  await expect(right).toBeVisible()
  await expect.poll(() => row.evaluate(el => el.scrollLeft)).toBe(0)
  await expect.poll(unobstructedSort).toBe(true)
  await checkView(page, 'competition-options')
  const client = await page.context().newCDPSession(page)
  const { x, y, width, height } = await row.boundingBox()
  const swipe = async (from, to) => {
    // 触摸结束时可能已经到达边缘，但惯性滚动仍会干扰下一次滑动或缩放后的点击。
    const settled = row.evaluate(el => new Promise(resolve => {
      el.addEventListener('scrollend', () => resolve(), { once: true })
    }))
    for (let i = 0; i <= 10; i++) {
      await client.send('Input.dispatchTouchEvent', {
        type: i ? 'touchMove' : 'touchStart',
        touchPoints: [{ x: x + from + (to - from) * i / 10, y: y + height / 2, id: 1 }],
      })
    }
    await client.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
    await settled
  }
  await swipe(width - 40, 40)
  await expect.poll(visibleTime).toBe(true)
  await expect(left).toBeVisible()
  await swipe(40, width - 40)
  await expect.poll(() => row.evaluate(el => el.scrollLeft)).toBe(0)
  expect(await filter.boundingBox()).toEqual(initial)
  await page.setViewportSize({ width: 320, height: 640 })
  await right.tap()
  await expect.poll(visibleTime).toBe(true)
  await expect.poll(unobstructedSort).toBe(true)
  await checkView(page, 'competition-narrow')
  await filter.tap()
  await button(dialog(page), '重置').tap()
  await button(dialog(page), '完成').tap()
  await expect(button(page, '筛选')).toBeFocused()
  await expect(right).toBeVisible()
  await expect(page.locator('.feed-empty')).toBeVisible()
  await checkView(page, 'competition-default')
  await button(row, '智能排序').focus()
  await page.keyboard.press('Tab')
  await expect(button(row, '时间')).toBeFocused()
  await expect.poll(visibleTime).toBe(true)
  await page.keyboard.press('Enter')
  await expect(dialog(page)).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(button(row, '时间')).toBeFocused()
  await page.setViewportSize({ width: 1366, height: 768 })
  await expect(right).toBeHidden()
  await expect(left).toBeHidden()
})

test('桌面默认六组筛选同屏可见，手机保持单列', async ({ app }) => {
  const page = await app.page(2)
  await page.setViewportSize({ width: 1366, height: 768 })
  await page.goto('/')
  await expect(page.locator('.feed-empty')).toBeVisible()
  await button(page, '筛选').click()
  const body = dialog(page).locator('.discover-filter-body')
  const columns = body.locator('.discover-filter-columns > div')
  await expect(body.locator('legend')).toHaveCount(6)
  await expect.poll(() => body.evaluate(el => el.scrollHeight - el.clientHeight)).toBeLessThanOrEqual(1)
  const positions = () => columns.evaluateAll(els => els.map(el => Math.round(el.getBoundingClientRect().left)))
  expect(new Set(await positions()).size).toBe(2)
  await checkView(page, 'desktop-filters')
  await button(dialog(page), '指定日期').click()
  await checkView(page, 'desktop-date')
  await page.setViewportSize({ width: 900, height: 720 })
  await checkView(page, 'desktop-narrow')
  await page.setViewportSize({ width: 390, height: 844 })
  expect(new Set(await positions()).size).toBe(1)
  await expect(button(dialog(page), '完成（1）')).toBeInViewport()
})

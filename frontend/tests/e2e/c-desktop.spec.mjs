import { test, expect, button, checkView } from './fixture.mjs'

const day = (n) => new Date(Date.now() + n * 86400000).toISOString().slice(0, 10)
const slot = (time, title) => ({
  title, time_type: 'FIXED',
  start_at: day(10) + 'T' + time + ':00+08:00',
  end_at: day(10) + 'T17:00:00+08:00',
})
const sizes = [[1440, 900], [1280, 720], [390, 844]]

test('C1 跨日场次只按开始日匹配，等价的下限不重复订阅', async ({ app }) => {
  const time = day(10)
  const late = await app.publish({
    ...slot('23:59', '夜间观星活动'),
    end_at: day(11) + 'T01:00:00+08:00',
  })
  await app.publish({
    ...slot('00:00', '次日观星活动'),
    start_at: day(11) + 'T00:00:00+08:00',
    end_at: day(11) + 'T01:30:00+08:00',
  })
  const result = await app.api(2, '/recruitments?time=' + time + '&start_after=23:59')
  expect(result.items.map(item => item.id)).toEqual([late.id])
  const save = (fields) => app.api(2, '/me/subscriptions', { time, name: '观星', ...fields })
  for (const [fields, clock] of [[{}, '00:00'], [{ evening: true }, '18:00']]) {
    const original = await save(fields)
    expect(await save({ start_after: clock })).toMatchObject({ existing: true, id: original.id })
  }
  expect(await app.api(2, '/me/subscriptions')).toHaveLength(2)
})

test('C1 指定分钟贯穿搜索、订阅匹配、提醒与非法输入', async ({ app }) => {
  await app.publish(slot('15:07', '下午球场第一组'))
  const p = await app.page(2)
  await p.setViewportSize({ width: 1440, height: 900 })
  await p.goto('/')
  await button(p, '时间').click()
  await button(p, '指定日期').click()
  await button(p, '打开日历').click()
  await expect(p.locator('dialog.publish-calendar')).toBeVisible()
  await p.keyboard.press('Escape')
  await expect(button(p, '打开日历')).toBeFocused()
  await p.locator('.start-fields input[type=date]').fill(day(10))
  await p.locator('.start-fields input[type=time]').fill('15:07')
  await checkView(p, 'C1-time')
  await button(p, '确定').click()
  await expect(p).toHaveURL(/start_after=15%3A07/)
  await p.reload()
  await expect(p.locator('.team-card')).toHaveCount(1)
  await expect(p.locator('.quick-filters')).toContainText('15:07 起')
  await button(p, '订阅此类招募').click()
  await expect(p.locator('dialog input[type=time]')).toHaveValue('15:07')
  await button(p, '保存订阅').click()
  await expect(p.getByText('订阅已保存，只提醒未来发布的招募')).toBeVisible()
  const [sub] = await app.api(2, '/me/subscriptions')
  expect(sub).toMatchObject({ city_id: '2001', time: day(10), start_after: '15:07' })
  await app.publish(slot('15:06', '下午球场第二组'))
  const match = await app.publish(slot('15:07', '下午球场第三组'))
  expect(await app.rows('SELECT recruitment_id::text AS id FROM subscription_matches WHERE user_id=102'))
    .toEqual([{ id: match.id }])
  expect(await app.rows("SELECT id FROM notifications WHERE user_id=102 AND type='SUBSCRIPTION_MATCH'")).toHaveLength(1)
  const path = '/recruitments?time=' + day(10) + '&start_after='
  expect((await app.api(2, path + '15:07')).items).toHaveLength(2)
  expect((await app.api(2, path + '15:08')).items).toHaveLength(0)
  const resume = { time: day(10), start_after: '15:07' }
  await app.api(2, '/me/discovery-resume', resume, 'PUT')
  expect(await app.api(2, '/me/discovery-resume')).toMatchObject(resume)
  await app.api(2, '/me/subscriptions', { name: '相同时间', city_id: sub.city_id, ...resume }).then(result => {
    expect(result).toMatchObject({ existing: true, id: sub.id })
  })
  for (const clock of ['24:00', '15:60', '15:07&evening=true'])
    await app.api(2, path + clock, undefined, 'GET', 422)
  await app.api(2, '/me/subscriptions', { name: '非法', start_after: '15:07' }, 'POST', 422)
  await button(p, '修改条件').click()
  await p.locator('dialog input[type=time]').fill('16:30')
  await button(p, '保存订阅').click()
  await expect(p.getByText('订阅已更新')).toBeVisible()
  expect((await app.api(2, '/me/subscriptions'))[0].start_after).toBe('16:30')
  await p.goto('/?time=' + day(10) + '&start_after=15:08')
  await button(p, '筛选 (2)').click()
  await button(p, '晚上 18:00 起').click()
  await expect(p.locator('.start-fields input[type=time]')).toHaveValue('')
  await p.locator('.start-fields input[type=time]').fill('15:08')
  await expect(button(p, '晚上 18:00 起')).toHaveAttribute('aria-pressed', 'false')
  await button(p, '选择时刻').click()
  await expect(p.locator('dialog.publish-calendar')).toBeVisible()
  await checkView(p, 'C1-wheel')
  await p.keyboard.press('Escape')
  await expect(button(p, '选择时刻')).toBeFocused()
  await button(p, '完成（2）').click()
  await button(p, '清除时刻，查看当天活动').click()
  await expect(p.locator('.team-card')).toHaveCount(3)
  await p.goto('/?time=' + day(-2) + '&start_after=15:07')
  await expect(p.getByText(/指定日期已过/)).toBeVisible()
  await button(p, '移除这项条件').click()
  await expect(p).not.toHaveURL(/start_after|time=/)
  await p.goto('/?start_after=15:07')
  await expect(p.getByText(/最早开始时间无效/)).toBeVisible()
})

test('C4 四种绑定状态、长邮箱、手机号脱敏及操作入口', async ({ app }) => {
  const p = await app.page(2)
  const me = await app.api(2, '/me')
  let account
  await p.route('**/api/v1/me', route => route.fulfill({ json: { ...me, account } }))
  for (const email of ['', 'student'.repeat(8) + '@example.test']) {
    for (const phone of ['', '+8613800001234']) {
      account = { ...me.account, email, phone }
      await p.goto('/me/settings')
      const rows = p.locator('.binding-row')
      await expect(rows).toHaveCount(2)
      await expect(rows.nth(0)).toContainText(email || '未绑定')
      await expect(rows.nth(1)).toContainText(phone ? '138****1234' : '未绑定')
      for (const [width, height] of [sizes[1], sizes[2]]) {
        await p.setViewportSize({ width, height })
        await checkView(p, 'C4-' + Number(!!email) + Number(!!phone) + '-' + width)
      }
      for (const action of [email ? '更换邮箱' : '绑定邮箱', phone ? '更换手机号' : '绑定手机号']) {
        await button(p, action).click()
        const modal = p.getByRole('dialog', { name: action })
        await expect(modal).toBeVisible()
        await button(modal, '关闭').click()
        await expect(modal).toHaveCount(0)
      }
    }
  }
})

test('C2–C4 日程、名片和绑定区在三种视口下可操作', async ({ app }) => {
  const p = await app.page(2, true, 'America/Los_Angeles')
  await p.goto('/me/calendar?date=' + day(10))
  await button(p, '打开日历').click()
  const calendar = p.locator('dialog.publish-calendar')
  await expect(calendar.locator('.month-days')).toBeVisible()
  await expect(calendar.getByText('分钟')).toHaveCount(0)
  await calendar.locator('button.primary').click()
  await expect(p.getByLabel('选择日期')).toHaveValue(day(10))
  await p.goto('/me/verification')
  await button(p, '提交续期认证').click()
  const expiry = p.getByLabel('证件到期日期（选填）', { exact: true })
  await button(p, '打开日历').click()
  await expect(calendar.locator('.time-wheels')).toHaveCount(0)
  await calendar.locator('button.primary').click()
  await expect(expiry).toHaveValue(/^\d{4}-\d{2}-\d{2}$/)
  await button(p, '打开日历').click()
  await button(calendar, '清空').click()
  await expect(expiry).toHaveValue('')
  await p.goto('/me/card')
  await button(p, '竞赛').click()
  await button(p, '游戏').click()
  await button(p, '竞赛').click()
  await expect(button(p, '游戏')).toHaveAttribute('aria-pressed', 'true')
  await p.getByLabel('希望担任的角色').fill('队长')
  await button(p, '保存草稿').click()
  await expect(p.getByText(/草稿已保存/)).toBeVisible()
  await p.reload()
  await expect(button(p, '游戏')).toHaveAttribute('aria-pressed', 'true')
  for (const [width, height] of sizes) {
    await p.setViewportSize({ width, height })
    const card = p.locator('.card-intentions')
    await checkView(p, 'C3-' + width, card)
    const gaps = await card.evaluate(el => {
      const rows = [el.querySelector('.quick-filters'), el.querySelectorAll('.columns')[1]]
      return rows.map(row => row.nextElementSibling.getBoundingClientRect().top - row.getBoundingClientRect().bottom)
    })
    expect(Math.min(...gaps)).toBeGreaterThanOrEqual(16)
  }
  await p.goto('/me/settings')
  await expect(p.locator('.binding-row')).toHaveCount(2)
  await expect(p.getByRole('heading', { name: '通知偏好' })).toBeVisible()
  for (const [width, height] of sizes) {
    await p.setViewportSize({ width, height })
    await checkView(p, 'C4-' + width)
  }
})

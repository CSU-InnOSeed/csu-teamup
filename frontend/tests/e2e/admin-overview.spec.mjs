import { test, expect, button, checkView } from './fixture.mjs'

test('用户统计按北京时间分日，区分注册记录、现存用户和有效认证', async ({ app, request }) => {
  const url = '/admin/api/v1/stats/users'
  expect((await request.get(url)).status()).toBe(401)
  const stats = () => app.api('reviewer2', '/stats/users')
  await app.api('reviewer2', '/users', undefined, 'GET', 403)
  await app.rows('UPDATE users SET is_test=true')
  const empty = await stats()
  expect(empty).toMatchObject({ total: 0, verified: 0, today: { count: 0, previous: 0 } })
  expect(empty.daily).toHaveLength(30)
  expect(empty.daily.every(day => day.count === 0)).toBe(true)

  const midnight = "date_trunc('day', now(), 'Asia/Shanghai')"
  await app.rows(`UPDATE users SET is_test=(id=107),
    created_at=${midnight} - (CASE id WHEN 101 THEN 0 WHEN 102 THEN 1 WHEN 103 THEN 6
      WHEN 104 THEN 7 WHEN 105 THEN 13 WHEN 106 THEN 29 ELSE 0 END) * interval '24 hours',
    status=CASE id WHEN 104 THEN 'DISABLED' WHEN 105 THEN 'DELETION_PENDING'
      WHEN 106 THEN 'DELETED' ELSE 'ACTIVE' END`)
  await app.rows("UPDATE identities SET valid_until=now()-interval '1 day' WHERE user_id=102")
  await app.rows('UPDATE identities SET revoked_at=now() WHERE user_id=103')
  await app.rows(`INSERT INTO users(id, created_at, status) VALUES
    (108, ${midnight} - interval '720 hours', 'ACTIVE'),
    (109, ${midnight} - interval '1416 hours', 'ACTIVE'),
    (110, ${midnight} - interval '1440 hours', 'ACTIVE'),
    (111, ${midnight} - interval '1 microsecond', 'ACTIVE'),
    (112, now() + interval '1 day', 'ACTIVE')`)
  const r = await stats()
  expect(r).toMatchObject({
    total: 9, verified: 1,
    today: { count: 1, previous: 1 },
    last_7d: { count: 4, previous: 2 },
    last_30d: { count: 7, previous: 2 },
  })
  expect(r.daily[0].count).toBe(1)
  expect(r.daily[28].count).toBe(2)
  expect(r.daily[29]).toEqual({ date: r.as_of.slice(0, 10), count: 1 })
  expect(r.daily.reduce((n, day) => n + day.count, 0)).toBe(r.last_30d.count)
  expect(JSON.stringify(r)).not.toMatch(/example.test|student1|user_id|nickname|phone|email/)
  const current = await app.api('reviewer1', '/users?status=CURRENT')
  expect(current).toHaveLength(r.total)
  expect(current.map(u => u.id).sort()).toEqual(['101', '102', '103', '104', '105', '108', '109', '110', '111'])
})

test('工作概览展示真实账号统计，未结举报入口与列表范围一致', async ({ app }) => {
  await app.rows(`INSERT INTO reports(id, user_id, object_type, object_id, status, created_at) VALUES
    (1,101,'USER',102,'OPEN',now()),(2,101,'USER',103,'IN_REVIEW',now()),
    (3,101,'USER',104,'RESOLVED',now()),(4,101,'USER',105,'DISMISSED',now())`)
  const page = await app.page('reviewer1', false, 'America/Los_Angeles')
  await page.goto('/admin/')
  await expect(page.getByRole('region', { name: '用户概况' })).toContainText('有效认证 6 人')
  await expect(page.getByRole('link', { name: '当前用户总数' })).toHaveAttribute('href', '/admin/users?status=CURRENT')
  await expect(page.getByRole('slider')).toHaveAttribute('aria-valuemax', '7')
  await button(page, '近 30 天').click()
  await expect(page.getByRole('slider')).toHaveAttribute('aria-valuemax', '30')
  await button(page, '查看明细').click()
  await expect(page.getByText('申请制首次响应')).toBeVisible()
  await checkView(page, 'admin-overview')
  await page.getByRole('link', { name: /未结举报.*2/ }).click()
  await expect(page.getByLabel('状态')).toHaveValue('UNRESOLVED')
  await expect(page.locator('tbody tr')).toHaveCount(2)
})

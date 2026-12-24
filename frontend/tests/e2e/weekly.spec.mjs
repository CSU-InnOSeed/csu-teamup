import { test, expect, button, checkView } from './fixture.mjs'

const weekly = (app) => app.api('reviewer1', '/stats/weekly')
test('周报按北京时间汇总，零分母不推测，候补多次邀约只计一个空位', async ({ app }) => {
  const stats = await weekly(app)
  expect(stats.applications.sample).toBe(0)
  expect(stats.recovery.success).toBe(0)
  await app.api('reviewer1', '/stats/weekly?date=2099-01-01', undefined, 'GET', 422)
  const admin = await app.page('reviewer1')
  await admin.goto('/admin')
  await button(admin, '查看周报').click()
  await expect(admin.getByText('无样本').first()).toBeVisible()
  const team = await app.publish({ join_mode: 'DIRECT' })
  const path = '/recruitments/' + team.id
  await app.api(2, path + '/join', { version: 1 })
  for (const u of [3, 4]) await app.api(u, path + '/waitlist', { version: 1 })
  await app.api(2, path + '/leave', {})
  for (const [u, action] of [
    [3, 'withdraw'],
    [4, 'accept'],
  ]) {
    const [w] = await app.api(u, '/me/waitlist')
    await app.api(u, '/waitlist/' + w.id + '/' + action, { version: w.version, action_id: w.action_id })
  }
  const own = await app.publish({ title: '请勿输出私有资料' })
  await app.api(2, '/recruitments/' + own.id + '/applications', { version: 1, message: '只供队长查看的留言' })
  await app.jobs()
  const report = await weekly(app)
  expect(report.direct).toMatchObject({ sample: 1, success: 1 })
  expect(report.direct.median_seconds).toBeGreaterThanOrEqual(0)
  expect(report.approval.sample).toBe(0)
  expect(report.applications.pending).toBe(1)
  expect(report.applications.sample).toBe(0)
  expect(report.deliveries.some((item) => item.kind === 'WAITLIST_JOINED' && item.sent === 1)).toBeTruthy()
  expect(JSON.stringify(report)).not.toMatch(
    /请勿输出|队长查看|example.test|campus-team|student[1234]|user_id|reference_id/,
  )
  await button(admin, '刷新周报').click()
  await expect(admin.getByRole('row').filter({ hasText: '直接型候补补齐' })).toContainText('100.0%')
  await checkView(admin, 'weekly')
  await app.rows('UPDATE users SET is_test=true WHERE id=102')
  expect((await weekly(app)).applications.pending).toBe(0)
})

test('周报只计成功打开的招募，立即跨页时仍能完成一次上报', async ({ app }) => {
  const team = await app.publish()
  const page = await app.page(2, true)
  const path = '/recruitments/' + team.id
  const viewed = () => app.rows("SELECT reference FROM events WHERE type='recruitment_view' AND user_id=102")
  const requests = []
  page.on('request', (req) => {
    if (!req.url().endsWith('/events/batch')) return
    for (const event of req.postDataJSON().events)
      if (event.type === 'recruitment_view') requests.push(event.reference_id)
  })
  // Hold the insert in PostgreSQL until after a full navigation. The team
  // request and the user's ability to browse must remain independent.
  await app.rows('BEGIN')
  try {
    await app.rows('LOCK TABLE events IN SHARE MODE')
    await page.goto(path)
    await expect(page.getByRole('heading', { name: team.title })).toBeVisible()
    await expect
      .poll(
        async () =>
          (
            await app.row(
              "SELECT EXISTS(SELECT 1 FROM pg_locks WHERE relation='events'::regclass AND NOT granted) AS waiting",
            )
          ).waiting,
      )
      .toBe(true)
    await page.goto('about:blank')
  } finally {
    await app.rows('ROLLBACK')
  }
  await expect.poll(viewed).toEqual([{ reference: team.id }])
  await app.rows("UPDATE recruitments SET moderation_status='HIDDEN' WHERE id=$1", [team.id])
  await page.goto(path)
  await expect(page.getByText('暂时无法查看招募')).toBeVisible()
  expect(requests).toEqual([team.id])
  expect(await viewed()).toHaveLength(1)
})

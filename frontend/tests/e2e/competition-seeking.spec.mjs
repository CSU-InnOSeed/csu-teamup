import { consent } from './admissions.mjs'
import { test, expect, button, link, checkView } from './fixture.mjs'

const personal = {
  category: 'COMPETITION',
  seeking: true,
  contact_mode: 'IN_APP',
  contacts: [],
  title: '数学建模个人求组队',
  extra: { name: '数学建模', role: '编程手' },
}

test('分类导航、混合推荐、独立求组队、无名片邀请与关闭', async ({ app }) => {
  const team = await app.publish({ category: 'COMPETITION', title: '数学建模队伍招人' })
  const sport = await app.publish()
  const post = await app.publish(personal, 2)
  const other = await app.publish(
    { ...personal, title: '挑战杯个人求组队', extra: { name: '挑战杯', role: '美工' } },
    2,
  )
  expect((await app.api(2, '/me/calendar')).undated).toEqual([])
  const page = await app.page(1, true)
  await page.setViewportSize({ width: 393, height: 852 })
  await page.goto('/')
  await expect(button(page, '推荐')).toHaveAttribute('aria-pressed', 'true')
  await expect(button(page, '兴趣')).toHaveCount(0)
  await expect(button(page, '找队伍')).toHaveCount(0)
  await expect(page.locator('.team-card')).toHaveCount(4)
  await button(page, '运动').click()
  await expect(link(page, sport.title)).toBeVisible()
  await expect(button(page, '求组队')).toHaveCount(0)
  await button(page, '竞赛').click()
  await expect(button(page, '找队伍')).toHaveAttribute('aria-pressed', 'true')
  await button(page, '找队伍').click()
  await expect(link(page, team.title)).toBeVisible()
  await expect(page.locator('.team-card')).toHaveCount(1)
  await button(page, '竞赛').click()
  await button(page, '求组队').click()
  await expect(page.locator('.team-card')).toHaveCount(2)
  await checkView(page, 'competition-seek')
  await link(page, post.title).click()
  await expect(button(page, '申请加入')).toHaveCount(0)
  await app.api(1, '/recruitments/' + post.id + '/applications', { version: 1, message: '申请' }, 'POST', 409)
  await link(page, '邀请加入').click()
  await page.getByLabel('邀请角色').fill('编程手')
  await button(page, '预览邀请').click()
  await button(page, '确认发出').click()
  await expect(button(page, '撤回邀请')).toBeVisible()
  expect(await app.rows('select id from active_invitations')).toHaveLength(1)
  await app.api(2, '/recruitments/' + post.id + '/close', { version: 1 })
  expect(await app.rows('select id from active_invitations')).toHaveLength(0)
  const feed = await app.api(1, '/recruitments?category=COMPETITION&seeking=true')
  expect(feed.items.map((x) => x.id)).toEqual([other.id])
  await app.api(
    1,
    '/recruitments/' + sport.id + '/invitations',
    { user_id: '102', role: '队员', version: 1, source_id: other.id },
    'POST',
    422,
  )
})

test('个人求组队在手机上填写、预览并发布', async ({ app }) => {
  const page = await app.page(2, true)
  await page.setViewportSize({ width: 393, height: 852 })
  await page.goto('/publish')
  await button(page, '竞赛').click()
  await button(page, '个人求组队').click()
  await page.getByLabel('求组队标题').fill(personal.title)
  await page.getByLabel('赛事名称').fill('数学建模')
  await page.getByLabel('意向角色').fill('编程手')
  await page.getByLabel('个人经历与组队期望').fill('有建模竞赛经验，愿意负责算法和数据分析。')
  await page.getByLabel(/可投入时间/).fill('周末全天和工作日晚上有时间')
  await checkView(page, 'seek-editor')
  await button(page, '预览并发布').click()
  await button(page, '确认发布').click()
  await expect(button(page, '管理求组队')).toBeVisible()
  await expect(page.getByText('意向角色')).toBeVisible()
})

test('关联名片遵守范围、邀请独立于名片、确认后加入真实队伍', async ({ app }) => {
  const team = await app.publish({ category: 'COMPETITION', title: '编程挑战赛招人' })
  const card = await app.api(
    2,
    '/me/card',
    { action: 'PUBLISH', scope: 'SCHOOL', categories: ['COMPETITION'], role: '程序设计', version: 0 },
    'PUT',
  )
  const post = await app.publish({ ...personal, linked_card: true, visibility: 'PUBLIC' }, 2)
  const page = await app.page(1)
  await page.goto('/recruitments/' + post.id)
  await expect(page.getByText('程序设计', { exact: true })).toBeVisible()
  await app.api(5, '/team-cards/102', undefined, 'GET', 404)
  const invite = await app.api(1, '/recruitments/' + team.id + '/invitations', {
    source_id: post.id,
    user_id: '102',
    version: 1,
    role: '编程手',
  })
  await app.api(2, '/me/card', { action: 'CLOSE', version: card.version }, 'PUT')
  const [reviewed] = await app.api(2, '/me/invitations?focus=' + invite.id)
  expect((await app.api(2, '/invitations/' + invite.id + '/accept', consent(reviewed.terms))).status).toBe(
    'ACCEPTED',
  )
  expect((await app.api(2, '/recruitments/' + team.id)).confirmed_count).toBe(2)
})

test('竞赛订阅区分两种发布类型，过期后不可邀请', async ({ app }) => {
  const path = '/me/subscriptions'
  const rule = { name: '竞赛', category: 'COMPETITION' }
  const teams = await app.api(1, path, rule)
  const seekers = await app.api(1, path, { ...rule, seeking: true })
  expect(teams.id).not.toBe(seekers.id)
  const post = await app.publish(personal, 2)
  const team = await app.publish({ category: 'COMPETITION' }, 2)
  const matches = await app.rows(
    'select subscription_id,recruitment_id from subscription_matches order by recruitment_id',
  )
  expect(matches).toEqual([
    { subscription_id: seekers.id, recruitment_id: post.id },
    { subscription_id: teams.id, recruitment_id: team.id },
  ])
  await app.rows("UPDATE recruitments SET deadline=now()-interval '1 minute' WHERE id=$1", [post.id])
  await app.api(1, '/team-cards/102/options?source_id=' + post.id, undefined, 'GET', 404)
  expect((await app.api(1, '/recruitments?category=COMPETITION&seeking=true')).items).toHaveLength(0)
})

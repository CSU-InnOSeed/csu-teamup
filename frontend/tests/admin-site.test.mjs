import assert from 'node:assert/strict'
import test from 'node:test'
import { legacyAdminPage } from '../src/shared/adminSite.ts'

const student = 'https://students.example.org'
const admin = 'https://ops.example.org'

test('旧审核链接切换域名，保留路径、查询条件与锚点', () => {
  const path = '/admin/verification-requests/42?status=PENDING&offset=20#document'
  assert.equal(legacyAdminPage(student + path, admin + '/'), admin + path)
  assert.equal(legacyAdminPage(student + '/admin?q=1', admin), admin + '/admin/?q=1')
  assert.equal(legacyAdminPage(student + '/admin/?return_to=https://example.org', admin),
    admin + '/admin/?return_to=https://example.org')
})

test('同站部署、未配置、普通页面、管理接口和静态文件不触发跳转', () => {
  assert.equal(legacyAdminPage(student + '/admin/', student), undefined)
  assert.equal(legacyAdminPage(student + '/admin/'), undefined)
  for (const path of ['/administer', '/me/help', '/admin/api/v1/auth/login', '/admin/assets/app.js', '/admin/brand/logo.svg']) {
    assert.equal(legacyAdminPage(student + path, admin), undefined)
  }
})

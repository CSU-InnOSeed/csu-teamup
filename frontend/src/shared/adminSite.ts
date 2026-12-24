// 已发出的审核邮件和旧书签仍可能指向学生站。只迁移页面，接口和资源由反向代理处理。
export function legacyAdminPage(href: string, adminSite?: string) {
  if (!adminSite) return
  const current = new URL(href)
  if (!/^\/admin(?:\/|$)/.test(current.pathname) || /^\/admin\/(api|assets|brand)(\/|$)/i.test(current.pathname)) return
  const target = new URL(adminSite)
  if (target.origin === current.origin) return
  target.pathname = current.pathname === '/admin' ? '/admin/' : current.pathname
  target.search = current.search
  target.hash = current.hash
  return target.href
}

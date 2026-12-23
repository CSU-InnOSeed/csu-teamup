import { useEffect } from 'react'
import { Link, NavLink, Navigate, Outlet, Route, Routes, useLocation, useNavigate } from 'react-router'
import { admin } from '../../shared/api'
import { useAction, useAdminSession, usePageTransition } from '../../shared/hooks'
import { Failure } from '../../shared/ui/Feedback'
import { BrandMark } from '../../shared/ui/BrandMark'
import { AdminList } from './AdminList'
import { AdminRoles } from './AdminRoles'
import { AdminLogin, AdminPassword } from './Auth'
import { Dictionary } from './Dictionary'
import { FeedbackReview } from './FeedbackReview'
import { Overview } from './Overview'
import { Policy } from './Policy'
import { RecruitmentReview } from './RecruitmentReview'
import { ReportReview } from './ReportReview'
import { VerificationReview } from './VerificationReview'
import { nav } from './navigation'
import './admin.css'

export default function Admin() {
  const session = useAdminSession()
  useEffect(() => {
    const previous = document.title
    document.title = '麓伴 · 运营后台'
    return () => { document.title = previous }
  }, [])
  if (!session) return <AdminLogin />
  if (session.must_change_password) return <AdminPassword first />
  return (
    <Routes>
      <Route element={<AdminLayout />}>
        <Route index element={<Overview />} />
        <Route path="password" element={<AdminPassword />} />
        <Route
          path="verification-requests"
          element={<AdminList key="verify" kind="verification-requests" />}
        />
        <Route path="verification-requests/:id" element={<VerificationReview />} />
        <Route path="recruitments" element={<AdminList key="recruit" kind="recruitments" />} />
        <Route path="recruitments/:id" element={<RecruitmentReview />} />
        <Route path="users" element={<AdminList key="users" kind="users" />} />
        <Route path="reports" element={<AdminList key="reports" kind="reports" />} />
        <Route path="reports/:id" element={<ReportReview />} />
        <Route path="feedback" element={<AdminList key="feedback" kind="feedback" />} />
        <Route path="feedback/:id" element={<FeedbackReview />} />
        <Route path="appeals" element={<AdminList key="appeals" kind="appeals" />} />
        <Route
          path="school-suggestions"
          element={<AdminList key="school-suggestions" kind="school-suggestions" />}
        />
        <Route path="audit" element={<AdminList key="audit" kind="audit" />} />
        <Route path="jobs" element={<AdminList key="jobs" kind="jobs" />} />
        <Route path="admins" element={<AdminList key="admins" kind="admins" />} />
        <Route path="admins/:id" element={<AdminRoles />} />
        <Route path="dictionary" element={<Dictionary />} />
        <Route path="policy" element={<Policy />} />
        <Route path="*" element={<Navigate to="/admin" replace />} />
      </Route>
    </Routes>
  )
}

function AdminLayout() {
  const { pathname } = useLocation()
  const page = usePageTransition<HTMLElement>(pathname)
  const navigate = useNavigate()
  const action = useAction()
  return (
    <div className="admin-shell">
      <aside className="admin-sidebar">
        <Link to="/admin" className="admin-brand">
          <BrandMark />
          <span>运营后台</span>
        </Link>
        <nav aria-label="运营导航">
          {nav.map(([path, label]) => (
            <NavLink key={path} end={!path} to={'/admin' + (path ? '/' + path : '')}>
              {label}
            </NavLink>
          ))}
        </nav>
        <div className="admin-session">
          <Link to="/admin/password">修改密码</Link>
          <button
            className="link-button"
            disabled={action.busy}
            onClick={() =>
              void action.run(async () => {
                await admin.getJson('/auth/logout', { method: 'POST' })
                admin.set(null)
                navigate('/admin', { replace: true })
              })
            }
          >
            退出
          </button>
        </div>
        <Failure error={action.error} />
      </aside>
      <main ref={page} className="admin-main stack">
        <Outlet />
      </main>
    </div>
  )
}

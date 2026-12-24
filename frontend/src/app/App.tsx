import { RouterProvider, createBrowserRouter } from 'react-router'
import { student } from '../shared/api'
import { legacyAdminPage } from '../shared/adminSite'
import { Failure, Skeleton } from '../shared/ui/Feedback'
import { StudentApp } from './StudentApp'

const sessionBoundary = {
    hydrateFallbackElement: <main className="page"><Skeleton /></main>,
    errorElement: (
        <main className="page">
            <Failure error={new Error('无法恢复登录状态，请检查网络后重试')} retry={() => window.location.reload()} />
        </main>
    ),
    shouldRevalidate: () => false,
}

const adminPage = legacyAdminPage(
    window.location.href,
    import.meta.env.VITE_ADMIN_URL || (import.meta.env.DEV ? 'http://localhost:5174' : ''),
)
// 在学生会话恢复之前跳转，避免在历史记录中留下一个回跳入口。
if (adminPage) window.location.replace(adminPage)
const router = adminPage ? null : createBrowserRouter([
    { ...sessionBoundary, path: '*', loader: student.restore, element: <StudentApp /> },
])

export default function App() {
    return router ? <RouterProvider router={router}/> : <a href={adminPage}>前往运营后台</a>
}

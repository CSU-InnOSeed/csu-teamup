import { Suspense, lazy } from 'react'
import { RouterProvider, createBrowserRouter } from 'react-router'
import { admin, student } from '../shared/api'
import { Failure, Skeleton } from '../shared/ui/Feedback'
import { StudentApp } from './StudentApp'

const Admin = lazy(() => import('../features/admin/Admin'))

const sessionBoundary = {
    hydrateFallbackElement: <main className="page"><Skeleton /></main>,
    errorElement: (
        <main className="page">
            <Failure error={new Error('无法恢复登录状态，请检查网络后重试')} retry={() => window.location.reload()} />
        </main>
    ),
    shouldRevalidate: () => false,
}

const router = createBrowserRouter([
    {
        ...sessionBoundary,
        path: '/admin/*',
        loader: admin.restore,
        element: (
            <Suspense
                fallback={
                    <main className="page">
                        <Skeleton/>
                    </main>
                }
            >
                <Admin/>
            </Suspense>
        ),
    },
    { ...sessionBoundary, path: '*', loader: student.restore, element: <StudentApp /> },
])

export default function App() {
    return <RouterProvider router={router}/>
}

import { lazy, Suspense, useLayoutEffect, useRef, useState } from 'react'
import { Link, NavLink, Navigate, Route, Routes, useLocation } from 'react-router'
import { useChatConnection, useChatUnread } from '../features/chat/useChatConnection'
import Discover from '../features/discover/Discover'
import { student } from '../shared/api'
import { usePageTransition, useResource, useSession } from '../shared/hooks'
import { Categories } from '../shared/categories'
import { BrandMark } from '../shared/ui/BrandMark'
import { type Category, type Me } from '../shared/model'
import { Empty, Failure, Skeleton } from '../shared/ui/Feedback'
import { Icon } from '../shared/ui/Icon'
import { Header } from '../shared/ui/Layout'
import { RequireStudent } from '../shared/ui/RequireStudent'

const PublicProfile = lazy(() => import('../features/account/PublicProfile').then(m => ({ default: m.PublicProfile })))
const SuggestionResult = lazy(() => import('../features/account/SuggestionResult').then(m => ({ default: m.SuggestionResult })))
const MyHome = lazy(() => import('../features/personal/MyHome').then(m => ({ default: m.MyHome })))
const Drafts = lazy(() => import('../features/personal/Drafts').then(m => ({ default: m.Drafts })))
const Members = lazy(() => import('../features/recruitment/Members').then(m => ({ default: m.Members })))
const TransferPage = lazy(() => import('../features/recruitment/TransferPage').then(m => ({ default: m.TransferPage })))
const Calendar = lazy(() => import('../features/calendar/Calendar'))
const Help = lazy(() => import('../features/account/Help').then(m => ({ default: m.Help })))
const MyFeedback = lazy(() => import('../features/feedback/MyFeedback'))
const Login = lazy(() => import('../features/account/Login').then(m => ({ default: m.Login })))
const ProfilePage = lazy(() => import('../features/account/ProfilePage').then(m => ({ default: m.ProfilePage })))
const Settings = lazy(() => import('../features/account/Settings').then(m => ({ default: m.Settings })))
const VerificationPage = lazy(() => import('../features/account/VerificationPage').then(m => ({ default: m.VerificationPage })))
const ChatRoute = lazy(() => import('../features/chat/ChatPage').then(m => ({ default: m.ChatRoute })))
const MyTeams = lazy(() => import('../features/personal/MyTeams').then(m => ({ default: m.MyTeams })))
const Templates = lazy(() => import('../features/publish/Templates'))
const MyCard = lazy(() => import('../features/cards/MyCard'))
const CardDetail = lazy(() => import('../features/cards/CardDetail'))
const Invitations = lazy(() => import('../features/cards/Invitations'))
const Waitlist = lazy(() => import('../features/waitlist/Waitlist'))
const Favorites = lazy(() => import('../features/following/Favorites'))
const Subscriptions = lazy(() => import('../features/following/Subscriptions'))
const Publish = lazy(() => import('../features/publish/Publish'))
const RecruitmentPage = lazy(() => import('../features/recruitment/RecruitmentPage'))
const AccountAppeal = lazy(() => import('../features/account/Appeals').then(m => ({ default: m.AccountAppeal })))
const Appeals = lazy(() => import('../features/account/Appeals').then(m => ({ default: m.Appeals })))
const Messages = lazy(() => import('../features/personal/Messages').then(m => ({ default: m.Messages })))
const MyApplications = lazy(() => import('../features/personal/MyApplications').then(m => ({ default: m.MyApplications })))
const ReportForm = lazy(() => import('../features/personal/Reports').then(m => ({ default: m.ReportForm })))
const Reports = lazy(() => import('../features/personal/Reports').then(m => ({ default: m.Reports })))
const ReviewApplications = lazy(() => import('../features/recruitment/ReviewApplications').then(m => ({ default: m.ReviewApplications })))

const tabs = [
    ['/', '发现', 'discover'],
    ['/messages', '消息', 'bell'],
    ['/me', '我的', 'user'],
]

export function StudentApp() {
    const location = useLocation()
    const session = useSession()
    const signedIn = Boolean(session)
    const categories = useResource<Category[]>('/categories')
    useChatConnection(signedIn)
    const chatUnread = useChatUnread(signedIn)
    const me = useResource<Me>(session ? '/me' : null, student, 30000)
    const unread = useResource<{ count: number }>(
        session ? '/notifications/unread-count' : null,
        student,
        30000,
    )
    const [paths, setPaths] = useState<Record<string, string>>({})
    const scrolls = useRef<Record<string, number>>({})
    const shell = useRef<HTMLDivElement>(null)
    const {pathname, search} = location
    const page = usePageTransition<HTMLDivElement>(pathname)
    const primary = tabs.some(([path]) => path === pathname)
    if (primary && paths[pathname] !== pathname + search) setPaths({...paths, [pathname]: pathname + search})
    useLayoutEffect(() => {
        const original = history.scrollRestoration
        history.scrollRestoration = 'manual'
        return () => {
            history.scrollRestoration = original
        }
    }, [])
    useLayoutEffect(() => {
        const offset = primary ? scrolls.current[pathname] || 0 : 0
        window.scrollTo(0, offset)
        if (!primary) return

        let waitingForContent = window.scrollY < offset
        const observer = new ResizeObserver(() => {
            if (waitingForContent && document.documentElement.scrollHeight - window.innerHeight >= offset) {
                waitingForContent = false
                observer.disconnect()
                window.scrollTo(0, offset)
            }
        })
        const root = shell.current
        if (waitingForContent && root) observer.observe(root)

        const capture = () => {
            if (!waitingForContent) scrolls.current[pathname] = window.scrollY
        }
        const interrupt = () => {
            waitingForContent = false
            observer.disconnect()
        }
        root?.addEventListener('click', capture, true)
        window.addEventListener('scroll', capture, {passive: true})
        window.addEventListener('wheel', interrupt, {passive: true})
        window.addEventListener('touchmove', interrupt, {passive: true})
        return () => {
            observer.disconnect()
            root?.removeEventListener('click', capture, true)
            window.removeEventListener('scroll', capture)
            window.removeEventListener('wheel', interrupt)
            window.removeEventListener('touchmove', interrupt)
        }
    }, [pathname, primary])
    const discovery = paths['/'] || '/'
    const reload = () => {
        me.reload()
        unread.reload()
        chatUnread.reload()
    }
    const pending = me.data?.pending_total
    const badge = (unread.data?.count || 0) + (chatUnread.unread?.messages || 0)

    return (
        <div ref={shell} className="app-shell">
            <div className={'student-navigation' + (primary ? '' : ' student-navigation-secondary')}>
                <div className="student-navigation-inner">
                    <Link className="student-brand" to={discovery}>
                        <BrandMark />
                    </Link>
                    <nav className="bottom-nav" aria-label="主导航">
                        {tabs.map(([path, label, icon]) => (
                            <NavLink to={paths[path] || path} key={path} end={path === '/' || path === '/me'}>
                                {({isActive}) => (
                                    <>
                                        <span className="nav-icon">
                                            <Icon name={icon} size={21} filled={isActive}/>
                                            {icon === 'bell' && !!badge && (
                                                <span className="nav-count" aria-label={badge + ' 条未读'}>
                                                    {badge > 99 ? '99+' : badge}
                                                </span>
                                            )}
                                        </span>
                                        {label}
                                    </>
                                )}
                            </NavLink>
                        ))}
                    </nav>
                    <Link className="button primary student-publish" to="/publish" state={{from: discovery}}>
                        <Icon name="plus" size={18}/>
                        发布招募
                    </Link>
                    {signedIn && (
                        <nav className="team-shortcuts" aria-label="组队管理">
                            <h2>组队管理</h2>
                            <NavLink to="/me/owned"><Icon name="flag" size={18}/>我发起的</NavLink>
                            <NavLink to="/me/joined"><Icon name="users" size={18}/>我参与的</NavLink>
                            <NavLink to="/me/applications"><Icon name="clipboard" size={18}/>我的申请</NavLink>
                            <NavLink to="/me/drafts"><Icon name="edit" size={18}/>草稿箱</NavLink>
                        </nav>
                    )}
                    <div className="student-nav-foot">
                        <Link to="/me/help"><Icon name="help" size={18}/>帮助与反馈</Link>
                        {signedIn ? (
                            <Link to="/me/settings"><Icon name="settings" size={18}/>账号与隐私</Link>
                        ) : pathname !== '/login' && (
                            <Link className="button" to="/login"><Icon name="user" size={17}/>登录 / 注册</Link>
                        )}
                    </div>
                </div>
            </div>
            <div ref={page} className="student-content">
                <Categories.Provider value={categories.data || []}>
                    <Discover categories={categories} profile={me} active={pathname === '/'} savedSearch={discovery.split('?')[1] || ''}/>
                    <Suspense fallback={<main className="page"><Skeleton /></main>}>
                        <Routes>
                            <Route index element={null}/>
                            <Route path="/discover" element={<Navigate to={discovery} replace/>}/>
                            <Route path="/recruitments/new" element={<Navigate to="/publish" replace/>}/>
                            <Route path="/notifications" element={<Navigate to={'/messages' + search} replace/>}/>
                            <Route path="/verification" element={<Navigate to={'/me/verification' + search} replace/>}/>
                            <Route
                                path="/messages"
                                element={
                                    <Messages
                                        unread={unread.data?.count}
                                        pending={pending}
                                        chatUnread={chatUnread.unread?.messages}
                                        reload={reload}
                                    />
                                }
                            />
                            <Route
                                path="/messages/:id"
                                element={
                                    <RequireStudent>
                                        <ChatRoute me={me.data}/>
                                    </RequireStudent>
                                }
                            />
                            <Route path="/me" element={<MyHome me={me.data} error={me.error} reload={reload}/>}/>
                            <Route path="/me/calendar" element={<RequireStudent><Calendar/></RequireStudent>}/>
                            <Route path="/me/card" element={<RequireStudent><MyCard me={me.data}/></RequireStudent>}/>
                            <Route path="/me/favorites" element={<RequireStudent><Favorites/></RequireStudent>}/>
                            <Route path="/me/subscriptions" element={<RequireStudent><Subscriptions me={me.data}/></RequireStudent>}/>
                            <Route path="/me/invitations" element={<RequireStudent><Invitations reload={reload}/></RequireStudent>}/>
                            <Route path="/team-cards/:id" element={<RequireStudent><CardDetail/></RequireStudent>}/>
                            <Route path="/recruitments/:id/waitlist" element={<RequireStudent><Waitlist reload={reload}/></RequireStudent>}/>
                            <Route path="/login" element={<Login/>}/>
                            <Route path="/account-appeal" element={<AccountAppeal/>}/>
                            <Route path="/me/help" element={<Help/>}/>
                            <Route path="/me/feedback/:id?" element={<RequireStudent><MyFeedback/></RequireStudent>}/>
                            <Route
                                path="/publish"
                                element={
                                    <RequireStudent>
                                        <Publish me={me.data} error={me.error} reloadMe={reload}/>
                                    </RequireStudent>
                                }
                            />
                            <Route
                                path="/recruitments/:id"
                                element={<RecruitmentPage reloadMe={reload} discovery={discovery} me={me.data}/>}
                            />
                            <Route
                                path="/recruitments/:id/edit"
                                element={
                                    <RequireStudent>
                                        <Publish me={me.data} error={me.error} reloadMe={reload}/>
                                    </RequireStudent>
                                }
                            />
                            <Route
                                path="/recruitments/:id/applications"
                                element={
                                    <RequireStudent>
                                        <ReviewApplications reload={reload}/>
                                    </RequireStudent>
                                }
                            />
                            <Route
                                path="/recruitments/:id/members"
                                element={
                                    <RequireStudent>
                                        <Members/>
                                    </RequireStudent>
                                }
                            />
                            <Route
                                path="/transfers/:id"
                                element={
                                    <RequireStudent>
                                        <TransferPage me={me.data}/>
                                    </RequireStudent>
                                }
                            />
                            <Route path="/me/school-suggestions/:id" element={<RequireStudent><SuggestionResult/></RequireStudent>}/>
                            <Route path="/users/:id" element={<PublicProfile/>}/>
                            <Route
                                path="/me/verification"
                                element={
                                    <RequireStudent>
                                        <VerificationPage reloadMe={reload}/>
                                    </RequireStudent>
                                }
                            />
                            <Route
                                path="/me/profile"
                                element={
                                    <RequireStudent>
                                        {me.error ? (
                                            <>
                                                <Header title="个人资料" back="/me"/>
                                                <main className="page">
                                                    <Failure error={me.error} retry={me.reload}/>
                                                </main>
                                            </>
                                        ) : (
                                            <ProfilePage me={me.data} reload={reload}/>
                                        )}
                                    </RequireStudent>
                                }
                            />
                            <Route
                                path="/me/settings"
                                element={
                                    <RequireStudent>
                                        {me.data ? (
                                            <Settings
                                                username={me.data.account.username}
                                                email={me.data.account.email}
                                                phone={me.data.account.phone}
                                                reload={reload}
                                            />
                                        ) : (
                                            <>
                                                <Header title="账号与隐私" back="/me"/>
                                                <main className="page">
                                                    {me.error ? <Failure error={me.error} retry={me.reload}/> : <Skeleton/>}
                                                </main>
                                            </>
                                        )}
                                    </RequireStudent>
                                }
                            />
                            <Route
                                path="/me/owned"
                                element={
                                    <RequireStudent>
                                        <MyTeams key="owned" relation="owned"/>
                                    </RequireStudent>
                                }
                            />
                            <Route
                                path="/me/joined"
                                element={
                                    <RequireStudent>
                                        <MyTeams key="joined" relation="joined"/>
                                    </RequireStudent>
                                }
                            />
                            <Route
                                path="/me/applications"
                                element={
                                    <RequireStudent>
                                        {new URLSearchParams(search).get('tab') === 'waitlist'
                                            ? <Waitlist reload={reload}/> : <MyApplications reload={reload}/>}
                                    </RequireStudent>
                                }
                            />
                            <Route path="/me/templates" element={<RequireStudent><Templates/></RequireStudent>}/>
                            <Route
                                path="/me/drafts"
                                element={
                                    <RequireStudent>
                                        <Drafts/>
                                    </RequireStudent>
                                }
                            />
                            <Route
                                path="/me/reports"
                                element={
                                    <RequireStudent>
                                        <Reports/>
                                    </RequireStudent>
                                }
                            />
                            <Route
                                path="/me/reports/:id"
                                element={
                                    <RequireStudent>
                                        <Reports/>
                                    </RequireStudent>
                                }
                            />
                            <Route
                                path="/reports/new"
                                element={
                                    <RequireStudent>
                                        <ReportForm/>
                                    </RequireStudent>
                                }
                            />
                            <Route
                                path="/me/appeals"
                                element={
                                    <RequireStudent>
                                        <Appeals/>
                                    </RequireStudent>
                                }
                            />
                            <Route
                                path="*"
                                element={
                                    <>
                                        <Header title="页面无法访问"/>
                                        <main className="page">
                                            <Empty
                                                title="没有找到这个页面"
                                                action={
                                                    <Link className="button" to={discovery}>
                                                        返回发现
                                                    </Link>
                                                }
                                            />
                                        </main>
                                    </>
                                }
                            />
                        </Routes>
                    </Suspense>
                </Categories.Provider>
            </div>
        </div>
    )
}

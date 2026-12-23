import { type ReactNode } from 'react'
import { Navigate, useLocation } from 'react-router'
import { useSession } from '../hooks'
import { loginPath } from '../navigation'

export function RequireStudent({ children }: { children: ReactNode }) {
  const session = useSession()
  const here = useLocation()
  return session ? children : <Navigate to={loginPath(here.pathname + here.search)} replace />
}

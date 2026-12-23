import { Link, useParams, useSearchParams } from 'react-router'
import { query } from '../../shared/api'
import { useResource, useSession } from '../../shared/hooks'
import type { Entry, Profile } from '../../shared/model'
import { Failure, Skeleton } from '../../shared/ui/Feedback'
import { Header, Section } from '../../shared/ui/Layout'
import { Avatar } from '../../shared/ui/Media'
import { ProfileDetails } from '../../shared/ui/ProfileDetails'

export function PublicProfile() {
  const { id } = useParams()
  const [params] = useSearchParams()
  const context = params.get('context') || ''
  const resource = useResource<Profile>(query('/users/' + id + '/profile', { context }))
  const session = useSession()
  const person = resource.data
  const campuses = useResource<Entry[]>(
    person?.verified && person.school_id && person.campus_id ? '/schools/' + person.school_id + '/campuses' : null,
  )
  const campus = campuses.data?.find((entry) => entry.id === person?.campus_id)?.name
  return (
    <>
      <Header title="同学资料" back={context ? '/recruitments/' + context : '/'} />
      <main className="page stack">
        <Failure error={resource.error} retry={resource.reload} />
        {resource.loading && <Skeleton />}
        {person && !resource.error && (
          <Section className="stack public-profile">
            <div className="profile-head">
              <Avatar person={person} context={context} className="large" />
              <div>
                <div className="inline wrap">
                  <h2>{person.nickname}</h2>
                  {person.verified && <span className="badge green">已认证</span>}
                </div>
                {person.verified && person.school && (
                  <small>{[person.school, campus].filter(Boolean).join(' · ')}</small>
                )}
              </div>
            </div>
            <ProfileDetails person={person} />
            {session && (
              <Link
                className="link-button"
                to={query('/reports/new', { object_type: 'USER', object_id: id, context_id: context })}
              >
                举报用户
              </Link>
            )}
          </Section>
        )}
      </main>
    </>
  )
}

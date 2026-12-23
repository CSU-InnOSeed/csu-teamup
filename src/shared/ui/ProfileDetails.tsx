import type { Profile } from '../model'

export function ProfileDetails({ person, compact = false }: { person: Profile; compact?: boolean }) {
  const bio = compact ? undefined : person.bio?.trim()
  const skills = person.skills || []
  const interests = person.interests || []
  if (!bio && !skills.length && !interests.length)
    return compact ? null : <small>暂未填写个人简介、特长或兴趣。</small>

  return (
    <dl className={'profile-details' + (compact ? ' compact' : '')}>
      {bio && (
        <div>
          <dt>个人简介</dt>
          <dd className="profile-bio">{bio}</dd>
        </div>
      )}
      {[
        { title: '擅长技能', tags: skills, style: 'badge blue' },
        { title: '兴趣爱好', tags: interests, style: 'badge' },
      ].map(({ title, tags, style }) => {
        if (!tags.length) return null
        const visible = compact ? tags.slice(0, 3) : tags
        return (
          <div key={title}>
            <dt>{title}</dt>
            <dd className="inline wrap">
              {visible.map((tag, index) => (
                <span className={style} key={index}>{tag}</span>
              ))}
              {visible.length < tags.length && <small>+{tags.length - visible.length}</small>}
            </dd>
          </div>
        )
      })}
    </dl>
  )
}

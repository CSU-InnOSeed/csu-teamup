import { useContext } from 'react'
import { Categories } from '../../shared/categories'
import { type Profile } from '../../shared/model'
import { Avatar, SecureImage } from '../../shared/ui/Media'

export type CardFields = {
  categories: string[] | null
  project: string
  role: string
  skills: string[] | null
  hours: number
  goal: string
  intro: string
  college: string
  grade: string
}
export type PublicCard = CardFields & { user_id: string; nickname: string; school: string; avatar: boolean }
export type SavedCard = CardFields & { version: number; scope: string; enabled: boolean; expires_at?: string }

export function CardPreview({
  card,
  mine,
  verified = true,
  compact = false,
}: {
  card: PublicCard
  mine?: Profile
  verified?: boolean
  compact?: boolean
}) {
  const categories = useContext(Categories)
  return (
    <div className="stack card-preview">
      <div className="inline">
        {mine ? (
          <Avatar person={mine} />
        ) : (
          <span className="avatar" aria-hidden="true">
            {card.avatar ? (
              <SecureImage
                path={'/team-cards/' + card.user_id + '/avatar'}
                alt=""
                fallback={card.nickname[0]}
              />
            ) : (
              card.nickname[0]
            )}
          </span>
        )}
        <div>
          <h2>{card.nickname}</h2>
          <small>{verified ? card.school + ' · 已认证' : '未认证 · 仅自己可见'}</small>
        </div>
      </div>
      {(card.categories?.length || card.hours > 0) && (
        <div className="inline wrap">
          {card.categories?.map((code) => (
            <span key={code} className="badge">
              {categories.find((c) => c.code === code)?.name || code}
            </span>
          ))}
          {card.hours > 0 && <small>每周 {card.hours} 小时</small>}
        </div>
      )}
      <div className="card-body">
        {(card.project || card.role) && (
          <strong>{[card.project, card.role].filter(Boolean).join(' · ')}</strong>
        )}
        {!!card.skills?.length && <p>{card.skills.join(' / ')}</p>}
        {card.goal && <p>目标为{card.goal}</p>}
        {!compact && card.intro && <p>{card.intro}</p>}
      </div>
      {(card.college || card.grade) && (
        <small>自填 · {[card.college, card.grade].filter(Boolean).join(' · ')}</small>
      )}
    </div>
  )
}

import { Link } from 'react-router'
import {
  categoryIcons,
  dateLabel,
  extraFacts,
  statusNames,
  slotLabel,
  timeLabel,
  type Recruitment,
  visibilityNames,
} from '../../shared/model'
import { useCategoryName } from '../../shared/categories'
import { Icon } from '../../shared/ui/Icon'
import { Avatar } from '../../shared/ui/Media'
import { FavoriteButton } from '../following/FavoriteButton'
import { roleText, offeredRoles } from './roles'

export function TeamCard({ team }: { team: Recruitment }) {
  const name = useCategoryName(team.category)
  const extra = extraFacts(team)
  const priority = extra.filter(({ key }) => key === 'role' || key === 'skills' || key === 'level')
  const needs = team.role_availability?.length
    ? offeredRoles(team).map(roleText).join('，')
    : (priority.length ? priority : extra.slice(0, 1)).map(({ value }) => value).join(' · ')
  const open = team.status === 'OPEN'
  return (
    <article className="panel team-card" data-category={team.seeking ? 'SEEKING' : team.category}>
      <span className="team-watermark" aria-hidden="true">
        <Icon name={team.seeking ? 'user' : categoryIcons[team.category]} size={84} />
      </span>
      <div className="spread team-top">
        <div className="inline">
          <span className="team-category">
            <Icon name={categoryIcons[team.category]} size={16} />
            {name}
            {team.category === 'COMPETITION' && (team.seeking ? ' · 求组队' : ' · 队伍招人')}
          </span>
          {team.visibility && <span>{visibilityNames[team.visibility]}</span>}
        </div>
        <div className="inline">
          <strong className={open ? 'vacancies' : ''}>
            {open && team.seeking
              ? '寻找队伍'
              : open
                ? '缺 ' + team.remaining_count + ' 人'
                : statusNames[team.status] || team.status}
          </strong>
          {(team.activity_status === 'ACTIVE' || team.favorited) && (
            <FavoriteButton key={team.id} team={team} compact />
          )}
        </div>
      </div>
      <h2>
        <Link to={'/recruitments/' + team.id}>{team.title}</Link>
      </h2>
      {needs && <p className="team-needs">{needs}</p>}
      {team.match_reasons?.map((text) => (
        <small key={text} className="muted">
          {text}
        </small>
      ))}
      {team.time_type && (
        <>
          <div className="team-meta">
            <Icon name="calendar" size={16} />
            <span>{team.matched_session ? slotLabel(team.matched_session, true) : timeLabel(team)}</span>
          </div>
          <div className="team-meta">
            <Icon name="pin" size={16} />
            <span>
              {[
                team.school_name,
                team.campus_name,
                team.seeking
                  ? team.extra?.name
                  : team.matched_session?.location ||
                    team.sessions?.[0]?.location ||
                    (team.location_type === 'ONLINE' ? '线上' : team.location || '线下'),
              ]
                .filter(Boolean)
                .join(' · ')}
            </span>
          </div>
          {!!team.conflicting_count && <small>另有 {team.conflicting_count} 场与我的日程冲突</small>}
          {team.capabilities?.can_wait && <span className="badge">可候补</span>}
        </>
      )}
      <div className="spread team-foot">
        <div className="inline">
          <Avatar person={team.owner} context={team.id} />
          <span>{team.owner.nickname}</span>
          {team.owner.verified && (
            <span className="verified-mark" role="img" aria-label="已认证">
              <Icon name="shield" size={15} />
            </span>
          )}
        </div>
        {team.seeking ? (
          <span>{dateLabel(team.deadline)} 截止</span>
        ) : (
          <span>
            {team.confirmed_count}/{team.capacity} 人
            {team.reserved_count > 0 && ' · ' + team.reserved_count + ' 席待确认'}
            {team.join_mode && (team.join_mode === 'DIRECT' ? ' · 直接加入' : ' · 申请审核')}
          </span>
        )}
      </div>
    </article>
  )
}

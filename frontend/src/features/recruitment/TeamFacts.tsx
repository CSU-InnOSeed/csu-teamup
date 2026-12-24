import {
  dateLabel,
  extraFacts,
  feeNames,
  timeLabel,
  type RecruitInput,
  type Slot,
  visibilityNames,
} from '../../shared/model'
import { useCategoryName } from '../../shared/categories'
import { Icon } from '../../shared/ui/Icon'

type Facts = Omit<RecruitInput, 'contacts'> & { sessions?: Slot[] }
export function TeamFacts({
  team,
  confirmed,
  showIcons = false,
  full = false,
}: {
  team: Facts
  confirmed: number
  showIcons?: boolean
  full?: boolean
}) {
  const name = useCategoryName(team.category)
  const extra = extraFacts(team).filter(
    ({ key }) => !team.role_plan?.length || (key !== 'role' && key !== 'skills'),
  )
  const facts = [
    [team.seeking ? '可投入时间' : '活动时间', timeLabel(team), 'calendar'],
    [
      '活动地点',
      team.sessions?.[0]?.location || team.location || (team.location_type === 'ONLINE' ? '线上' : ''),
      'pin',
    ],
    [team.seeking ? '求组队截止' : '招募截止', dateLabel(team.deadline), 'clock'],
    ['队伍人数', confirmed + ' / ' + team.capacity + ' 人', 'users'],
    [
      '加入方式',
      team.join_mode === 'DIRECT' ? (full ? '有空位时直接加入' : '直接加入') : '申请审核',
      'shield',
    ],
    [
      '活动费用',
      [feeNames[team.fee_type], team.fee_type !== 'FREE' ? team.fee_note : ''].filter(Boolean).join(' · '),
      'wallet',
    ],
    ['参与要求', team.requirements, 'clipboard'],
  ] as const
  return (
    <div className="stack">
      <div className="inline wrap">
        {[name, visibilityNames[team.visibility], ...(team.tags || [])].filter(Boolean).map((tag, index) => (
          <span className={'badge ' + (index === 0 ? 'blue' : '')} key={index}>
            {tag}
          </span>
        ))}
      </div>
      {extra.length > 0 && (
        <dl className="team-requirements">
          {extra.map(({ key, label, value }) => (
            <div className="data-line" key={key}>
              <dt>{team.seeking && key === 'role' ? '意向角色' : label}</dt>
              <dd>{value}</dd>
            </div>
          ))}
        </dl>
      )}
      <p className="article">{team.description}</p>
      <dl className={showIcons ? 'team-facts-with-icons' : undefined} style={{ margin: 0 }}>
        {facts
          .filter(
            ([label, value]) => value && (!team.seeking || ['可投入时间', '求组队截止'].includes(label)),
          )
          .map(([label, value, icon]) => (
            <div key={label} className="data-line">
              <dt>
                {showIcons && (
                  <span className="team-fact-icon">
                    <Icon name={icon} size={16} />
                  </span>
                )}
                {label}
              </dt>
              <dd>{value}</dd>
            </div>
          ))}
      </dl>
    </div>
  )
}

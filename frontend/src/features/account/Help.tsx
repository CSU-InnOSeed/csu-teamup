import { Link } from 'react-router'
import { useResource, useSession } from '../../shared/hooks'
import { Failure, Skeleton } from '../../shared/ui/Feedback'
import { Icon } from '../../shared/ui/Icon'
import { Header, Section } from '../../shared/ui/Layout'
import { FeedbackEntry } from '../feedback/FeedbackEntry'

const faqs = [
  {
    q: '没登录，也没做校园认证，能先逛逛吗',
    a: '可以。公开招募能直接看，搜关键词，点标签，切分类都没问题。想发布招募，加入队伍，用组队名片或者私聊发起人，就需要先完成校园认证。',
  },
  {
    q: '怎么更快找到合适的队伍和搭子',
    a: '在发现页点感兴趣的标签，再用“筛选”限定一下时间，地点和加入方式。看中就先收藏，也可以订阅这类招募，有新队伍会及时提醒你。切到“找搭子”还能翻翻同学的名片。',
  },
  {
    q: '发布招募要写清楚什么',
    a: '选对分类，把时间，地点，人数和加入方式写明白，联系方式只填你愿意给队友看的那种。没写完可以先存草稿，写顺手的还能存成模板，下次直接接着用。',
  },
  {
    q: '加了队伍才看得到联系方式吗',
    a: '对。发起人填的微信号或者 QQ 号，加入队伍后在招募详情里就能看到。活动结束或者取消后，联系入口会自动关闭，不用手动收回来。',
  },
  {
    q: '申请没通过，或者名额满了怎么办',
    a: '名额满了可以先登记候补，有人退出时会按顺序提醒你补位。申请没通过也别灰心，去“我的申请”看看状态和说明，换个队伍或者调整下条件再试试。',
  },
  {
    q: '反馈和申诉的进度去哪看',
    a: '反馈的回复在“我的反馈”里看，账号相关的申诉在“我的申诉”里提交和跟进。审核需要一点时间，具体时段可以看上面的审核说明。',
  },
]

export function Help() {
  const state = useResource<{ review_hours: string; appeal_help: string }>('/help')
  const session = useSession()
  return (
    <>
      <Header title="帮助与反馈" back="/me" />
      <main className="page stack">
        <Section title="意见反馈">
          <p>遇到任何问题、或者觉得哪里还能优化，都可以直接告诉我们。每条反馈我们都会认真处理，处理进度与回复会出现在“我的反馈”里。</p>
          <p>如果有对项目任何的建议，或是对我们的团队感兴趣，欢迎加入QQ群：1136326420</p>
          <div className="inline wrap feedback-links">
            <FeedbackEntry />
            {session && <Link className="button" to="/me/feedback">我的反馈</Link>}
          </div>
        </Section>
        <Failure error={state.error} retry={state.reload} />
        {state.loading && <Skeleton count={1} />}
        {state.data && (
          <Section title="审核与申诉">
            <p>校园认证，招募内容和举报都需要排队审核，审核时段{state.data.review_hours || '请关注站内消息'}。如果账号被限制，或者对处理结果有疑问，可以按申诉流程说明情况，我们会核实后回复。</p>
            {state.data.appeal_help && <p>{state.data.appeal_help}</p>}
          </Section>
        )}
        <Section title="常见问题">
          <p className="muted">大家问得最多的几个问题，也许正好能帮上你。</p>
          <div className="faq-list">
            {faqs.map((item, index) => (
              <details className="faq-item" key={item.q} open={index === 0}>
                <summary>
                  <span className="faq-mark faq-q" aria-hidden="true">Q</span>
                  <span className="faq-title">{item.q}</span>
                  <Icon name="down" size={16} />
                </summary>
                <div className="faq-answer">
                  <span className="faq-mark faq-a" aria-hidden="true">A</span>
                  <p>{item.a}</p>
                </div>
              </details>
            ))}
          </div>
        </Section>
        <Link className="button" to={session ? '/me/appeals' : '/account-appeal'}>
          {session ? '查看我的申诉' : '账号受限申诉'}
        </Link>
      </main>
    </>
  )
}

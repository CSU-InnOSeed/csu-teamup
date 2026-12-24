import { Link } from 'react-router'
import { dateLabel, type ChatConversation } from '../../shared/model'
import { Empty, Failure, Skeleton } from '../../shared/ui/Feedback'
import { Avatar } from '../../shared/ui/Media'
import { useChatConversations } from './useChatConversations'

export function ChatConversations({ active = true }: { active?: boolean }) {
  const { items, loading, error, reload } = useChatConversations(active)
  return (
    <>
      <Failure error={error} retry={reload} />
      {loading && !items.length && <Skeleton count={2} />}
      {!loading && !items.length && !error && (
        <Empty
          title="还没有私聊"
          text="在招募详情页点击「私聊发起人」，可以先聊聊再决定是否加入。"
          action={
            <Link className="button" to="/">
              去发现看看
            </Link>
          }
        />
      )}
      {!!items.length && (
        <div className="stack chat-list">
          {items.map((conversation) => (
            <ConversationRow key={conversation.id} conversation={conversation} />
          ))}
        </div>
      )}
    </>
  )
}

function ConversationRow({ conversation }: { conversation: ChatConversation }) {
  return (
    <Link className="panel chat-list-row" to={'/messages/' + conversation.id}>
      <Avatar person={conversation.peer} context={conversation.recruitment_id} />
      <div className="chat-list-body">
        <div className="spread">
          <strong>{conversation.peer.nickname || '同校同学'}</strong>
          {conversation.muted && <small className="muted">免打扰</small>}
          <small>{dateLabel(conversation.last_message_at || conversation.created_at)}</small>
        </div>
        <p className="chat-list-preview">{conversation.last_message_preview || '开始私聊'}</p>
        <div className="spread chat-list-meta">
          <small>{conversation.recruitment_title || '招募私聊'}</small>
          {conversation.unread_count > 0 && (
            <span className="chat-unread">{conversation.unread_count > 99 ? '99+' : conversation.unread_count}</span>
          )}
        </div>
      </div>
    </Link>
  )
}

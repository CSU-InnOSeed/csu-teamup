import { useLayoutEffect, useRef, useState } from 'react'
import { Link, useParams } from 'react-router'
import { clockLabel, dateLabel, type ChatConversation, type Me } from '../../shared/model'
import { Empty, Failure, Skeleton } from '../../shared/ui/Feedback'
import { Icon } from '../../shared/ui/Icon'
import { Header } from '../../shared/ui/Layout'
import { Avatar } from '../../shared/ui/Media'
import { type CachedMessage } from './cache'
import { ChatActions } from './ChatActions'
import { useChatMessages } from './useChatMessages'

export function ChatRoute({ me }: { me?: Me }) {
  const { id } = useParams()
  return <ChatPage key={id} me={me} />
}

export default function ChatPage({ me }: { me?: Me }) {
  const { id } = useParams()
  const meId = me?.account.id
  const chat = useChatMessages(id, meId)
  const [text, setText] = useState('')
  const [stick, setStick] = useState(true)
  const scroller = useRef<HTMLDivElement>(null)
  const anchor = useRef<number | null>(null)
  const conversation = chat.conversation
  const [menu, setMenu] = useState<string>()
  const disabled = !conversation?.can_send

  useLayoutEffect(() => {
    if (anchor.current !== null && scroller.current) {
      scroller.current.scrollTop = scroller.current.scrollHeight - anchor.current
      anchor.current = null
    }
  }, [chat.messages])

  useLayoutEffect(() => {
    if (!stick || !scroller.current) return
    scroller.current.scrollTop = scroller.current.scrollHeight
  }, [chat.messages, stick, chat.loading])

  if (!meId) {
    return (
      <>
        <Header title="私聊" back="/messages?tab=chat" />
        <main className="page">
          <Skeleton count={2} />
        </main>
      </>
    )
  }

  const loadOlder = () => {
    if (!scroller.current) return
    anchor.current = scroller.current.scrollHeight
    void chat.older().finally(() => {
      window.setTimeout(() => {
        anchor.current = null
      }, 0)
    })
  }

  const submit = () => {
    const value = text.trim()
    if (!value || disabled) return
    setText('')
    setStick(true)
    void chat.send(value)
  }

  const peerName = conversation?.peer.nickname || (meId ? '私聊' : '加载中')
  const title = peerName.length > 12 ? peerName.slice(0, 12) + '…' : peerName

  return (
    <>
      <Header
        title={title}
        back="/messages?tab=chat"
        right={
          conversation && (
            <button className="link-button accent" onClick={() => setMenu('')}>
              会话设置
            </button>
          )
        }
      />
      <main className="page chat-page">
        <div
          className="chat-messages"
          ref={scroller}
          onScroll={(event) => {
            const element = event.currentTarget
            setStick(element.scrollHeight - element.scrollTop - element.clientHeight < 80)
          }}
        >
          {!!conversation && (
            <Link className="chat-recruitment" to={'/recruitments/' + conversation.recruitment_id}>
              <Icon name="message" size={15} />
              {conversation.recruitment_title || '招募暂不可用'}
            </Link>
          )}
          {chat.hasMore && (
            <button
              type="button"
              className="link-button chat-older"
              disabled={chat.olderLoading}
              onClick={loadOlder}
            >
              {chat.olderLoading ? '加载中…' : '加载更早消息'}
            </button>
          )}
          {chat.loading && !chat.messages.length && <Skeleton count={2} />}
          <Failure error={chat.error} retry={chat.reload} />
          {!chat.loading && !chat.messages.length && !chat.error && (
            <Empty title="开始私聊" text="发条消息打个招呼吧。" />
          )}
          {chat.messages.map((message, index) => (
            <MessageRow
              key={message.id}
              message={message}
              mine={Boolean(meId && message.sender_id === meId)}
              previous={chat.messages[index - 1]}
              peer={conversation?.peer}
              context={conversation?.recruitment_id}
              retry={chat.retry}
              report={setMenu}
              disabled={disabled}
            />
          ))}
        </div>
        {conversation && disabled && (
          <div className="spread panel">
            <small>{conversation.blocked_by_me ? '已拉黑对方，可在账号与隐私中解除' : '暂时无法私聊'}</small>
            <button className="link-button" onClick={() => void chat.reload()}>
              刷新
            </button>
          </div>
        )}
        <form
          className="chat-composer"
          onSubmit={(event) => {
            event.preventDefault()
            submit()
          }}
        >
          <textarea
            disabled={disabled}
            aria-label="消息内容"
            rows={1}
            maxLength={2000}
            placeholder="输入消息…"
            value={text}
            onChange={(event) => setText(event.currentTarget.value)}
            onKeyDown={(event) => {
              if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing) {
                event.preventDefault()
                submit()
              }
            }}
          />
          <button className="button primary" disabled={!text.trim() || !meId || disabled}>
            发送
          </button>
        </form>
      </main>
      {conversation && menu !== undefined && (
        <ChatActions
          conversation={conversation}
          messages={chat.messages}
          initial={menu}
          close={() => setMenu(undefined)}
          reload={chat.reload}
        />
      )}
    </>
  )
}

function MessageRow({
  message,
  mine,
  previous,
  peer,
  context,
  retry,
  report,
  disabled,
}: {
  message: CachedMessage
  mine: boolean
  previous?: CachedMessage
  peer?: ChatConversation['peer']
  context?: string
  retry: (clientId: string) => Promise<void>
  report: (id: string) => void
  disabled: boolean
}) {
  const longPress = useRef<number | undefined>(undefined)
  const clear = () => window.clearTimeout(longPress.current)
  const selectable = !mine && !message.pending && !message.failed
  const gap = previous ? Date.parse(message.created_at) - Date.parse(previous.created_at) : Infinity
  const showTime = !previous || gap > 5 * 60 * 1000
  return (
    <>
      {showTime && <div className="chat-time">{dateLabel(message.created_at)}</div>}
      <div className={'chat-row' + (mine ? ' mine' : '')}>
        {!mine && peer && <Avatar person={peer} context={context} />}
        <div
          className={'chat-bubble' + (mine ? ' mine' : '')}
          onPointerDown={(e) => {
            if (selectable && e.pointerType === 'touch') {
              clear()
              longPress.current = window.setTimeout(() => report(message.id), 550)
            }
          }}
          onPointerUp={clear}
          onPointerCancel={clear}
          onPointerLeave={clear}
          onContextMenu={(e) => {
            if (selectable) {
              e.preventDefault()
              clear()
              report(message.id)
            }
          }}
        >
          <p>{message.body}</p>
          <div className="chat-bubble-meta">
            <small>{clockLabel(message.created_at)}</small>
            {mine && message.pending && !message.failed && <small>发送中…</small>}
            {selectable && (
              <button type="button" className="link-button" onClick={() => report(message.id)}>
                举报
              </button>
            )}
            {mine && message.stopped && <small>未发送，已停止重试</small>}
            {mine && message.failed && message.client_id && !message.stopped && !disabled && (
              <button
                type="button"
                className="link-button chat-retry"
                onClick={() => void retry(message.client_id!)}
              >
                发送失败，重试
              </button>
            )}
          </div>
        </div>
      </div>
    </>
  )
}

import { useCallback, useEffect, useState } from 'react'
import { type ChatConversation } from '../../shared/model'
import { asError, cachedConversations, conversationTime, subscribeChat } from './cache'
import { fetchConversations } from './conversations'

export function useChatConversations(active: boolean) {
  const [items, setItems] = useState<ChatConversation[]>([])
  const [settled, setSettled] = useState(false)
  const [error, setError] = useState<Error>()
  const reload = useCallback(async () => {
    try {
      const rows = await fetchConversations()
      setItems(rows)
      setError(undefined)
    } catch (failure) {
      setError(asError(failure))
    }
  }, [])
  useEffect(() => {
    if (!active) return
    let alive = true
    void cachedConversations()
      .then((rows) => {
        if (alive && rows.length) setItems(rows)
      })
      .catch(() => {})
    // State is updated after the awaited fetch, not synchronously during this effect.
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void reload().finally(() => {
      if (alive) setSettled(true)
    })
    const off = subscribeChat((event) => {
      if (!alive) return
      if (event.type === 'conversation.created' || event.type === 'socket.connected') {
        void reload()
      } else if (event.type === 'conversation.updated') {
        setItems((previous) => {
          const next = previous.map((item) =>
            item.id === event.conversation.id ? event.conversation : item,
          )
          if (!next.some((item) => item.id === event.conversation.id)) next.push(event.conversation)
          return next.sort((a, b) => conversationTime(b) - conversationTime(a))
        })
      } else if (event.type === 'message.created') {
        setItems((previous) =>
          previous
            .map((item) =>
              item.id === event.conversation_id
                ? {
                    ...item,
                    last_message_preview: event.message.body.slice(0, 80),
                    last_message_at: event.message.created_at,
                  }
                : item,
            )
            .sort((a, b) => conversationTime(b) - conversationTime(a)),
        )
      }
    })
    const timer = window.setInterval(() => {
      if (!document.hidden) void reload()
    }, 15000)
    const visible = () => {
      if (!document.hidden) void reload()
    }
    document.addEventListener('visibilitychange', visible)
    return () => {
      alive = false
      off()
      window.clearInterval(timer)
      document.removeEventListener('visibilitychange', visible)
    }
  }, [active, reload])
  const loading = active && !settled && items.length === 0
  return { items, loading, error, reload }
}

import { useCallback, useEffect, useRef, useState } from 'react'
import { type ChatUnread } from '../../shared/model'
import { clearChatCache, subscribeChat } from './cache'
import { fetchUnread } from './conversations'
import { startChatSocket, stopChatSocket } from './socket'

export function useChatConnection(active: boolean) {
  const previous = useRef(active)
  useEffect(() => {
    if (active) {
      startChatSocket()
      window.addEventListener('pagehide', stopChatSocket)
      window.addEventListener('pageshow', startChatSocket)
      return () => {
        window.removeEventListener('pagehide', stopChatSocket)
        window.removeEventListener('pageshow', startChatSocket)
        stopChatSocket()
      }
    }
    stopChatSocket()
  }, [active])
  useEffect(() => {
    if (previous.current && !active) void clearChatCache().catch(() => {})
    previous.current = active
  }, [active])
}

export function useChatUnread(active: boolean) {
  const [unread, setUnread] = useState<ChatUnread>()
  const reload = useCallback(async () => {
    if (!active) return
    try {
      setUnread(await fetchUnread())
    } catch {
      /* The next poll or socket event retries. */
    }
  }, [active])
  useEffect(() => {
    if (!active) return
    // State is updated after the awaited fetch, not synchronously during this effect.
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void reload()
    const off = subscribeChat((event) => {
      if (
        event.type === 'message.created' ||
        event.type === 'conversation.updated' ||
        event.type === 'conversation.read' ||
        event.type === 'conversation.created' ||
        event.type === 'socket.connected'
      ) {
        void reload()
      }
    })
    const timer = window.setInterval(() => {
      if (!document.hidden) void reload()
    }, 30000)
    const visible = () => {
      if (!document.hidden) void reload()
    }
    document.addEventListener('visibilitychange', visible)
    return () => {
      off()
      window.clearInterval(timer)
      document.removeEventListener('visibilitychange', visible)
    }
  }, [active, reload])
  return { unread: active ? unread : undefined, reload }
}

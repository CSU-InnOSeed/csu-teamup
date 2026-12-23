import { useCallback, useEffect, useRef, useState } from 'react'
import { ApiError } from '../../shared/api'
import { type ChatConversation } from '../../shared/model'
import { asError, compareID, isLocal, subscribeChat, type CachedMessage } from './cache'
import { fetchConversation, markConversationRead } from './conversations'
import { cachedMessages, loadOlderMessages, mergeMessages, primeMessages, syncMessages } from './messages'
import { enqueueMessage, flushOutbox, retryMessage } from './outbox'

export function useChatMessages(id: string | undefined, meId: string | undefined) {
  const [conversation, setConversation] = useState<ChatConversation>()
  const [messages, setMessages] = useState<CachedMessage[]>([])
  const [hasMore, setHasMore] = useState(false)
  const [loadedFor, setLoadedFor] = useState<string>()
  const [olderLoading, setOlderLoading] = useState(false)
  const [error, setError] = useState<Error>()
  const readCursor = useRef<string | undefined>(undefined)

  useEffect(() => {
    readCursor.current = conversation?.my_last_read_message_id
  }, [conversation?.my_last_read_message_id])

  const sync = useCallback(async () => {
    if (!id) return
    try {
      const next = await syncMessages(id)
      setMessages(next.messages)
      setHasMore(next.hasMore)
      setError(undefined)
      const latest = next.messages.filter((message) => !message.pending && !message.failed).at(-1)
      if (latest && meId && latest.sender_id !== meId && !document.hidden) {
        const previous = readCursor.current
        if (!previous || compareID(latest.id, previous) > 0) {
          try {
            await markConversationRead(id, latest.id)
            readCursor.current = latest.id
            setConversation((value) =>
              value ? { ...value, unread_count: 0, my_last_read_message_id: latest.id } : value,
            )
          } catch {
            /* A failed read receipt is retried on the next sync. */
          }
        }
      }
    } catch (failure) {
      setError(asError(failure))
    }
  }, [id, meId])

  const load = useCallback(async () => {
    if (!id || !meId) return
    try {
      const cached = await primeMessages(id)
      setMessages(cached.messages)
      setHasMore(cached.hasMore)
      const value = await fetchConversation(id)
      setConversation(value)
      readCursor.current = value.my_last_read_message_id
      if (value.can_send) await flushOutbox(id)
      await sync()
    } catch (failure) {
      setError(asError(failure))
      if (!(failure instanceof ApiError) || failure.status >= 500) return 'retry' as const
    } finally {
      setLoadedFor(id)
    }
  }, [id, meId, sync])

  useEffect(() => {
    // The browser can report online before its first request is routable.
    // Retry the permission check only. A denied conversation never gets flushed.
    let timer: number | undefined
    let generation = 0
    const cancel = () => {
      generation++
      window.clearTimeout(timer)
    }
    const reconnect = () => {
      cancel()
      const current = generation
      const delays = [300, 1000, 2500]
      const check = async (attempt: number) => {
        if ((await load()) !== 'retry' || current !== generation || attempt >= delays.length) return
        timer = window.setTimeout(() => void check(attempt + 1), delays[attempt])
      }
      void check(0)
    }
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void load()
    window.addEventListener('online', reconnect)
    window.addEventListener('offline', cancel)
    return () => {
      cancel()
      window.removeEventListener('online', reconnect)
      window.removeEventListener('offline', cancel)
    }
  }, [load])

  useEffect(() => {
    if (!id) return
    const off = subscribeChat((event) => {
      if (event.type === 'message.created' && event.conversation_id === id) {
        // The outbox has already committed local rows. Re-merging an older event
        // could overwrite a later permission change or a delivery receipt.
        if (isLocal(event.message.id)) {
          void cachedMessages(id).then(setMessages).catch((failure) => setError(asError(failure)))
          return
        }
        void mergeMessages(id, [event.message]).then((next) => {
          setMessages(next)
          const previous = readCursor.current
          if (
            meId &&
            event.message.sender_id !== meId &&
            !event.message.pending &&
            !event.message.failed &&
            !document.hidden &&
            (!previous || compareID(event.message.id, previous) > 0)
          ) {
            void markConversationRead(id, event.message.id)
              .then(() => {
                readCursor.current = event.message.id
                setConversation((value) =>
                  value ? { ...value, unread_count: 0, my_last_read_message_id: event.message.id } : value,
                )
              })
              .catch(() => {})
          }
        })
      } else if (event.type === 'conversation.read' && event.conversation_id === id) {
        setConversation((value) =>
          value ? { ...value, peer_last_read_message_id: event.last_read_message_id } : value,
        )
      } else if (event.type === 'conversation.updated' && event.conversation.id === id) {
        setConversation(event.conversation)
      } else if (event.type === 'send.failed' && event.conversation_id === id) {
        setError(event.error)
        void fetchConversation(id).catch(() => {})
      } else if (event.type === 'socket.connected') {
        void sync()
      }
    })
    const timer = window.setInterval(() => {
      if (!document.hidden) void sync()
    }, 5000)
    const visible = () => {
      if (!document.hidden) void sync()
    }
    document.addEventListener('visibilitychange', visible)
    return () => {
      off()
      window.clearInterval(timer)
      document.removeEventListener('visibilitychange', visible)
    }
  }, [id, meId, sync])

  const older = useCallback(async () => {
    if (!id || olderLoading) return
    setOlderLoading(true)
    try {
      const next = await loadOlderMessages(id)
      setMessages(next.messages)
      setHasMore(next.hasMore)
    } catch (failure) {
      setError(asError(failure))
    } finally {
      setOlderLoading(false)
    }
  }, [id, olderLoading])

  const send = useCallback(
    async (body: string) => {
      const text = body.trim()
      if (!id || !meId || !text) return
      setError(undefined)
      try {
        await enqueueMessage(id, text, meId)
      } catch (failure) {
        setError(asError(failure))
      }
    },
    [id, meId],
  )

  const retry = useCallback(
    async (clientId: string) => {
      if (!id) return
      try {
        const current = await fetchConversation(id)
        if (current.can_send) await retryMessage(id, clientId)
      } catch (failure) {
        setError(asError(failure))
      }
    },
    [id],
  )

  const loading = Boolean(id) && loadedFor !== id
  return {
    conversation,
    messages,
    hasMore,
    loading,
    olderLoading,
    error,
    async reload() {
      await load()
    },
    older,
    send,
    retry,
  }
}

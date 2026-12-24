import { query, student } from '../../shared/api'
import { type ChatMessage, type ChatMessagePage } from '../../shared/model'
import {
  db,
  emit,
  isLocal,
  memory,
  remember,
  sortMessages,
  synced,
  type CachedConversation,
  type CachedMessage,
} from './cache'

async function messagePage(
  conversationId: string,
  params: { before?: string; after?: string; limit?: number },
): Promise<ChatMessagePage> {
  return student.getJson<ChatMessagePage>(
    query('/conversations/' + conversationId + '/messages', {
      before_id: params.before,
      after_id: params.after,
      limit: params.limit || 30,
    }),
  )
}

export async function cachedMessages(conversationId: string): Promise<CachedMessage[]> {
  return sortMessages(await db.messages.where('conversation_id').equals(conversationId).toArray())
}

export async function primeMessages(conversationId: string) {
  const cached = memory.get(conversationId)
  if (cached) return cached
  const value = { messages: await cachedMessages(conversationId), hasMore: false }
  remember(conversationId, value)
  return value
}

export async function mergeMessages(conversationId: string, incoming: ChatMessage[]): Promise<CachedMessage[]> {
  if (!incoming.length) return cachedMessages(conversationId)
  const existing = await db.messages.where('conversation_id').equals(conversationId).toArray()
  const merged = new Map(existing.map((message) => [message.id, message]))
  const incomingIDs = new Set(incoming.map((message) => message.id))
  const byClient = new Map<string, string>()
  for (const message of incoming) {
    merged.set(message.id, message)
    if (message.client_id) byClient.set(message.client_id, message.id)
  }
  const stale: string[] = []
  for (const message of merged.values()) {
    // The server confirms an optimistic row; drop the local copy.
    if (
      message.pending &&
      message.client_id &&
      byClient.has(message.client_id) &&
      !incomingIDs.has(message.id)
    ) {
      stale.push(message.id)
      merged.delete(message.id)
    }
  }
  const ordered = sortMessages([...merged.values()])
  await db.transaction('rw', db.messages, async () => {
    if (stale.length) await db.messages.bulkDelete(stale)
    await db.messages.bulkPut(incoming)
  })
  remember(conversationId, { messages: ordered, hasMore: memory.get(conversationId)?.hasMore ?? false })
  return ordered
}

export async function syncMessages(conversationId: string) {
  const current = await primeMessages(conversationId)
  const confirmed = current.messages.filter((message) => !message.pending && !message.failed)
  let olderRemaining = current.hasMore
  const items: ChatMessage[] = []
  // Until the latest page has been fetched in this session, a cached message
  // may be a lone WebSocket push without the older history. Pull the latest
  // page once so the view never starts from the middle of a conversation.
  const after = synced.has(conversationId) ? confirmed.at(-1)?.id : undefined
  if (after) {
    let cursor = after
    for (let pageNo = 0; pageNo < 5; pageNo++) {
      const page = await messagePage(conversationId, { after: cursor, limit: 100 })
      items.push(...page.items)
      const last = page.items.at(-1)
      if (!page.has_more || !last) break
      cursor = last.id
    }
  } else {
    const page = await messagePage(conversationId, { limit: 30 })
    items.push(...page.items)
    olderRemaining = page.has_more
    synced.add(conversationId)
  }
  const messages = items.length
    ? await mergeMessages(conversationId, items)
    : (memory.get(conversationId) ?? current).messages
  const next = { messages, hasMore: olderRemaining }
  remember(conversationId, next)
  return next
}

export async function loadOlderMessages(conversationId: string) {
  const current = await primeMessages(conversationId)
  const first = current.messages.find((message) => !message.pending && !message.failed)?.id
  if (!first) return current
  const page = await messagePage(conversationId, { before: first, limit: 30 })
  const messages = await mergeMessages(conversationId, page.items)
  const next = { messages, hasMore: page.has_more }
  remember(conversationId, next)
  return next
}

export async function applyMessageToConversation(message: ChatMessage) {
  try {
    const row = await db.conversations.get(message.conversation_id)
    if (!row) return
    const updated: CachedConversation = {
      ...row,
      last_message_at: message.created_at,
      lastMessageAt: message.created_at,
      last_message_preview: message.body.slice(0, 80),
      last_message_id: isLocal(message.id) ? row.last_message_id : message.id,
    }
    await db.conversations.put(updated)
    emit({ type: 'conversation.updated', conversation: updated })
  } catch {
    /* The conversation list will refresh through the REST poll. */
  }
}

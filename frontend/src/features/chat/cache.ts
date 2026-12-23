import Dexie, { type EntityTable } from 'dexie'
import { type ChatConversation, type ChatMessage } from '../../shared/model'

export type CachedMessage = ChatMessage & { pending?: boolean; failed?: boolean; stopped?: boolean }
export type CachedConversation = ChatConversation & { lastMessageAt: string }
type OutboxItem = {
  seq?: number
  conversationId: string
  clientId: string
  senderId: string
  body: string
  createdAt: string
}

export type ChatEvent =
  | { type: 'message.created'; conversation_id: string; message: CachedMessage }
  | { type: 'conversation.updated'; conversation: ChatConversation }
  | { type: 'conversation.created'; conversation_id: string; recruitment_id: string; peer_id: string }
  | { type: 'conversation.read'; conversation_id: string; user_id: string; last_read_message_id: string }
  | { type: 'socket.connected' }
  | { type: 'socket.disconnected' }
  | { type: 'send.failed'; conversation_id: string; client_id: string; error: Error }

export const db = new Dexie('teamup-chat') as Dexie & {
  conversations: EntityTable<CachedConversation, 'id'>
  messages: EntityTable<CachedMessage, 'id'>
  outbox: EntityTable<OutboxItem, 'seq'>
}
db.version(1).stores({
  conversations: 'id, lastMessageAt',
  messages: 'id, conversation_id, [conversation_id+id], [conversation_id+client_id]',
  outbox: '++seq, conversationId, clientId',
})

const MEMORY_LIMIT = 6
export const memory = new Map<string, { messages: CachedMessage[]; hasMore: boolean }>()
export const synced = new Set<string>()
const listeners = new Set<(event: ChatEvent) => void>()

export function emit(event: ChatEvent) {
  for (const listener of [...listeners]) {
    try {
      listener(event)
    } catch {
      /* A broken subscriber must not stop the socket or other views. */
    }
  }
}

export function subscribeChat(listener: (event: ChatEvent) => void) {
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
  }
}

export function asError(error: unknown) {
  return error instanceof Error ? error : new Error('请求失败，请稍后重试')
}

export function isLocal(id: string) {
  return id.startsWith('local-')
}

export function compareID(a: string, b: string) {
  if (isLocal(a) || isLocal(b)) {
    if (isLocal(a) && isLocal(b)) return a.localeCompare(b)
    return isLocal(a) ? 1 : -1
  }
  const left = BigInt(a)
  const right = BigInt(b)
  return left < right ? -1 : left > right ? 1 : 0
}

export function sortMessages(messages: CachedMessage[]) {
  return [...messages].sort((a, b) => compareID(a.id, b.id))
}

export function conversationTime(conversation: Pick<ChatConversation, 'last_message_at' | 'created_at'>) {
  return Date.parse(conversation.last_message_at || conversation.created_at) || 0
}

export function remember(conversationId: string, value: { messages: CachedMessage[]; hasMore: boolean }) {
  memory.delete(conversationId)
  memory.set(conversationId, value)
  while (memory.size > MEMORY_LIMIT) {
    const oldest = memory.keys().next().value
    if (oldest === undefined) break
    memory.delete(oldest)
  }
}

function cachedConversation(conversation: ChatConversation): CachedConversation {
  return { ...conversation, lastMessageAt: conversation.last_message_at || conversation.created_at }
}

export async function cachedConversations(): Promise<ChatConversation[]> {
  return db.conversations.orderBy('lastMessageAt').reverse().toArray()
}

export async function cacheConversation(conversation: ChatConversation) {
  await db.conversations.put(cachedConversation(conversation))
}

export async function cacheConversations(conversations: ChatConversation[]) {
  if (!conversations.length) return
  await db.conversations.bulkPut(conversations.map(cachedConversation))
}

export async function clearChatCache() {
  memory.clear()
  synced.clear()
  await db.transaction('rw', db.conversations, db.messages, db.outbox, async () => {
    await db.conversations.clear()
    await db.messages.clear()
    await db.outbox.clear()
  })
}

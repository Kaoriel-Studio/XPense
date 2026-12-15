import type { AIMessage } from '../types'

export function mergeMessages(current: AIMessage[] | null, incoming: AIMessage[]) {
  const byId = new Map((current ?? []).map((m) => [m.id, m]))
  for (const m of incoming) byId.set(m.id, m)
  return [...byId.values()].toSorted((a, b) => a.id - b.id)
}

export function wasSaved(messages: AIMessage[], text: string, after: number) {
  return messages.some((m) => m.role === 'user' && m.id > after && m.content === text)
}

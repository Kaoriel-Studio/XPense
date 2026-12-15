import { describe, expect, it } from 'vitest'
import type { AIMessage } from '../types'
import { mergeMessages, wasSaved } from './chat'

const msg = (id: number, content = '', role: AIMessage['role'] = 'user'): AIMessage => ({ id, chat_id: 1, role, content, tool_calls: '', tool_call_id: '', author: '', created_at: '' })

describe('mergeMessages', () => {
  it('never shows a message twice and keeps the order', () => {
    expect(mergeMessages([msg(1), msg(2)], [msg(2), msg(3)]).map((m) => m.id)).toEqual([1, 2, 3])
    expect(mergeMessages([msg(3)], [msg(1), msg(2)]).map((m) => m.id)).toEqual([1, 2, 3])
    expect(mergeMessages(null, [msg(1)]).map((m) => m.id)).toEqual([1])
  })
})

describe('wasSaved', () => {
  it('ignores the same text sent earlier', () => {
    expect(wasSaved([msg(1, 'да')], 'да', 1)).toBe(false)
    expect(wasSaved([msg(1, 'да'), msg(2, 'да')], 'да', 1)).toBe(true)
    expect(wasSaved([msg(2, 'да', 'assistant')], 'да', 1)).toBe(false)
  })
})

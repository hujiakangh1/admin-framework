import { describe, expect, it } from 'vitest'
import { readEvents } from './eventStream'

// Sends the bytes in parts of the given size.
const stream = (text: string, size: number) => {
  const bytes = new TextEncoder().encode(text)
  return new ReadableStream<Uint8Array>({
    start(controller) {
      for (let at = 0; at < bytes.length; at += size)
        controller.enqueue(bytes.slice(at, at + size))
      controller.close()
    }
  })
}

const read = async (text: string, size = 1000) => {
  const events: [string, unknown][] = []
  await readEvents(stream(text, size), (name, data) =>
    events.push([name, data])
  )
  return events
}

describe('readEvents', () => {
  const text =
    'event: call\ndata: {"title":"查询缺料清单"}\n\n: ping\n\nevent: answer\ndata: {"text":"缺料"}\n\n'
  const events = [
    ['call', { title: '查询缺料清单' }],
    ['answer', { text: '缺料' }]
  ]

  it('joins events and characters that arrive in parts', async () => {
    for (const size of [1, 2, 7, 1000])
      expect(await read(text, size)).toEqual(events)
  })

  it('accepts other line ends and a missing last blank line', async () => {
    expect(await read(text.replace(/\n/g, '\r\n'), 3)).toEqual(events)
    expect(await read(text.trimEnd())).toEqual(events)
  })

  it('leaves out an event that was cut off', async () => {
    expect(await read('event: answer\ndata: {"text":"缺')).toEqual([])
  })
})

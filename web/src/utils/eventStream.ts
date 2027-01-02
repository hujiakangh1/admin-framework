// Reads server-sent events from a response body. Every event has a name and
// JSON data; comments, which keep the connection open, are skipped.
export async function readEvents(
  body: ReadableStream<Uint8Array>,
  onEvent: (name: string, data: unknown) => void
): Promise<void> {
  const reader = body.getReader()
  const decoder = new TextDecoder()
  let waiting = ''

  const take = (block: string) => {
    let name = 'message'
    const data: string[] = []
    for (const line of block.split('\n')) {
      if (line.startsWith('event:')) name = line.slice(6).trim()
      else if (line.startsWith('data:')) data.push(line.slice(5).trim())
    }
    if (!data.length) return
    let value: unknown
    try {
      value = JSON.parse(data.join('\n'))
    } catch {
      return // cut off; the caller notices that the last event is missing
    }
    onEvent(name, value)
  }

  for (;;) {
    const { done, value } = await reader.read()
    waiting += done ? decoder.decode() : decoder.decode(value, { stream: true })
    waiting = waiting.replace(/\r\n/g, '\n')
    const blocks = waiting.split('\n\n')
    waiting = done ? '' : blocks.pop()!
    blocks.forEach(take)
    if (done) return
  }
}

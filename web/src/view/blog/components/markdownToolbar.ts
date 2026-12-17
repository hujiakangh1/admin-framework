export interface TextEdit {
  text: string
  selectionStart: number
  selectionEnd: number
}

/** Wraps the selection (or a placeholder) in inline Markdown syntax. */
export function wrapSelection(
  text: string,
  start: number,
  end: number,
  before: string,
  after = before,
  placeholder = '文本'
): TextEdit {
  const inner = text.slice(start, end) || placeholder
  const selectionStart = start + before.length
  return {
    text: text.slice(0, start) + before + inner + after + text.slice(end),
    selectionStart,
    selectionEnd: selectionStart + inner.length
  }
}

/** Prefixes each line touched by the selection, optionally replacing an existing prefix. */
export function prefixLines(
  text: string,
  start: number,
  end: number,
  prefix: string | ((_index: number) => string),
  replace?: RegExp
): TextEdit {
  const lineStart = text.lastIndexOf('\n', start - 1) + 1
  const nextBreak = text.indexOf('\n', Math.max(end, start))
  const lineEnd = nextBreak === -1 ? text.length : nextBreak
  const block = text
    .slice(lineStart, lineEnd)
    .split('\n')
    .map((line, index) => {
      const value = replace ? line.replace(replace, '') : line
      return (typeof prefix === 'string' ? prefix : prefix(index)) + value
    })
    .join('\n')
  return {
    text: text.slice(0, lineStart) + block + text.slice(lineEnd),
    selectionStart: lineStart + block.length,
    selectionEnd: lineStart + block.length
  }
}

/** Inserts a block element on its own paragraph; `select` is relative to the block. */
export function insertBlock(
  text: string,
  start: number,
  end: number,
  block: string,
  select?: [number, number]
): TextEdit {
  const before = text.slice(0, start)
  const after = text.slice(end)
  const leading =
    !before || before.endsWith('\n\n')
      ? ''
      : before.endsWith('\n')
        ? '\n'
        : '\n\n'
  const trailing = after.startsWith('\n\n')
    ? ''
    : after.startsWith('\n') || !after
      ? '\n'
      : '\n\n'
  const blockStart = before.length + leading.length
  const [from, to] = select || [block.length, block.length]
  return {
    text: before + leading + block + trailing + after,
    selectionStart: blockStart + from,
    selectionEnd: blockStart + to
  }
}

const clamp = (value: number, min: number, max: number) =>
  Math.min(max, Math.max(min, Math.floor(value) || min))

/** Builds an empty GFM table and the range of its first header cell. */
export function buildTable(
  rows: number,
  cols: number
): { markdown: string; select: [number, number] } {
  const columns = clamp(cols, 1, 10)
  const bodyRows = clamp(rows, 1, 50)
  const line = (cells: string[]) => `| ${cells.join(' | ')} |`
  const header = Array.from({ length: columns }, (_, index) => `列${index + 1}`)
  const markdown = [
    line(header),
    line(header.map(() => '---')),
    ...Array.from({ length: bodyRows }, () => line(header.map(() => '')))
  ].join('\n')
  return { markdown, select: [2, 2 + header[0].length] }
}

/** Builds an image reference with escaped alt text and destination. */
export function buildImage(url: string, alt: string): string {
  const label = alt.replace(/[\\[\]]/g, (char) => `\\${char}`)
  const destination = url
    .trim()
    .replace(
      /[\s()<>]/g,
      (char) =>
        `%${char.charCodeAt(0).toString(16).toUpperCase().padStart(2, '0')}`
    )
  return `![${label}](${destination})`
}

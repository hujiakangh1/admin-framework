import fs from 'node:fs'
import path from 'node:path'
import { parse } from '@vue/compiler-sfc'

function toSymbol(source, id, filename) {
  // XML 声明不属于 HTML；等长替换使解析位置仍对应原始 SVG。
  const xml = source.replace(/^\uFEFF?\s*<\?xml[\s\S]*?\?>/i, (text) =>
    ' '.repeat(text.length)
  )
  const wrapper = '<template>'
  const { descriptor, errors } = parse(`${wrapper}${xml}</template>`, {
    filename,
    sourceMap: false,
    templateParseOptions: { comments: true, delimiters: ['\0', '\0'] }
  })
  if (errors.length) {
    throw new Error(`无法解析 SVG ${filename}: ${errors[0].message}`)
  }
  const nodes = descriptor.template?.ast?.children || []
  const elements = nodes.filter((node) => node.type === 1)
  const svg = elements[0]
  if (elements.length !== 1 || svg.tag !== 'svg') {
    throw new Error(`SVG 必须只有一个 svg 根元素: ${filename}`)
  }
  const attributes = svg.props.filter((prop) => prop.type === 6)
  const value = (name) =>
    attributes.find((prop) => prop.name === name)?.value?.content
  const attrs = attributes
    .filter((prop) => !['id', 'width', 'height'].includes(prop.name))
    .map((prop) => prop.loc.source)
  if (!attributes.some((prop) => prop.name === 'viewBox')) {
    attrs.push(`viewBox="0 0 ${value('width') || 0} ${value('height') || 0}"`)
  }
  const escapedId = id.replace(/[&"<>]/g, (char) =>
    ({ '&': '&amp;', '"': '&quot;', '<': '&lt;', '>': '&gt;' })[char]
  )
  // 从最后一个属性后查找标签结尾，避免误截属性值中的 >。
  const start = Math.max(
    svg.loc.start.offset + 4,
    ...svg.props.map((prop) => prop.loc.end.offset)
  ) - wrapper.length
  const openEnd = xml.indexOf('>', start) + 1
  const closeStart = svg.isSelfClosing
    ? openEnd
    : xml.lastIndexOf('</', svg.loc.end.offset - wrapper.length)
  const content = svg.isSelfClosing ? '' : source.slice(openEnd, closeStart)
  const comments = nodes
    .filter((node) => node.type === 3)
    .map((node) => node.loc.source)
    .join('\n')
  return `${comments}<symbol id="${escapedId}" ${attrs.join(' ')}>${content}</symbol>`
}

export function svgBuilder(includes) {
  let root
  let directories
  const contains = (directory, filename) => {
    const relative = path.relative(directory, filename)
    return relative !== '..' && !relative.startsWith(`..${path.sep}`) &&
      !path.isAbsolute(relative)
  }
  const collect = (directory) => {
    if (!fs.existsSync(directory)) return []
    return fs.readdirSync(directory, { withFileTypes: true }).flatMap((entry) => {
      const filename = path.join(directory, entry.name)
      if (entry.isDirectory()) return collect(filename)
      if (!entry.isFile() || !entry.name.endsWith('.svg')) return []
      const relative = path.relative(root, filename).split(path.sep)
      const prefix = relative[0] === 'src' && relative[1] === 'plugin'
        ? `${relative[2]}-`
        : ''
      return [toSymbol(
        fs.readFileSync(filename, 'utf8'),
        prefix + path.basename(filename, '.svg'),
        filename
      )]
    })
  }
  return {
    name: 'local-svg-sprite',
    configResolved(config) {
      root = config.root
      directories = includes.map((directory) => path.resolve(root, directory))
    },
    configureServer(server) {
      server.watcher.add(directories)
      const reload = (_event, filename) => {
        if (filename.endsWith('.svg') &&
          directories.some((directory) => contains(directory, path.resolve(filename)))) {
          server.ws.send({ type: 'full-reload', path: '*' })
        }
      }
      server.watcher.on('all', reload)
      server.httpServer?.once('close', () => server.watcher.off('all', reload))
    },
    transformIndexHtml() {
      /** @type {import('vite').HtmlTagDescriptor[]} */
      const tags = [
        {
          tag: 'svg',
          attrs: {
            xmlns: 'http://www.w3.org/2000/svg',
            'xmlns:xlink': 'http://www.w3.org/1999/xlink',
            'aria-hidden': 'true',
            style: 'position: absolute; width: 0; height: 0'
          },
          children: directories.flatMap(collect).join('\n'),
          injectTo: 'body-prepend'
        }
      ]
      return tags
    }
  }
}

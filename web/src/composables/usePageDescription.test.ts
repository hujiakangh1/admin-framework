import { effectScope, nextTick, ref } from 'vue'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import config from '@/core/config'
import { usePageDescription } from './usePageDescription'

const current = () =>
  document.querySelector('meta[name="description"]')?.getAttribute('content')

describe('Page description', () => {
  beforeEach(() => {
    // The server fills in the article's text when it is opened directly.
    document.head.innerHTML = '<meta name="description" content="打开的文章">'
  })
  afterEach(() => {
    document.head.innerHTML = ''
  })

  it('follows the open article and returns to the site description', async () => {
    const text = ref<string | undefined>()
    const scope = effectScope()
    scope.run(() => usePageDescription(() => text.value))
    expect(current()).toBe('打开的文章')
    text.value = '文章描述'
    await nextTick()
    expect(current()).toBe('文章描述')
    text.value = undefined
    await nextTick()
    expect(current()).toBe(config.blogDescription)
    text.value = '另一篇'
    await nextTick()
    scope.stop()
    expect(current()).toBe(config.blogDescription)
  })

  it('keeps the site description when one article replaces another', async () => {
    const first = effectScope()
    first.run(() => usePageDescription(() => '第一篇'))
    const second = effectScope()
    second.run(() => usePageDescription(() => '第二篇'))
    // Vue mounts the next page before it unmounts the previous one.
    first.stop()
    expect(current()).toBe('第二篇')
    second.stop()
    expect(current()).toBe(config.blogDescription)
  })
})

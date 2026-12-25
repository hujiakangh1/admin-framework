import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Router } from 'vue-router'
import { jumpToAnchor, returnToPrevious } from './publicNavigation'

const router = {
  back: vi.fn(),
  replace: vi.fn(() => Promise.resolve())
} as unknown as Router

function click(target: Element, init: MouseEventInit = {}) {
  const event = new MouseEvent('click', {
    bubbles: true,
    cancelable: true,
    ...init
  })
  target.dispatchEvent(event)
  return event
}

describe('Returning to the previous list', () => {
  beforeEach(() => vi.clearAllMocks())
  afterEach(() => window.history.replaceState(null, '', '/'))
  const back = (init?: MouseEventInit) => {
    let handled = false
    const link = document.createElement('a')
    link.addEventListener('click', (event) => {
      handled = returnToPrevious(event, router, '/articles')
    })
    const event = click(link, init)
    return { handled, prevented: event.defaultPrevented }
  }

  it('goes back when the previous page is that list', () => {
    window.history.replaceState({ back: '/articles' }, '')
    expect(back()).toEqual({ handled: true, prevented: true })
    expect(router.back).toHaveBeenCalledOnce()
  })

  it.each([null, { back: null }, { back: '/' }, { back: '/articles/a-1' }])(
    'opens the list normally when history is %j',
    (state) => {
      window.history.replaceState(state, '')
      expect(back()).toEqual({ handled: false, prevented: false })
      expect(router.back).not.toHaveBeenCalled()
    }
  )

  it('leaves new-tab clicks to the browser', () => {
    window.history.replaceState({ back: '/articles' }, '')
    expect(back({ ctrlKey: true }).handled).toBe(false)
    expect(back({ metaKey: true }).handled).toBe(false)
    expect(router.back).not.toHaveBeenCalled()
  })
})

describe('Jumping to a heading', () => {
  const scrolled = vi.fn()
  beforeEach(() => {
    vi.clearAllMocks()
    document.body.innerHTML =
      '<div id="box"><a href="#第二节"><b>目录</b></a><a href="#%E7%AC%AC%E4%BA%8C%E8%8A%82">正文</a><a href="#none">无</a><a href="#100%">坏</a><a href="/cases">外</a><h2 id="第二节">第二节</h2></div>'
    document.getElementById('第二节')!.scrollIntoView = scrolled
    document
      .getElementById('box')!
      .addEventListener('click', (event) => jumpToAnchor(event, router))
  })
  afterEach(() => {
    document.body.innerHTML = ''
  })

  it.each(['b', 'a:nth-of-type(2)'])(
    'scrolls and keeps the address without a history entry for %s',
    (selector) => {
      const event = click(document.querySelector(selector)!)
      expect(event.defaultPrevented).toBe(true)
      expect(scrolled).toHaveBeenCalledOnce()
      expect(router.replace).toHaveBeenCalledWith({ hash: '#第二节' })
      expect(document.activeElement?.id).toBe('第二节')
    }
  )

  it.each(['[href="#none"]', '[href="#100%"]', '[href="/cases"]', 'h2'])(
    'does not touch clicks on %s',
    (selector) => {
      const target = document.querySelector(selector)!
      // jsdom would try to follow the real link.
      target.addEventListener('click', (event) => event.stopPropagation(), {
        once: true
      })
      const event = new MouseEvent('click', { cancelable: true })
      Object.defineProperty(event, 'target', { value: target })
      jumpToAnchor(event, router)
      expect(event.defaultPrevented).toBe(false)
      expect(router.replace).not.toHaveBeenCalled()
    }
  )

  it('leaves new-tab clicks to the browser', () => {
    const event = new MouseEvent('click', { cancelable: true, ctrlKey: true })
    Object.defineProperty(event, 'target', {
      value: document.querySelector('b')
    })
    jumpToAnchor(event, router)
    expect(event.defaultPrevented).toBe(false)
  })
})

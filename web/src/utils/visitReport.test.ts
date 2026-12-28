import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const record = vi.fn()
vi.mock('@/api/blog/public', () => ({
  recordPublicVisit: (data: unknown) => record(data)
}))

const uuid = /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/

// Every page load starts with fresh module state.
async function loadPage() {
  vi.resetModules()
  return (await import('./visitReport')).reportVisit
}
function setReferrer(value: string) {
  Object.defineProperty(document, 'referrer', { value, configurable: true })
}

describe('visit report', () => {
  beforeEach(() => {
    record.mockReset().mockResolvedValue({ code: 0 })
    window.localStorage.clear()
    setReferrer('')
  })
  afterEach(() => {
    document.cookie = 'x-token=; max-age=0'
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it('keeps one id per browser', async () => {
    ;(await loadPage())('/')
    ;(await loadPage())('/about')
    const [first, second] = record.mock.calls.map(([data]) => data)
    expect(first.visitorId).toMatch(uuid)
    expect(second.visitorId).toBe(first.visitorId)
    expect(first.path).toBe('/')
    expect(second.path).toBe('/about')
  })

  it('keeps one id when storage is unavailable', async () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('denied')
    })
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('denied')
    })
    const report = await loadPage()
    report('/')
    report('/about')
    const [first, second] = record.mock.calls.map(([data]) => data)
    expect(first.visitorId).toMatch(uuid)
    expect(second.visitorId).toBe(first.visitorId)
  })

  it('makes an id without randomUUID, which plain http pages lack', async () => {
    const getRandomValues = crypto.getRandomValues.bind(crypto)
    vi.stubGlobal('crypto', { getRandomValues })
    ;(await loadPage())('/')
    expect(record.mock.calls[0][0].visitorId).toMatch(uuid)
  })

  it('sends only the domain of another site, once per page load', async () => {
    setReferrer('https://www.zhipin.com/web/chat?uid=secret')
    const report = await loadPage()
    report('/')
    report('/about')
    expect(record.mock.calls.map(([data]) => data.referrer)).toEqual([
      'www.zhipin.com',
      ''
    ])
  })

  it('does not count the site itself as a source', async () => {
    setReferrer(`${window.location.origin}/about`)
    ;(await loadPage())('/')
    expect(record.mock.calls[0][0].referrer).toBe('')
  })

  it('passes on the personal link code', async () => {
    const report = await loadPage()
    report('/', 'abcd2345')
    report('/about', ['abcd2345', 'x'])
    report('/cases', undefined)
    expect(record.mock.calls.map(([data]) => data.ref)).toEqual([
      'abcd2345',
      '',
      ''
    ])
  })

  it('never counts a browser that has signed in to the admin', async () => {
    window.localStorage.setItem('token', 'jwt')
    ;(await loadPage())('/')
    window.localStorage.removeItem('token')
    ;(await loadPage())('/')
    expect(record).not.toHaveBeenCalled()

    window.localStorage.clear()
    document.cookie = 'x-token=jwt'
    ;(await loadPage())('/')
    expect(record).not.toHaveBeenCalled()
  })

  it('counts a visitor who only looked at the login page', async () => {
    window.localStorage.setItem('token', '')
    ;(await loadPage())('/')
    expect(record).toHaveBeenCalledTimes(1)
  })

  it('stays silent when the report fails', async () => {
    const unhandled = vi.fn()
    process.on('unhandledRejection', unhandled)
    record.mockRejectedValue(new Error('offline'))
    ;(await loadPage())('/')
    await new Promise((resolve) => setTimeout(resolve, 10))
    process.off('unhandledRejection', unhandled)
    expect(record).toHaveBeenCalledTimes(1)
    expect(unhandled).not.toHaveBeenCalled()
  })
})

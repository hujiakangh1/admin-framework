// Loads now and again intervalMs after each success. A failure stops the
// timer, so a missing permission shows one error instead of one every minute;
// the next successful refresh starts it again. show gets undefined when a load
// failed, and only the newest load counts.
export function createRefresher<T>(
  fetch: () => Promise<T>,
  show: (_result?: T) => void,
  intervalMs: number
) {
  let latest = 0
  let timer: ReturnType<typeof setTimeout> | undefined

  async function refresh() {
    const request = ++latest
    clearTimeout(timer)
    let result: T | undefined
    try {
      result = await fetch()
    } catch {
      result = undefined
    }
    if (request !== latest) return
    if (result !== undefined) timer = setTimeout(refresh, intervalMs)
    show(result)
  }

  function stop() {
    latest++
    clearTimeout(timer)
  }

  return { refresh, stop }
}

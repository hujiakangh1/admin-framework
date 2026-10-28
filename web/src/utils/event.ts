type EventTargetLike = Window | HTMLElement | Document

export function addEventListen(
  target: EventTargetLike,
  event: string,
  handler: EventListenerOrEventListenerObject,
  capture = false
): void {
  if (
    target.addEventListener &&
    typeof target.addEventListener === 'function'
  ) {
    target.addEventListener(event, handler, capture)
  }
}

export function removeEventListen(
  target: EventTargetLike,
  event: string,
  handler: EventListenerOrEventListenerObject,
  capture = false
): void {
  if (
    target.removeEventListener &&
    typeof target.removeEventListener === 'function'
  ) {
    target.removeEventListener(event, handler, capture)
  }
}

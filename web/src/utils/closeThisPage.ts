import { emitter } from '@/utils/bus'

export const closeThisPage = (): void => {
  emitter.emit('closeThisPage')
}

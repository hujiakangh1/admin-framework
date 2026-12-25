import type { SystemType } from '@/types/integration'

// The only target a source system can be mapped to.
export const otherSystem = (system: SystemType): SystemType =>
  system === 'kingdee' ? 'lingxing' : 'kingdee'

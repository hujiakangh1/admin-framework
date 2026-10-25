import { describe, expect, it } from 'vitest'
import { buildScanUploadURL } from './scanUploadUrl'

describe('buildScanUploadURL', () => {
  it('uses the history-mode scan upload path rather than a hash fragment', () => {
    expect(
      buildScanUploadURL('https:', 'admin.example.test', 42, 'user-token', 123456)
    ).toBe('https://admin.example.test/scanUpload?id=42&token=user-token&t=123456')
  })
})

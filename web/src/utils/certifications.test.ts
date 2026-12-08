import { describe, expect, it } from 'vitest'
import {
  publicCertifications,
  featuredCertifications,
  isCertificationExpired
} from './certifications'

const certificate = (name: string, sortOrder = 0, isPublic = true) => ({
  name,
  issuer: '示例机构',
  certificateNumber: '',
  issuedOn: '',
  expiresOn: '',
  imageUrl: '',
  verificationUrl: 'https://example.test/certificate',
  sortOrder,
  isPublic,
  featured: true
})

describe('certification display rules', () => {
  it('filters private records before sorting or choosing homepage features', () => {
    const items = [
      certificate('later', 2),
      certificate('private', -100, false),
      certificate('first', -1),
      certificate('same order', -1),
      { ...certificate('not featured'), featured: false },
      certificate('third'),
      certificate('fourth', 1),
      certificate('fifth', 3)
    ]
    expect(publicCertifications(items).map((item) => item.name)).toEqual([
      'first',
      'same order',
      'not featured',
      'third',
      'fourth',
      'later',
      'fifth'
    ])
    expect(featuredCertifications(items).map((item) => item.name)).toEqual([
      'first',
      'same order',
      'third',
      'fourth'
    ])
    expect(items[0].name).toBe('later')
    expect(publicCertifications(items)[0]).not.toHaveProperty('isPublic')
  })

  it('handles old data and public DTOs which have no private flag', () => {
    expect(publicCertifications(undefined)).toEqual([])
    expect(featuredCertifications(null)).toEqual([])
    const { isPublic: _privateFlag, ...item } = certificate('public DTO')
    expect(publicCertifications([item]).map((entry) => entry.name)).toEqual([
      'public DTO'
    ])
  })

  it('keeps the certificate number on public records', () => {
    const [item] = publicCertifications([
      {
        ...certificate('numbered'),
        certificateNumber: 'CERT-2026-000001'
      }
    ])
    expect(item.certificateNumber).toBe('CERT-2026-000001')
  })

  it('treats the Shanghai expiry day as valid until local midnight', () => {
    expect(
      isCertificationExpired('2026-11-04', new Date('2026-11-04T15:59:59Z'))
    ).toBe(false)
    expect(
      isCertificationExpired('2026-11-04', new Date('2026-11-04T16:00:00Z'))
    ).toBe(true)
    expect(
      isCertificationExpired('2026-11-05', new Date('2026-11-04T16:00:00Z'))
    ).toBe(false)
    expect(isCertificationExpired('', new Date('2026-11-04T16:00:00Z'))).toBe(
      false
    )
    expect(isCertificationExpired('invalid', new Date())).toBe(false)
  })
})

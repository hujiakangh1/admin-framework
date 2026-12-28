// JSON of /integration/alert.
export interface AlertSetting {
  enabled: boolean
  // The address and the secret themselves are never returned.
  hasWebhook: boolean
  hasSecret: boolean
  pageUrl: string
  lastSentAt: string | null
  // Empty after a message got through.
  lastError: string
  lastErrorAt: string | null
}

// An empty webhook keeps the saved one. A new webhook replaces the secret too,
// even with an empty one.
export interface AlertPayload {
  enabled: boolean
  webhook: string
  secret: string
  pageUrl: string
}

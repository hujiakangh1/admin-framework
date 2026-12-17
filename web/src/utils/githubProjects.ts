const shanghaiDate = new Intl.DateTimeFormat('en-CA', {
  timeZone: 'Asia/Shanghai',
  year: 'numeric',
  month: '2-digit',
  day: '2-digit'
})

export function formatCount(value: number): string {
  if (value < 1000) return String(value)
  const thousands = value / 1000
  const rounded =
    thousands >= 10 ? Math.round(thousands) : Math.round(thousands * 10) / 10
  return `${rounded}k`
}

export function formatUpdatedDate(iso: string | null | undefined): string {
  if (!iso) return ''
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return ''
  return shanghaiDate.format(date)
}

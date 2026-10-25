export function buildScanUploadURL(
  protocol: string,
  host: string,
  classID: number,
  token: string,
  timestamp: number
): string {
  const url = new URL(`${protocol}//${host}/scanUpload`)
  url.searchParams.set('id', String(classID))
  url.searchParams.set('token', token)
  url.searchParams.set('t', String(timestamp))
  return url.toString()
}

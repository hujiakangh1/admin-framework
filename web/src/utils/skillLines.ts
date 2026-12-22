export interface SkillLine {
  name: string
  detail: string
}

// Splits "name：detail" lines from the profile text; other lines stay whole.
export function parseSkillLines(text: string): SkillLine[] {
  return text
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean)
    .map((line) => {
      const colon = line.search(/：|:(?!\/\/)/)
      const name = line.slice(0, Math.max(colon, 0)).trim()
      const detail = line.slice(colon + 1).trim()
      return name && detail ? { name, detail } : { name: '', detail: line }
    })
}

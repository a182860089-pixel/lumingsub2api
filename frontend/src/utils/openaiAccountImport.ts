export interface ImportedOpenAIOAuthRecord {
  accessToken: string
  refreshToken?: string
  idToken?: string
  accountId?: string
  email?: string
}

const OPENAI_AUTH_CLAIM = 'https://api.openai.com/auth'
const OPENAI_PROFILE_CLAIM = 'https://api.openai.com/profile'

function decodeJWTSection(section: string): Record<string, any> {
  const normalized = section.replace(/-/g, '+').replace(/_/g, '/')
  const padded = normalized.padEnd(normalized.length + ((4 - (normalized.length % 4)) % 4), '=')

  try {
    const binary = atob(padded)
    const bytes = Uint8Array.from(binary, (char) => char.charCodeAt(0))
    return JSON.parse(new TextDecoder().decode(bytes))
  } catch {
    return {}
  }
}

function decodeJWTPayload(token: string): Record<string, any> {
  const parts = token.split('.')
  if (parts.length !== 3) {
    return {}
  }

  return decodeJWTSection(parts[1])
}

export function extractOpenAIAccountIdFromAccessToken(token: string): string {
  const payload = decodeJWTPayload(token)
  const auth = payload[OPENAI_AUTH_CLAIM]
  const value = auth && typeof auth === 'object' ? auth.chatgpt_account_id : ''
  return typeof value === 'string' ? value.trim() : ''
}

export function extractOpenAIEmailFromAccessToken(token: string): string {
  const payload = decodeJWTPayload(token)
  const profile = payload[OPENAI_PROFILE_CLAIM]
  const value = profile && typeof profile === 'object' ? profile.email : ''
  return typeof value === 'string' ? value.trim() : ''
}

function parseCSV(input: string): string[][] {
  const text = input.replace(/^\uFEFF/, '')
  if (!text.trim()) {
    return []
  }

  const rows: string[][] = []
  let row: string[] = []
  let field = ''
  let inQuotes = false

  for (let index = 0; index < text.length; index++) {
    const char = text[index]

    if (char === '"') {
      if (inQuotes && text[index + 1] === '"') {
        field += '"'
        index++
      } else {
        inQuotes = !inQuotes
      }
      continue
    }

    if (!inQuotes && char === ',') {
      row.push(field)
      field = ''
      continue
    }

    if (!inQuotes && (char === '\n' || char === '\r')) {
      if (char === '\r' && text[index + 1] === '\n') {
        index++
      }

      row.push(field)
      if (row.some((value) => value !== '')) {
        rows.push(row)
      }
      row = []
      field = ''
      continue
    }

    field += char
  }

  row.push(field)
  if (row.some((value) => value !== '')) {
    rows.push(row)
  }

  return rows
}

function normalizeHeader(header: string): string {
  return header.trim().toLowerCase()
}

function buildCSVImportRecords(rows: string[][]): ImportedOpenAIOAuthRecord[] {
  if (rows.length < 2) {
    return []
  }

  const headers = rows[0].map(normalizeHeader)
  if (!headers.includes('access_token')) {
    return []
  }

  const items: ImportedOpenAIOAuthRecord[] = []
  for (const row of rows.slice(1)) {
    const record = headers.reduce<Record<string, string>>((acc, header, index) => {
      acc[header] = (row[index] || '').trim()
      return acc
    }, {})

    const accessToken = record.access_token
    if (!accessToken) {
      continue
    }

    const refreshToken = record.refresh_token || record.openai_refresh_token || ''
    const accountId = record.account_id || extractOpenAIAccountIdFromAccessToken(accessToken)
    const email = record.email || extractOpenAIEmailFromAccessToken(accessToken)

    items.push({
      accessToken,
      refreshToken: refreshToken || undefined,
      idToken: record.id_token || undefined,
      accountId: accountId || undefined,
      email: email || undefined,
    })
  }

  return items
}

export function parseOpenAIOAuthImportInput(input: string): ImportedOpenAIOAuthRecord[] {
  const text = input.replace(/^\uFEFF/, '').trim()
  if (!text) {
    return []
  }

  const csvRecords = buildCSVImportRecords(parseCSV(text))
  if (csvRecords.length > 0) {
    return csvRecords
  }

  return text
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line.length > 0)
    .map((accessToken) => ({
      accessToken,
      accountId: extractOpenAIAccountIdFromAccessToken(accessToken) || undefined,
      email: extractOpenAIEmailFromAccessToken(accessToken) || undefined,
    }))
}

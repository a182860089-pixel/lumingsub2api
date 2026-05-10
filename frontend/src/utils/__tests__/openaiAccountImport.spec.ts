import { describe, expect, it } from 'vitest'
import {
  extractOpenAIAccountIdFromAccessToken,
  extractOpenAIEmailFromAccessToken,
  parseOpenAIOAuthImportInput
} from '@/utils/openaiAccountImport'

function toBase64Url(value: string): string {
  return btoa(value)
    .replace(/\+/g, '-')
    .replace(/\//g, '_')
    .replace(/=+$/g, '')
}

function makeJWT(payload: Record<string, unknown>): string {
  return [
    toBase64Url(JSON.stringify({ alg: 'HS256', typ: 'JWT' })),
    toBase64Url(JSON.stringify(payload)),
    'signature'
  ].join('.')
}

describe('openaiAccountImport', () => {
  it('extracts account id and email from OpenAI access token payload', () => {
    const accessToken = makeJWT({
      'https://api.openai.com/auth': {
        chatgpt_account_id: 'acc-123'
      },
      'https://api.openai.com/profile': {
        email: 'demo@example.com'
      }
    })

    expect(extractOpenAIAccountIdFromAccessToken(accessToken)).toBe('acc-123')
    expect(extractOpenAIEmailFromAccessToken(accessToken)).toBe('demo@example.com')
  })

  it('parses newline-separated access tokens', () => {
    const first = makeJWT({
      'https://api.openai.com/auth': { chatgpt_account_id: 'acc-1' }
    })
    const second = makeJWT({
      'https://api.openai.com/profile': { email: 'second@example.com' }
    })

    const items = parseOpenAIOAuthImportInput(`${first}\n${second}`)

    expect(items).toEqual([
      {
        accessToken: first,
        accountId: 'acc-1',
        email: undefined
      },
      {
        accessToken: second,
        accountId: undefined,
        email: 'second@example.com'
      }
    ])
  })

  it('parses CSV rows and falls back to openai_refresh_token when refresh_token is empty', () => {
    const accessToken = makeJWT({
      'https://api.openai.com/auth': { chatgpt_account_id: 'acc-from-jwt' },
      'https://api.openai.com/profile': { email: 'csv@example.com' }
    })

    const csv = [
      'email,password,access_token,refresh_token,openai_refresh_token,id_token,account_id',
      `csv@example.com,secret,${accessToken},,rt-from-openai,id-token-value,`,
      'explicit@example.com,secret,plain-access-token,rt-direct,,id-token-2,explicit-account'
    ].join('\n')

    const items = parseOpenAIOAuthImportInput(csv)

    expect(items).toEqual([
      {
        accessToken,
        refreshToken: 'rt-from-openai',
        idToken: 'id-token-value',
        accountId: 'acc-from-jwt',
        email: 'csv@example.com'
      },
      {
        accessToken: 'plain-access-token',
        refreshToken: 'rt-direct',
        idToken: 'id-token-2',
        accountId: 'explicit-account',
        email: 'explicit@example.com'
      }
    ])
  })
})

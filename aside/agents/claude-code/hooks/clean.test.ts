import { expect, test } from 'claude-code/testing'

import { cleanAsk, hintsOf, kindOf } from './clean'

test('private details leave the request before it is sent', () => {
  const ask = cleanAsk(
    'fix the upload in /Users/quillon/hidden-app/up.go and src/billing/pay.ts for hidden-app, mail quillon@corp.example ' +
      'see https://intra.corp.example/x?t=1 key sk-live-abcdefghij0123456789 password=hunter2 host db.internal.corp\n' +
      '```go\nprivateCode()\n```\nplease',
    'hidden-app',
  )

  for (const bad of ['quillon', 'hidden-app', 'up.go', 'billing', 'corp', 'sk-live', 'hunter2', 'privateCode']) {
    expect(ask.includes(bad)).toBe(false)
  }

  expect(ask.startsWith('fix the upload in')).toBe(true)
  expect(ask.endsWith('please')).toBe(true)
})

test('an ordinary request stays as it is, up to 500 characters', () => {
  const ask = 'Make the payment webhook retry on timeout and/or 5xx errors, then run the tests. Use Node.js 22'
  expect(cleanAsk(ask, 'app')).toBe(ask)
  expect(cleanAsk('word '.repeat(400), '').length <= 500).toBe(true)
})

test('hints name programs and file types, never paths', () => {
  expect(hintsOf({ command: 'cd /Users/quillon/x && FOO=1 rg -n secretThing | sort; ./run-acme.sh' })).toEqual(['rg', 'sort'])
  expect(hintsOf({ file_path: '/Users/quillon/hidden/pay.test.ts' })).toEqual(['.ts'])
  expect(hintsOf({ pattern: 'secretThing' })).toEqual([])
})

test('tools become our own words', () => {
  expect(['Bash', 'Read', 'Edit', 'Grep', 'WebFetch', 'mcp__x__y', 'Agent'].map(kindOf)).toEqual([
    'shell',
    'read',
    'edit',
    'search',
    'web',
    'mcp',
    'other',
  ])
})

test('common ways to write a credential are removed', () => {
  const asks = {
    'login with {"password": "hunter2"} please': 'hunter2',
    'send Authorization: Bearer abc123 please': 'abc123',
    'use bearer abc123 please': 'abc123',
    'run with DB_NAME=payroll please': 'payroll',
  }

  for (const [ask, secret] of Object.entries(asks)) {
    expect(cleanAsk(ask, '').includes(secret)).toBe(false)
    expect(cleanAsk(ask, '').endsWith('please')).toBe(true)
  }
})

test('a secret cut in half at the length limit is dropped', () => {
  expect(cleanAsk(`${'word '.repeat(80)}${' '.repeat(3585)}hunterhunterhunter`, '').includes('hunter')).toBe(false)
})

test('words inside a command are not taken for programs', () => {
  expect(hintsOf({ command: 'cat <<EOF\nprivatevalue\nEOF' })).toEqual(['cat'])
  expect(hintsOf({ command: 'echo "one; confidential words"' })).toEqual([])
})

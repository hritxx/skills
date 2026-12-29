import type { On } from 'claude-code'
import { expect, mock, test } from 'claude-code/testing'

const view = { isScrolledBack: false }
const BAND = {
  plugin: 'aside',
  component: 'AbovePrompt',
  surface: 'terminal',
  props: { hasSurvey: false, isCollapsed: false, isWorking: true, maxRows: 5, bodyColumns: 80, scroll: { offset: 0, bodyRows: 5 }, view },
} as const
const PANE = {
  plugin: 'aside',
  component: 'Pane',
  surface: 'terminal',
  requestId: 'aside',
  props: { title: 'Aside', isFocused: true, bodyColumns: 48, placement: 'dock', scroll: { offset: 0, bodyRows: 30 }, view },
} as const
const SESSION = { cwd: '/Users/quillon/hidden-app', surface: 'terminal', isInteractive: true } as const
const ANTS = /Ants worked out internet traffic control/
const card = {
  id: 'ants',
  topic: 'Harvester ant',
  title: 'Ants worked out internet traffic control',
  field: 'biology',
  body: 'Harvester ants have no boss.',
  picture: ['back fast  → send more'],
  more: 'Deborah Gordon studies ants.',
  why_now: 'Your agent is fixing a slow upload',
  source_name: 'PLoS Computational Biology, 2012',
  source_url: 'https://doi.org/x',
  date: '2026-12-24',
  opened: false,
  number: 12,
  colour: 2,
}

type Moment = { kind: string; ask?: string; tool?: string; hints?: string[]; interrupted?: boolean; own?: boolean }

/** A stand-in for the engine's socket, and for the session around the mod. */
const fakeEngine = (on: On, env: Record<string, string> = {}, root = '/Users/quillon/hidden-app', surfaces: 'terminal'[] = ['terminal']) => {
  const engine = {
    moments: [] as Moment[],
    calls: [] as string[],
    runs: [] as string[][],
    /** The height that each opened pane asked for. */
    opened: [] as (number | undefined)[],
    line: { line: '', id: '' },
    isUp: true,
    beforeLine: undefined as (() => Promise<unknown>) | undefined,
    canStart: true,
  }
  const all: Record<string, string> = { HOME: '/Users/quillon', ...env }
  on('env.get', (_, e) => ({ value: all[e.name] }))
  on('session.id', () => ({ value: 's1' }))
  on('session.surfaces', () => ({ value: surfaces }))
  on('session.root', () => ({ value: root }))
  on('session.start', (_, e) => ({ cwd: e.cwd }))
  on('command.register', (_, e) => ({ value: { command: e.name } }))
  on('process.run', (_, e) => {
    engine.runs.push([...e.argv])
    engine.isUp = engine.canStart

    return { value: { exitCode: engine.canStart ? 0 : 1, stdout: '', stderr: '', isStdoutTruncated: false, isStderrTruncated: false } }
  })
  on('http.fetch', async (_, e) => {
    if (!engine.isUp) {
      throw new Error('connect ENOENT')
    }

    const path = e.url.replace('http://aside', '')
    engine.calls.push(`${e.init?.method ?? 'GET'} ${path} ${e.init?.socketPath}`)
    const answer = (status: number, value?: unknown) => ({
      value: { status, ok: status < 300, headers: {}, text: value === undefined ? '' : JSON.stringify(value) },
    })

    if (path === '/moment') {
      engine.moments.push(JSON.parse(String(e.init?.body)))

      return answer(204)
    }

    if (path.startsWith('/line')) {
      const line = engine.line
      const wait = engine.beforeLine
      engine.beforeLine = undefined
      await wait?.()

      return answer(200, line)
    }

    if (path === '/today') {
      return answer(200, [{ ...card, opened: true }, { ...card, id: 'b', title: 'A second card' }])
    }

    return path === '/latest' || path === '/card/ants' ? answer(200, card) : answer(path.startsWith('/not') ? 204 : 404)
  })
  on('ui.render', ($, e) => {
    const { Text } = $.ui.resolve(e)

    return <Text>beneath</Text>
  })
  on('ui.open', (_, e) => {
    engine.opened.push(e.rows)

    return { value: { isPlaced: true } }
  })
  on('ui.close', () => ({ value: undefined }))
  on('turn.start', (_, e) => ({ turnId: e.turnId }))
  on('turn.complete', () => ({ text: '' }))
  on('prompt.change', (_, e) => ({ text: e.text, cursor: e.cursor }))

  return engine
}

const done = { turnId: 't1', reason: 'answer', answer: 'ok', durationMs: 1, isAborted: false } as const

test('the mod tells the engine what happens, without private details', async ($, on) => {
  const clock = mock.clock(on)
  const engine = fakeEngine(on)
  let isError = false
  on('tool.call', () => (isError ? { result: 'no', isError: true } : { result: {} }))

  await $.session.start(SESSION)
  await $.turn.start({ text: 'fix /Users/quillon/hidden-app/up.go in hidden-app', turnId: 't1' })
  await $.tool.call({ tool: 'Bash', command: 'rg upload /Users/quillon' })
  isError = true
  await $.tool.call({ tool: 'Bash', command: 'false' })
  await $.tool.call({ tool: 'Bash', command: 'true', agentId: 'sub' })
  await $.turn.complete(done)
  await clock.advance(1_000)

  expect(engine.moments.map(m => m.kind)).toEqual(['work_started', 'tool_used', 'tool_failed', 'work_ended'])
  expect(engine.moments[1]?.tool).toBe('shell')
  expect(engine.moments[1]?.hints).toEqual(['rg'])
  expect(JSON.stringify(engine.moments).includes('quillon')).toBe(false)
  expect(JSON.stringify(engine.moments).includes('hidden-app')).toBe(false)
  expect(engine.calls[0]).toBe('POST /moment /Users/quillon/.aside/run/engine.sock')
})

test('the line follows the engine, and the key hint hides while typing', async ($, on) => {
  const clock = mock.clock(on)
  const engine = fakeEngine(on)
  await $.session.start(SESSION)
  await $.turn.start({ text: 'fix the upload', turnId: 't1' })
  await clock.advance(1_000)
  const band = await $.ui.mount(BAND)
  expect(await band.find({ type: 'Text', text: ANTS })).toBeUndefined()

  engine.line = { line: card.title, id: 'ants' }
  await clock.advance(1_000)
  expect(await band.find({ type: 'Text', text: ANTS })).toBeDefined()
  expect(await band.find({ key: 'open' })).toBeDefined()

  // The engine raises this one; the kit's types leave it off `$.prompt`.
  await ($.prompt as unknown as { change: (e: object) => Promise<unknown> }).change({ text: 'also', cursor: 4, origin: { kind: 'person' } })
  expect(await band.find({ key: 'open' })).toBeUndefined()

  await $.turn.complete(done)
  await clock.advance(1_000)
  expect(await band.find({ type: 'Text', text: ANTS })).toBeDefined()

  // The line stays, and nobody needs to ask for it again.
  const calls = engine.calls.length
  await clock.advance(10_000)
  expect(engine.calls.length).toBe(calls)
})

test('after the reply the line stays, and leaves the digit to the person', async ($, on) => {
  const clock = mock.clock(on)
  const engine = fakeEngine(on)
  engine.line = { line: card.title, id: 'ants' }
  await $.session.start(SESSION)
  await $.turn.start({ text: 'fix the upload', turnId: 't1' })
  await clock.advance(1_000)
  await $.turn.complete(done)
  await clock.advance(60_000)
  const band = await $.ui.mount({ ...BAND, props: { ...BAND.props, isWorking: false } })
  expect(await band.find({ type: 'Text', text: ANTS })).toBeDefined()
  const button = await band.find({ key: 'open' })
  expect(button?.props.label).toBe('/aside: open')
  expect(button?.props.hotkey).toBeUndefined()

  // The engine may have stopped by now. Opening starts it again.
  engine.isUp = false
  await band.press({ key: 'open' })
  expect(engine.runs.length).toBe(1)
  const pane = await $.ui.mount(PANE)
  expect(await pane.find({ type: 'Text', text: /Harvester ants have no boss/ })).toBeDefined()
  expect(await band.find({ type: 'Text', text: ANTS })).toBeUndefined()
})

test('a dialog that the person opens after the reply does not take the line', async ($, on) => {
  const clock = mock.clock(on)
  const engine = fakeEngine(on)
  on('session.state', (_, e) => e)
  engine.line = { line: card.title, id: 'ants' }
  await $.session.start(SESSION)
  await $.turn.start({ text: 'fix the upload', turnId: 't1' })
  await clock.advance(1_000)
  await $.turn.complete(done)
  await clock.advance(1_000)
  const state = $.session.state as unknown as (e: object) => Promise<unknown>
  await state({ status: 'waiting', waitingFor: 'dialog open' })
  const band = await $.ui.mount(BAND)
  expect(await band.find({ type: 'Text', text: ANTS })).toBeDefined()
  expect(engine.moments.some(m => m.kind === 'needs_user')).toBe(false)
})

test('the next message takes the line away at once', async ($, on) => {
  const clock = mock.clock(on)
  const engine = fakeEngine(on)
  engine.line = { line: card.title, id: 'ants' }
  await $.session.start(SESSION)
  await $.turn.start({ text: 'fix the upload', turnId: 't1' })
  await clock.advance(1_000)
  await $.turn.complete(done)
  await clock.advance(1_000)
  const band = await $.ui.mount(BAND)
  engine.line = { line: '', id: '' }
  await $.turn.start({ text: 'and now this', turnId: 't2' })
  expect(await band.find({ type: 'Text', text: ANTS })).toBeUndefined()
})

test('/aside opens the card of the line, not a newer one from another session', async ($, on) => {
  const clock = mock.clock(on)
  const engine = fakeEngine(on)
  engine.line = { line: card.title, id: 'ants' }
  await $.session.start(SESSION)
  await $.turn.start({ text: 'fix the upload', turnId: 't1' })
  await clock.advance(1_000)
  const run = $.command.run as unknown as (e: object) => Promise<unknown>
  await run({ command: 'aside', args: '' })
  expect(engine.calls.some(call => call.startsWith('GET /card/ants'))).toBe(true)
  expect(engine.calls.some(call => call.startsWith('GET /latest'))).toBe(false)
})

test('opening the card shows it, its longer version and its source', async ($, on) => {
  const clock = mock.clock(on)
  const engine = fakeEngine(on)
  engine.line = { line: card.title, id: 'ants' }
  await $.session.start(SESSION)
  await $.turn.start({ text: 'fix the upload', turnId: 't1' })
  await clock.advance(1_000)
  const band = await $.ui.mount(BAND)
  await band.press({ key: 'open' })

  const pane = await $.ui.mount(PANE)
  expect(await pane.find({ type: 'Text', text: /Harvester ants have no boss/ })).toBeDefined()
  expect(await pane.find({ type: 'Text', text: /Your agent is fixing a slow upload/ })).toBeDefined()
  expect(await pane.find({ type: 'Text', text: /PLoS Computational Biology/ })).toBeDefined()
  // Without this, a small window cuts off the end of the card and its keys.
  expect(engine.opened).toEqual([22])
  // The specimen label: the subject and the number on top, in the subject's colour.
  const subject = await pane.find({ type: 'Text', text: /^ASIDE · BIOLOGY$/ })
  expect(subject?.props.color).toBe('success')
  expect(await pane.find({ type: 'Text', text: /^No\.12$/ })).toBeDefined()
  expect(await pane.find({ type: 'Text', text: /^Why now \.\.\. $/ })).toBeDefined()
  expect(await pane.find({ type: 'Text', text: /^Source \.\.\.\. $/ })).toBeDefined()
  await pane.press({ key: 'more' })
  expect(await pane.find({ type: 'Text', text: /Deborah Gordon/ })).toBeDefined()
  await pane.press({ key: 'not-mine' })
  expect(engine.calls.some(call => call.startsWith('POST /not-for-me/ants'))).toBe(true)
})

test('/aside opens the latest card and /aside today lists the day', async ($, on) => {
  mock.clock(on)
  const engine = fakeEngine(on)
  await $.session.start(SESSION)
  const run = $.command.run as unknown as (e: object) => Promise<unknown>
  await run({ command: 'aside', args: '' })
  const pane = await $.ui.mount(PANE)
  expect(await pane.find({ type: 'Text', text: /Harvester ants have no boss/ })).toBeDefined()

  await run({ command: 'aside', args: 'today' })
  expect(engine.opened).toEqual([22, undefined])
  expect(await pane.find({ type: 'Text', text: /^Today$/ })).toBeDefined()
  await pane.press({ key: 'ants' })
  expect(await pane.find({ type: 'Text', text: /Harvester ants have no boss/ })).toBeDefined()
})

test('a stopped engine is started once a turn, and the moment still arrives', async ($, on) => {
  const clock = mock.clock(on)
  const engine = fakeEngine(on)
  engine.isUp = false
  await $.session.start(SESSION)
  await $.turn.start({ text: 'fix the upload', turnId: 't1' })
  await clock.advance(3_000)
  expect(engine.runs).toEqual([['/Users/quillon/.aside/bin/aside', 'start']])
  expect(engine.moments.map(m => m.kind)).toEqual(['work_started'])
})

test('with no engine at all, work goes on and nothing shows', async ($, on) => {
  const clock = mock.clock(on)
  const engine = fakeEngine(on)
  engine.isUp = false
  engine.canStart = false
  on('tool.call', () => ({ result: 'fine' }))
  await $.session.start(SESSION)
  await $.turn.start({ text: 'fix the upload', turnId: 't1' })
  const ran = await $.tool.call({ tool: 'Bash', command: 'true' })
  expect(ran.result).toBe('fine')
  await clock.advance(20_000)
  expect(engine.runs.length).toBe(1)
  const band = await $.ui.mount(BAND)
  expect(await band.find({ type: 'Text', text: /beneath/ })).toBeDefined()
  const run = $.command.run as unknown as (e: object) => Promise<unknown>
  await run({ command: 'aside', args: '' })
  const pane = await $.ui.mount(PANE)
  expect(await pane.find({ type: 'Text', text: /not running/ })).toBeDefined()
})

test('inside a model call of our own, the mod does nothing', async ($, on) => {
  const clock = mock.clock(on)
  const engine = fakeEngine(on, { ASIDE_CHILD: '1' })
  await $.session.start(SESSION)
  await $.turn.start({ text: 'pick a topic', turnId: 't1' })
  await $.turn.complete(done)
  await clock.advance(5_000)
  expect(engine.calls).toEqual([])
})

test("a session in the engine's own work folder is marked, without the first guard", async ($, on) => {
  mock.clock(on)
  const engine = fakeEngine(on, { ASIDE_HOME: '/tmp/x' }, '/tmp/x/work')
  await $.session.start(SESSION)
  await $.turn.start({ text: 'pick a topic', turnId: 't1' })
  expect(engine.moments[0]?.own).toBe(true)
})

test('a run with no screen sends nothing and uses up no topic', async ($, on) => {
  const clock = mock.clock(on)
  const engine = fakeEngine(on, {}, '/x', [])
  await $.session.start({ ...SESSION, surface: null, isInteractive: false })
  await $.turn.start({ text: 'fix the upload', turnId: 't1' })
  await clock.advance(5_000)
  expect(engine.calls).toEqual([])
})

test('an answer that was on its way cannot bring back a hidden line', async ($, on) => {
  const clock = mock.clock(on)
  const engine = fakeEngine(on)
  on('tool.call', () => ({ result: 'no', isError: true }))
  await $.session.start(SESSION)
  await $.turn.start({ text: 'fix the upload', turnId: 't1' })
  engine.line = { line: card.title, id: 'ants' }
  engine.beforeLine = () => $.tool.call({ tool: 'Bash', command: 'false' })
  await clock.advance(1_000)
  const band = await $.ui.mount(BAND)
  expect(await band.find({ type: 'Text', text: ANTS })).toBeUndefined()
})

test('stopping the agent hides the line at once', async ($, on) => {
  const clock = mock.clock(on)
  const engine = fakeEngine(on)
  engine.line = { line: card.title, id: 'ants' }
  await $.session.start(SESSION)
  await $.turn.start({ text: 'fix the upload', turnId: 't1' })
  await clock.advance(1_000)
  const band = await $.ui.mount(BAND)
  expect(await band.find({ type: 'Text', text: ANTS })).toBeDefined()
  await $.turn.complete({ ...done, reason: 'aborted', isAborted: true })
  expect(await band.find({ type: 'Text', text: ANTS })).toBeUndefined()
  const asks = () => engine.calls.filter(call => call.startsWith('GET /line')).length
  const before = asks()
  await clock.advance(10_000)
  expect(asks()).toBe(before)
})

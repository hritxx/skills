import { atom, read, update } from 'claude-code'
import type { Register } from 'claude-code'

import type { Card, Line } from '../types'
import { cleanAsk, hintsOf, kindOf } from './clean'

// This file senses and draws. Every rule, such as when a line may show, is in
// the engine.
const PANE = 'aside'
const ASK_MS = 1_000
const EMPTY = 'Nothing yet. Cards appear while your agent works.'
const NO_ENGINE = 'The Aside engine is not running. To see why, run: ~/.aside/bin/aside doctor'

// One for each colour of a subject. They are the theme's own, so they fit a light
// and a dark one. The first is for a card without a subject.
const SHADES = ['inactive', 'suggestion', 'success', 'warning', 'merged', 'planMode'] as const
const WIDEST = 54
// Enough for most cards. A small window gives fewer, and then the card scrolls.
const CARD_ROWS = 22

const line = atom({ plugin: 'aside', key: 'line' } as const, null)
const open = atom({ plugin: 'aside', key: 'open' } as const, null)
const isMore = atom({ plugin: 'aside', key: 'isMore' } as const, false)
const today = atom({ plugin: 'aside', key: 'today' } as const, [])
const note = atom({ plugin: 'aside', key: 'note' } as const, EMPTY)
const isTyping = atom({ plugin: 'aside', key: 'isTyping' } as const, false)

type Moment = {
  kind: 'work_started' | 'tool_used' | 'tool_failed' | 'needs_user' | 'work_ended'
  key?: string
  ask?: string
  tool?: string
  hints?: string[]
  interrupted?: boolean
}
type Answer = { status: number; text: string }

export const register: Register = on => {
  // Set when a session starts. While they are missing, the mod does nothing.
  let call: ((method: 'GET' | 'POST', path: string, body?: string) => Promise<Answer | null>) | undefined
  let tell: ((moment: Moment) => Promise<void>) | undefined
  let project = ''
  let session = ''
  let isWorking = false
  let mayStart = true
  let isAsking = false
  // False while no screen shows this session, such as in a scripted run.
  let isDrawn = false
  // True once the engine knows that the work has ended, so one more ask is enough.
  let isEndHeard = false
  // Goes up when the line must go away, so that an older answer cannot bring it back.
  let round = 0
  let timer: { cancel: () => void } | undefined

  on('session.start', async ($, e, next) => {
    // A model call of our own. Without this stop, each one would start another.
    if ((await $.env.get('ASIDE_CHILD')) !== undefined) {
      return next(e)
    }

    const home = (await $.env.get('ASIDE_HOME')) ?? `${await $.env.get('HOME')}/.aside`
    const root = await $.session.root()
    const own = root === `${home}/work` || root.startsWith(`${home}/work/`)
    project = root.split('/').pop() ?? ''
    session = await $.session.id()

    const send = async (method: 'GET' | 'POST', path: string, body?: string) => {
      try {
        return await $.http.fetch(`http://aside${path}`, { method, body, socketPath: `${home}/run/engine.sock`, timeoutMs: 3_000 })
      } catch {
        return null
      }
    }

    call = async (method, path, body) => {
      const answer = await send(method, path, body)

      if (answer !== null || !mayStart) {
        return answer
      }

      mayStart = false

      try {
        await $.process.run([`${home}/bin/aside`, 'start'], { timeoutMs: 5_000 })
      } catch {
        return null
      }

      return send(method, path, body)
    }

    // One after the other, so that the engine hears them in order.
    let last: Promise<unknown> = Promise.resolve()

    tell = moment => {
      const body = JSON.stringify({ v: 1, agent: 'claude-code', session, own, ...moment })
      const sent = last.then(async () => {
        await call?.('POST', '/moment', body)
      })
      last = sent

      return sent
    }

    await $.command.register({
      name: 'aside',
      description: 'Open the latest Aside card, or list today with: /aside today',
      argumentHint: '[today]',
      immediate: true,
    })

    return next(e)
  })

  on('turn.start', async ($, e, next) => {
    if (e.agentId === undefined) {
      isDrawn = (await $.session.surfaces()).length > 0
    }

    if (e.agentId === undefined && tell && isDrawn) {
      round += 1
      isWorking = true
      mayStart = true
      isEndHeard = false
      await update($, line, () => null)
      void tell({ kind: 'work_started', key: `${e.turnId}:start`, ask: cleanAsk(e.text, project) })
      timer?.cancel()
      const mine = $.clock.every(ASK_MS, async () => {
        if (isAsking) {
          return
        }

        isAsking = true
        const asked = round
        const isLast = isEndHeard

        try {
          const answer = await call?.('GET', `/line?surface=native&session=${encodeURIComponent(session)}`)

          if (asked !== round || answer?.status !== 200) {
            return
          }

          const found = JSON.parse(answer.text) as Line
          const shown = found.line ? found : null

          if ((await read($, line))?.id !== shown?.id) {
            await update($, line, () => shown)
          }
        } finally {
          isAsking = false

          // The line stays, but asking on and on would keep an idle engine alive.
          if (isLast) {
            mine.cancel()
          }
        }
      })
      timer = mine
    }

    return next(e)
  })

  on('turn.complete', async ($, e, next) => {
    if (e.agentId === undefined && tell && isDrawn) {
      isWorking = false

      if (e.isAborted) {
        round += 1
        timer?.cancel()
        await update($, line, () => null)
      }

      const ended = timer
      void tell({ kind: 'work_ended', key: `${e.turnId}:end`, interrupted: e.isAborted }).then(() => {
        // Not if the next turn has started by now.
        isEndHeard ||= timer === ended
      })
    }

    return next(e)
  })

  on('tool.call', async ($, e, next) => {
    const ran = await next(e)

    if (e.agentId === undefined && tell && isDrawn) {
      const isBad = ran.deny !== undefined || ran.isError === true

      if (isBad) {
        round += 1
        await update($, line, () => null)
      }

      void tell({ kind: isBad ? 'tool_failed' : 'tool_used', tool: kindOf(e.tool), hints: hintsOf(e) })
    }

    return ran
  }).catch(($, e, next) => next(e))

  on('session.state', async ($, e, next) => {
    // Between turns it is a dialog that the person opened, not a question.
    if (e.status === 'waiting' && isWorking && tell && isDrawn) {
      round += 1
      await update($, line, () => null)
      void tell({ kind: 'needs_user' })
    }

    return next(e)
  })

  on('prompt.change', async ($, e, next) => {
    await update($, isTyping, () => e.text.length > 0)

    return next(e)
  })

  on('command.run', { command: 'aside' }, async ($, e) => {
    const isList = e.args?.trim() === 'today'
    mayStart = true
    const shown = await read($, line)
    const answer = await call?.('GET', isList ? '/today' : shown ? `/card/${encodeURIComponent(shown.id)}` : '/latest')
    const found = answer?.status === 200 ? JSON.parse(answer.text) : null
    await update($, open, () => (isList ? null : (found as Card | null)))
    await update($, today, () => (isList && found ? (found as Card[]) : []))
    await update($, note, () => (answer ? EMPTY : NO_ENGINE))
    await update($, isMore, () => false)
    await $.ui.open({ id: PANE, title: 'Aside', focus: true, closeOnEscape: true, rows: isList ? undefined : CARD_ROWS })

    if (!isList && found) {
      round += 1
      await update($, line, () => null)
    }

    return { text: '' }
  })

  on('ui.render', { component: 'AbovePrompt' }, async ($, e, next) => {
    const now = await read($, line)

    if (!now || e.props.hasSurvey) {
      return next(e)
    }

    const { Box, Button, Text } = $.ui.resolve(e)
    // The digit only works at an empty prompt, so the hint shows only then.
    const typing = await read($, isTyping)
    // After the reply the person may want to answer the agent with a 1.
    const isBusy = e.props.isWorking

    return (
      <Box gap={2}>
        <Text wrap="truncate-end">
          <Text color="suggestion">◆ </Text>
          {now.line}
        </Text>
        {!typing && (
          <Button
            key="open"
            label={isBusy ? 'open' : '/aside: open'}
            hotkey={isBusy ? '1' : undefined}
            plain
            dimColor
            onPress={async () => {
              // The engine may have stopped since the reply.
              mayStart = true
              const answer = await call?.('GET', `/card/${encodeURIComponent(now.id)}`)

              if (answer?.status !== 200) {
                return
              }

              await update($, open, () => JSON.parse(answer.text) as Card)
              await update($, isMore, () => false)
              await $.ui.open({ id: PANE, title: 'Aside', focus: true, closeOnEscape: true, rows: CARD_ROWS })
              round += 1
              await update($, line, () => null)
            }}
          />
        )}
      </Box>
    )
  })

  on('ui.render', { component: 'Pane', requestId: PANE }, async ($, e) => {
    const { Box, Button, Text } = $.ui.resolve(e)
    const card = await read($, open)

    if (!card) {
      const cards = await read($, today)

      return (
        <Box flexDirection="column" gap={1} paddingX={1}>
          <Text weight="semibold">Today</Text>
          {cards.length === 0 && <Text dimColor>{await read($, note)}</Text>}
          <Box flexDirection="column">
            {cards.map((item, index) => (
              <Button
                key={item.id}
                label={`${item.opened ? '◆' : '◇'} ${item.title}`}
                hotkey={index < 9 ? String(index + 1) : undefined}
                plain
                onPress={async () => {
                  await call?.('GET', `/card/${encodeURIComponent(item.id)}`)
                  await update($, open, () => item)

                  if ((await read($, line))?.id === item.id) {
                    round += 1
                    await update($, line, () => null)
                  }
                }}
              />
            ))}
          </Box>
        </Box>
      )
    }

    const more = await read($, isMore)
    const shade = SHADES[card.colour] ?? SHADES[0]
    const width = Math.min(WIDEST, e.props.bodyColumns)
    // A scrolling part takes all the height, which would put the keys far below.
    const isTall = e.props.placement === 'dock' && e.props.scroll.bodyRows > CARD_ROWS
    const entry = (name: string, text: string) => (
      <Box>
        <Box flexShrink={0}>
          <Text dimColor>{name}</Text>
        </Box>
        <Text dimColor>{text}</Text>
      </Box>
    )

    // Drawn like the label of a specimen: subject and number on top, then the
    // card, then where it comes from. The keys stay in place while it scrolls.
    return (
      <Box flexDirection="column">
        <Box flexDirection="column" overflowY={isTall ? undefined : 'scroll'}>
          <Box flexDirection="column" width={width} paddingX={1} borderStyle="round" borderColor={shade}>
            <Box justifyContent="space-between" gap={1}>
              <Text wrap="truncate-end" color={shade}>
                {['ASIDE', card.field.toUpperCase()].filter(Boolean).join(' · ')}
              </Text>
              {card.number > 0 && (
                <Box flexShrink={0}>
                  <Text color={shade}>{`No.${card.number}`}</Text>
                </Box>
              )}
            </Box>
            <Text wrap="truncate-end" color={shade}>
              {'─'.repeat(Math.max(0, width - 4))}
            </Text>
            <Box flexDirection="column" gap={1}>
              <Text weight="semibold">{card.title}</Text>
              {!more && card.picture && card.picture.length > 0 && (
                <Box flexDirection="column" mono paddingLeft={width < WIDEST ? 0 : 3}>
                  {card.picture.map(row => (
                    <Text wrap="truncate-end" color={shade}>
                      {row}
                    </Text>
                  ))}
                </Box>
              )}
              <Text>{more ? card.more : card.body}</Text>
              <Box flexDirection="column">
                {card.why_now !== '' && entry('Why now ... ', card.why_now)}
                {entry('Source .... ', card.source_name)}
                {more && <Text dimColor>{card.source_url}</Text>}
              </Box>
            </Box>
          </Box>
        </Box>
        <Box gap={3} paddingX={2}>
          <Button
            key="more"
            label={more ? 'back' : 'tell me more'}
            hotkey="1"
            plain
            onPress={() => update($, isMore, value => !value)}
          />
          <Button
            key="not-mine"
            label="not my thing"
            hotkey="2"
            plain
            onPress={async () => {
              await call?.('POST', `/not-for-me/${encodeURIComponent(card.id)}`)
              await $.ui.close({ id: PANE })
            }}
          />
          <Text dimColor>esc: close</Text>
        </Box>
      </Box>
    )
  })
}

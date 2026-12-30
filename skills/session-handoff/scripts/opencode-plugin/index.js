// Reports each opencode step to `relay hook opencode` and sends its answer to the session.
// relay loads this plugin for the sessions it starts; elsewhere it does nothing.
import { spawn } from "node:child_process"

function ask(event) {
  return new Promise((resolve) => {
    const child = spawn(process.env.RELAY_PYTHON, [process.env.RELAY_SCRIPT, "hook", "opencode"], {
      stdio: ["pipe", "pipe", "ignore"],
    })
    let out = ""
    child.stdout.on("data", (chunk) => (out += chunk))
    child.on("error", () => resolve(undefined))
    child.on("close", () => {
      try {
        resolve(JSON.parse(out).text)
      } catch {
        resolve(undefined)
      }
    })
    child.stdin.end(JSON.stringify(event))
  })
}

export default {
  id: "relay",
  async setup(ctx) {
    if (!process.env.RELAY_DIR || !process.env.RELAY_SCRIPT) return
    const sessions = new Map()

    async function describe(sessionID) {
      if (sessions.has(sessionID)) return sessions.get(sessionID)
      const info = await ctx.session.get({ sessionID })
      const listed = await ctx.model.list()
      const models = Array.isArray(listed) ? listed : (listed.data ?? [])
      const model = models.find((m) => m.id === info.model?.id && m.providerID === info.model?.providerID)
      const known = { child: Boolean(info.parentID), cwd: info.location?.directory, window: model?.limit?.context, tokens: 0, sending: 0 }
      sessions.set(sessionID, known)
      return known
    }

    async function handle(event) {
      const { sessionID } = event.data ?? {}
      const kind = {
        "session.inbox.enqueued": "prompt",
        "session.step.ended": "tool",
        "session.execution.succeeded": "stop",
      }[event.type]
      if (!kind || !sessionID) return
      const session = await describe(sessionID)
      if (kind === "prompt" && session.sending > 0) return void session.sending--   // our own message
      if (session.child) return
      if (event.data.tokens) {
        const { input = 0, cache = {} } = event.data.tokens
        session.tokens = input + (cache.read ?? 0) + (cache.write ?? 0)
      }
      // The last step of a turn is followed by the "stop" event; asking at both would ask twice.
      if (kind === "tool" && event.data.finish === "stop") return
      const text = await ask({ kind, session: sessionID, tokens: session.tokens, window: session.window, cwd: session.cwd })
      if (!text) return
      session.sending++
      try {
        await ctx.session.prompt({ sessionID, text })
      } catch (error) {
        session.sending--
        throw error
      }
    }

    ;(async () => {
      for await (const event of ctx.event.subscribe({})) {
        try {
          await handle(event)
        } catch (error) {
          console.error("relay plugin:", error)
        }
      }
    })()
  },
}

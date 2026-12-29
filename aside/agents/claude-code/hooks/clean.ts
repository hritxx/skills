// What a request or a tool call may tell the engine. The engine cleans again,
// but private details must not reach the socket at all.

// Every repeat has a limit, so that a long request cannot hold up the agent.
const SHAPES = [
  /```[\s\S]*?(?:```|$)/g,
  /`[^`\n]*`/g,
  /\b[a-z][a-z0-9+.-]{0,20}:\/\/\S+/gi,
  /[\w.+-]{1,64}@\S+/g,
  /\bauthorization["']?\s*[:=]\s*["']?(?:\w+\s+)?\S+/gi,
  /\b(?:bearer|basic)\s+[^\s\d]{0,200}\d\S*/gi,
  /["']?\b[\w-]{0,40}(?:password|passwd|secret|token|api[_-]?key|credential)[\w-]{0,40}["']?\s*[:=]\s*\S+/gi,
  /\b[A-Z][A-Z0-9_]+=\S+/g,
  /\b[a-z]:\\\S+/gi,
  /(?:^|[\s"'(=])(?:~|\.{1,2})?\/[^\s"')]+/g,
  /[\w.@-]{1,80}\/[\w.@-]{1,80}\/[^\s"')]*|[\w.@-]{1,80}\/[\w-]{1,80}\.\w+/g,
  /\b[\w-]{1,80}(?:\.[\w-]{1,80}){2,}\b/g,
]
const READ_LIMIT = 4_000
const LONG = /[A-Za-z0-9_+=-]{16,}/g
const FILE =
  /\b[\w-]+\.(?:go|tsx?|jsx?|py|rb|rs|java|kt|c|h|cc|cpp|cs|php|swift|sql|sh|ya?ml|toml|json|md|txt|csv|env|html|css|ipynb|pdf|docx?|xlsx?)\b/g

export const cleanAsk = (ask: string, project: string) => {
  // An unbroken run this long is data, not words.
  let text = ask.slice(0, 100_000).replace(/[!-~]{200,}/g, ' ')

  if (text.length > READ_LIMIT) {
    // The cut may go through a secret, so the last, broken word goes too.
    text = text.slice(0, READ_LIMIT)
    text = text.slice(0, Math.max(0, text.search(/\s\S*$/)))
  }

  for (const shape of SHAPES) {
    text = text.replace(shape, ' ')
  }

  text = text
    .replace(LONG, word => (word.length >= 32 || /\d/.test(word) || word === word.toUpperCase() ? ' ' : word))
    .replace(FILE, word => (/^[A-Z][a-z]+\.js$/.test(word) ? word : ' '))

  if (project.length > 2) {
    const name = project.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
    text = text.replace(new RegExp(`(?<![\\w-])${name}(?![\\w-])`, 'gi'), 'the project')
  }

  return text.replace(/\s+/g, ' ').trim().slice(0, 500)
}

const KINDS: Record<string, string> = {
  Bash: 'shell',
  Read: 'read',
  Edit: 'edit',
  Write: 'edit',
  NotebookEdit: 'edit',
  Grep: 'search',
  Glob: 'search',
  WebFetch: 'web',
  WebSearch: 'web',
}

export const kindOf = (tool: string) => (tool.startsWith('mcp__') ? 'mcp' : (KINDS[tool] ?? 'other'))

// Only names from this list are sent. Any other word in a command may be a
// private script, or text.
const PROGRAMS = new Set(
  (
    'aws awk bun bundle cargo cat clang cmake composer cron crontab curl cut deno dig diff docker eslint ffmpeg find gcc gcloud gdb gh git go ' +
    'gradle grep gunzip gzip head java jest jq kubectl ld lldb make mvn mypy mysql nc node npm npx openssl patch perf perl php ping pip pip3 ' +
    'pnpm prettier psql pytest python python3 rails redis-cli rg rsync ruby ruff rustc sed sort sqlite3 ssh strace swift systemctl tail tar tee ' +
    'terraform tr tsc uniq uv vitest wc wget xargs xcodebuild yarn zstd'
  ).split(' '),
)

/** The programs a command runs and the type of a file, such as `rg` and `.ts`. */
export const hintsOf = (input: { command?: unknown; file_path?: unknown; [key: string]: unknown }) => {
  const hints: string[] = []

  if (typeof input.command === 'string') {
    // Text in quotes and in here-documents is not part of the command itself.
    const command = input.command
      .slice(0, READ_LIMIT)
      .replace(/<<[\s\S]*$/, '')
      .replace(/"[^"]*(?:"|$)|'[^']*(?:'|$)/g, ' ')

    for (const part of command.split(/&&|\|\||[|;\n]/)) {
      const word = part.trim().split(/\s+/).find(item => !/^\w+=/.test(item))

      if (word && PROGRAMS.has(word)) {
        hints.push(word)
      }
    }
  }

  const type = typeof input.file_path === 'string' ? /\.[a-z0-9]{1,8}$/i.exec(input.file_path) : null

  return type ? [...hints, type[0].toLowerCase()] : hints
}

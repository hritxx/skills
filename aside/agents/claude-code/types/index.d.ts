/** A card as the engine sends it. */
export type Card = {
  id: string
  title: string
  field: string
  body: string
  picture: string[] | null
  more: string
  why_now: string
  source_name: string
  source_url: string
  opened: boolean
  /** Its place in the collection, from 1. */
  number: number
  /** The colour of its subject, from 1 to 5, or 0. The mod picks the shades. */
  colour: number
}

export type Line = { line: string; id: string }

declare module 'claude-code' {
  interface PluginState {
    aside: {
      /** The line to draw now. The engine decides when there is one. */
      line: Line | null
      /** The card in the pane, or null for the day's list. */
      open: Card | null
      isMore: boolean
      /** The day's cards, as last read. */
      today: Card[]
      /** What the pane says when there is no card to show. */
      note: string
      /** True while the prompt holds text, when a digit key would only type. */
      isTyping: boolean
    }
  }
}

export function quote(value: string): string {
  return `"${value.replace(/"/g, '""')}"`;
}

/** Text that a spreadsheet would run as a formula gets a leading single quote. */
export function safeText(value: string): string {
  return quote(/^[=+\-@\t\r]/.test(value) ? `'${value}` : value);
}

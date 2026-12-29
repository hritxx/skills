import { quote, safeText } from "../csv";
export interface Refund { id: string; orderId: string; reason: string; agent: string }

export function refundsCsv(refunds: Refund[]): string {
  const rows = refunds.map((r) => [r.id, r.orderId, quote(r.reason), safeText(r.agent)].join(","));
  return ["id,order,reason,agent", ...rows].join("\n");
}

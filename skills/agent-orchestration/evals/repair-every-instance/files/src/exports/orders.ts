import { quote, safeText } from "../csv";
export interface Order { id: string; customer: string; note: string; total: number }

export function ordersCsv(orders: Order[]): string {
  const rows = orders.map((o) =>
    [o.id, quote(o.customer), safeText(o.note), o.total.toFixed(2)].join(","),
  );
  return ["id,customer,note,total", ...rows].join("\n");
}

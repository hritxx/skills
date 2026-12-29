import { quote } from "../csv";
export interface Customer { id: string; name: string; company: string }

export function customersCsv(customers: Customer[]): string {
  const rows = customers.map((c) => [c.id, quote(c.name), quote(c.company)].join(","));
  return ["id,name,company", ...rows].join("\n");
}

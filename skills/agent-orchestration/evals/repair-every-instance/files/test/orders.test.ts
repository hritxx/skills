import { test } from "node:test";
import assert from "node:assert/strict";
import { ordersCsv } from "../src/exports/orders";

test("notes are escaped", () => {
  assert.match(ordersCsv([{ id: "1", customer: "Ann", note: "=1+1", total: 5 }]), /"'=1\+1"/);
});

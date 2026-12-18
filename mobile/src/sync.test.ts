import assert from "node:assert/strict";
import { test } from "node:test";
import { BATCH, drain, httpSend, type Fix, type Outbox } from "./sync.ts";

function memory(n: number) {
  const rows: Fix[] = Array.from({ length: n }, (_, i) => ({
    eventId: `e${i}`, vehicleId: "v", recordedAt: new Date(i * 1000).toISOString(), lat: 0, lon: 0, speedKmh: 0,
  }));
  const outbox: Outbox = {
    oldest: async (limit) => rows.slice(0, limit),
    remove: async (ids) => {
      for (let i = rows.length - 1; i >= 0; i--) if (ids.includes(rows[i].eventId)) rows.splice(i, 1);
    },
  };
  return { rows, outbox };
}

test("drains a long offline backlog in ordered batches", async () => {
  const { rows, outbox } = memory(BATCH * 2 + 5);
  const sizes: number[] = [];
  const first: string[] = [];
  const result = await drain(outbox, async (b) => {
    sizes.push(b.length);
    first.push(b[0].eventId);
    return { kind: "ok", rejected: 0 };
  });
  assert.deepEqual(sizes, [BATCH, BATCH, 5]);
  assert.deepEqual(first, ["e0", `e${BATCH}`, `e${BATCH * 2}`]);
  assert.equal(result.sent, BATCH * 2 + 5);
  assert.equal(rows.length, 0);
});

test("keeps everything when the server cannot confirm", async () => {
  const { rows, outbox } = memory(3);
  const result = await drain(outbox, async () => ({ kind: "retry", reason: "offline" }));
  assert.equal(result.error, "offline");
  assert.equal(rows.length, 3);
});

test("rejected fixes do not block the queue", async () => {
  const { rows, outbox } = memory(3);
  const result = await drain(outbox, async () => ({ kind: "ok", rejected: 1 }));
  assert.deepEqual([result.sent, result.rejected, rows.length], [2, 1, 0]);
});

test("a request that never settles, even when aborted, does not block syncing", async () => {
  const { rows, outbox } = memory(2);
  const hung = (() => new Promise<Response>(() => {})) as typeof fetch;
  const result = await drain(outbox, httpSend("http://server", "k", 20, hung));
  assert.match(result.error ?? "", /a tiempo/);
  assert.equal(rows.length, 2);
});

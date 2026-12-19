import assert from "node:assert/strict";
import { test } from "node:test";
import { MAX_AGE_MS, nextReading } from "./position.ts";

const NOW = 1_000_000;
const now = () => NOW;
const at = (age: number) => ({ timestamp: NOW - age });
const noSignal = () => Promise.reject(new Error("no signal"));

test("records a recent reading without asking for another", async () => {
  const latest = at(1_000);
  assert.equal(await nextReading(latest, 0, noSignal, now), latest);
});

test("records nothing when the reading is old and the GPS has no new one", async () => {
  assert.equal(await nextReading(at(MAX_AGE_MS + 1), 0, noSignal, now), null);
  assert.equal(await nextReading(at(MAX_AGE_MS + 1), 0, async () => at(MAX_AGE_MS + 1), now), null);
});

test("a parked vehicle keeps reporting through a new reading", async () => {
  const latest = at(10_000);
  const current = at(0);
  assert.equal(await nextReading(latest, latest.timestamp, async () => current, now), current);
});

test("a GPS request that never settles does not hang", async () => {
  assert.equal(await nextReading(null, 0, () => new Promise<never>(() => {}), now, 10), null);
});

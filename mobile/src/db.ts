import * as SQLite from "expo-sqlite";
import type { Fix, Outbox } from "./sync";

// Bounds the queue to about five days of fixes taken every five seconds.
const MAX_QUEUED = 100_000;

const db = SQLite.openDatabaseSync("fleet.db");
db.execSync(`
  PRAGMA journal_mode = WAL;
  CREATE TABLE IF NOT EXISTS outbox (
    event_id TEXT PRIMARY KEY NOT NULL,
    vehicle_id TEXT NOT NULL,
    recorded_at TEXT NOT NULL,
    lat REAL NOT NULL,
    lon REAL NOT NULL,
    speed_kmh REAL NOT NULL
  );
  CREATE INDEX IF NOT EXISTS outbox_order ON outbox (recorded_at);
  CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY NOT NULL, value TEXT NOT NULL);
`);

export async function enqueue(f: Fix) {
  await db.runAsync("INSERT OR IGNORE INTO outbox VALUES (?, ?, ?, ?, ?, ?)", f.eventId, f.vehicleId, f.recordedAt, f.lat, f.lon, f.speedKmh);
  await db.runAsync(
    "DELETE FROM outbox WHERE event_id IN (SELECT event_id FROM outbox ORDER BY recorded_at DESC LIMIT -1 OFFSET ?)",
    MAX_QUEUED,
  );
}

export const outbox: Outbox = {
  oldest: (limit) =>
    db.getAllAsync<Fix>(
      `SELECT event_id AS eventId, vehicle_id AS vehicleId, recorded_at AS recordedAt, lat, lon, speed_kmh AS speedKmh
       FROM outbox ORDER BY recorded_at LIMIT ?`,
      limit,
    ),
  async remove(ids) {
    await db.runAsync(`DELETE FROM outbox WHERE event_id IN (${ids.map(() => "?").join(",")})`, ids);
  },
};

export async function pending() {
  return (await db.getFirstAsync<{ n: number }>("SELECT count(*) AS n FROM outbox"))?.n ?? 0;
}

export function loadSetting(key: string, fallback: string) {
  return db.getFirstSync<{ value: string }>("SELECT value FROM settings WHERE key = ?", key)?.value ?? fallback;
}

export function saveSetting(key: string, value: string) {
  db.runSync("INSERT OR REPLACE INTO settings VALUES (?, ?)", key, value);
}

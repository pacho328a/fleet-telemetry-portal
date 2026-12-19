// Which GPS reading may be recorded, kept free of native modules so it can be tested.

export const MAX_AGE_MS = 30_000;

export type Reading = { timestamp: number };

/**
 * Returns a reading that is recent and newer than the last recorded one, asking
 * the GPS for a new one if the latest will not do. Null means there is nothing
 * truthful to record: repeating an old position would look like a parked vehicle.
 */
export async function nextReading<T extends Reading>(
  latest: T | null,
  lastRecorded: number,
  requestCurrent: () => Promise<T>,
  now: () => number = Date.now,
  timeoutMs = 4_000,
): Promise<T | null> {
  const usable = (r: T | null) => r !== null && r.timestamp > lastRecorded && now() - r.timestamp <= MAX_AGE_MS;
  if (usable(latest)) return latest;

  let timer: ReturnType<typeof setTimeout> | undefined;
  const deadline = new Promise<null>((resolve) => {
    timer = setTimeout(() => resolve(null), timeoutMs);
  });
  try {
    const current = await Promise.race([requestCurrent().catch(() => null), deadline]);
    return usable(current) ? current : null;
  } finally {
    clearTimeout(timer);
  }
}

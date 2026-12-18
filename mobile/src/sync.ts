// Store-and-forward rules, kept free of native modules so they can be tested.

export type Fix = {
  eventId: string;
  vehicleId: string;
  recordedAt: string;
  lat: number;
  lon: number;
  speedKmh: number;
};

export interface Outbox {
  oldest(limit: number): Promise<Fix[]>;
  remove(eventIds: string[]): Promise<void>;
}

export type SendResult =
  | { kind: "ok"; rejected: number }
  | { kind: "retry"; reason: string }
  | { kind: "config"; reason: string };

export type Send = (batch: Fix[]) => Promise<SendResult>;

export const BATCH = 200;

/**
 * Sends the queue oldest first. A fix is deleted only after the server confirms
 * it, so a crash or a lost response means a resend, which the server ignores.
 * Rejected fixes are dropped too: retrying them would block the queue forever.
 */
export async function drain(outbox: Outbox, send: Send): Promise<{ sent: number; rejected: number; error?: string }> {
  let sent = 0;
  let rejected = 0;
  for (;;) {
    const batch = await outbox.oldest(BATCH);
    if (batch.length === 0) return { sent, rejected };
    const result = await send(batch);
    if (result.kind !== "ok") return { sent, rejected, error: result.reason };
    await outbox.remove(batch.map((f) => f.eventId));
    sent += batch.length - result.rejected;
    rejected += result.rejected;
  }
}

/**
 * The deadline does not depend on fetch honoring the abort: a request that never
 * settles (network switched off mid flight) would otherwise stop all later syncs.
 */
export function httpSend(baseUrl: string, apiKey: string, timeoutMs = 10_000, fetcher: typeof fetch = fetch): Send {
  return async (batch) => {
    const abort = new AbortController();
    let timer: ReturnType<typeof setTimeout> | undefined;
    const deadline = new Promise<SendResult>((resolve) => {
      timer = setTimeout(() => {
        abort.abort();
        resolve({ kind: "retry", reason: "El servidor no respondió a tiempo" });
      }, timeoutMs);
    });
    const request = async (): Promise<SendResult> => {
      try {
        const res = await fetcher(`${baseUrl.replace(/\/+$/, "")}/v1/positions`, {
          method: "POST",
          headers: { "Content-Type": "application/json", "X-API-Key": apiKey },
          body: JSON.stringify({ positions: batch }),
          signal: abort.signal,
        });
        if (res.status === 202) {
          const body = (await res.json()) as { rejected: unknown[] };
          return { kind: "ok", rejected: body.rejected.length };
        }
        if (res.status === 401) return { kind: "config", reason: "Clave de API incorrecta" };
        return { kind: "retry", reason: `Servidor respondió ${res.status}` };
      } catch {
        return { kind: "retry", reason: "Sin conexión con el servidor" };
      }
    };
    try {
      return await Promise.race([request(), deadline]);
    } finally {
      clearTimeout(timer);
    }
  };
}

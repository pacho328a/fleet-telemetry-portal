"use client";

import { useEffect, useRef, useState } from "react";

export const API = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8091";

export type Vehicle = {
  vehicleId: string;
  lat: number;
  lon: number;
  speedKmh: number;
  lastSeen: string;
  stoppedSince?: string;
  zoneName?: string;
  critical: boolean;
};

export type Alert = { vehicleId: string; zoneName: string; stoppedSince: string; raisedAt: string };
export type Zone = { id: string; name: string; lat: number; lon: number; radiusM: number; critical: boolean };

type Update = { type: "state"; state: Vehicle } | { type: "alert"; alert: Alert };

const alertKey = (a: Alert) => `${a.vehicleId}|${a.stoppedSince}`;

async function get<T>(path: string): Promise<T> {
  const res = await fetch(API + path);
  if (!res.ok) throw new Error(`${path}: ${res.status}`);
  return res.json();
}

/**
 * Snapshot plus live stream. The snapshot is reloaded on every (re)connection,
 * and updates are flushed in batches so hundreds of vehicles do not re-render
 * the page once per message.
 */
export function useFleet() {
  const vehicles = useRef(new Map<string, Vehicle>());
  const alerts = useRef(new Map<string, Alert>());
  const dirty = useRef(false);
  const [version, setVersion] = useState(0);
  const [zones, setZones] = useState<Zone[]>([]);
  const [connected, setConnected] = useState(false);

  useEffect(() => {
    const putVehicle = (v: Vehicle) => {
      const known = vehicles.current.get(v.vehicleId);
      // A stale snapshot must not overwrite a newer live update.
      if (known && Date.parse(known.lastSeen) > Date.parse(v.lastSeen)) return;
      vehicles.current.set(v.vehicleId, v);
      dirty.current = true;
    };
    const putAlert = (a: Alert) => {
      alerts.current.set(alertKey(a), a);
      dirty.current = true;
    };

    const source = new EventSource(`${API}/v1/stream`);
    source.onopen = () => {
      setConnected(true);
      Promise.all([get<Vehicle[]>("/v1/vehicles"), get<Alert[]>("/v1/alerts"), get<Zone[]>("/v1/zones")])
        .then(([v, a, z]) => {
          v.forEach(putVehicle);
          a.forEach(putAlert);
          setZones(z);
        })
        .catch(() => setConnected(false));
    };
    source.onerror = () => setConnected(false);
    source.onmessage = (event) => {
      const update = JSON.parse(event.data) as Update;
      if (update.type === "state") putVehicle(update.state);
      else putAlert(update.alert);
    };

    let ticks = 0;
    const flush = setInterval(() => {
      // Also refresh every 15 s so elapsed minutes keep moving.
      if (dirty.current || ++ticks >= 30) {
        dirty.current = false;
        ticks = 0;
        setVersion((n) => n + 1);
      }
    }, 500);

    return () => {
      source.close();
      clearInterval(flush);
    };
  }, []);

  return {
    version,
    connected,
    zones,
    vehicles: [...vehicles.current.values()],
    alerts: [...alerts.current.values()].sort((a, b) => Date.parse(b.raisedAt) - Date.parse(a.raisedAt)),
  };
}

export const minutesSince = (iso: string) => Math.max(0, Math.floor((Date.now() - Date.parse(iso)) / 60000));

export const SILENT_MINUTES = 30;

/** The driver app reports every 5 s, so a minute of silence means offline. */
export const isOnline = (v: Vehicle) => Date.now() - Date.parse(v.lastSeen) < 60_000;

export type Received = {
  eventId: string;
  recordedAt: string;
  receivedAt: string;
  lat: number;
  lon: number;
  speedKmh: number;
};

export type Route = {
  segments: { at: string; lat: number; lon: number }[][];
  distanceM: number;
  total: number;
  truncated: boolean;
};

export type HistorySpan = { first: string | null; last: string | null; count: number };

export type Status = "moving" | "stopped" | "critical" | "silent";

export function status(v: Vehicle): Status {
  if (minutesSince(v.lastSeen) > SILENT_MINUTES) return "silent";
  if (!v.stoppedSince) return "moving";
  return v.critical ? "critical" : "stopped";
}

export const STATUS_COLOR: Record<Status, string> = {
  moving: "#16804b",
  stopped: "#b7791f",
  critical: "#c53030",
  silent: "#8a94a3",
};

export const STATUS_LABEL: Record<Status, string> = {
  moving: "En movimiento",
  stopped: "Detenido",
  critical: "Detenido en zona crítica",
  silent: "Sin señal",
};

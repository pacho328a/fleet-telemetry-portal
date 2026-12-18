"use client";

import { useEffect, useState } from "react";
import { API, STATUS_COLOR, STATUS_LABEL, isOnline, status, type Received, type Vehicle } from "../lib/fleet";

const REFRESH_MS = 2_000;
/** Above this, the fix waited in the phone before arriving. */
const DELAYED_SECONDS = 15;

const time = (iso: string) => new Date(iso).toLocaleTimeString("es-CO", { hour12: false });

export default function DriverLog({ vehicle, onClose }: { vehicle: Vehicle; onClose: () => void }) {
  const [rows, setRows] = useState<Received[]>([]);
  const [failed, setFailed] = useState(false);
  const id = vehicle.vehicleId;

  useEffect(() => {
    const abort = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    // Chained timeouts: a slow answer never overlaps the next request.
    const load = async () => {
      try {
        const res = await fetch(`${API}/v1/vehicles/${encodeURIComponent(id)}/positions`, { signal: abort.signal });
        if (!res.ok) throw new Error(String(res.status));
        setRows(await res.json());
        setFailed(false);
      } catch {
        if (abort.signal.aborted) return;
        setFailed(true);
      }
      timer = setTimeout(load, REFRESH_MS);
    };
    load();
    return () => {
      abort.abort();
      clearTimeout(timer);
    };
  }, [id]);

  return (
    <section className="driver">
      <button className="back" onClick={onClose}>
        ← Volver
      </button>
      <h2>{id}</h2>
      <p>
        <strong className={isOnline(vehicle) ? "link on" : "link off"}>{isOnline(vehicle) ? "En línea" : "Desconectado"}</strong>
        {" · "}
        <span className="dot" style={{ background: STATUS_COLOR[status(vehicle)] }} />
        {STATUS_LABEL[status(vehicle)]} · {Math.round(vehicle.speedKmh)} km/h
        {vehicle.zoneName ? ` · ${vehicle.zoneName}` : ""}
      </p>
      <p className="muted">{failed ? "Sin conexión con el servidor." : `Últimos ${rows.length} datos recibidos, del más reciente al más antiguo.`}</p>
      <ol className="log">
        {rows.map((r) => {
          const delay = Math.round((Date.parse(r.receivedAt) - Date.parse(r.recordedAt)) / 1000);
          return (
            <li key={r.eventId + r.recordedAt}>
              <span>recibido {time(r.receivedAt)}</span> <span>GPS {time(r.recordedAt)}</span>
              {delay > DELAYED_SECONDS && <b> atrasado {delay} s</b>}
              <small>
                {r.lat.toFixed(5)}, {r.lon.toFixed(5)} · {Math.round(r.speedKmh)} km/h
              </small>
            </li>
          );
        })}
      </ol>
    </section>
  );
}

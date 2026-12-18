"use client";

import dynamic from "next/dynamic";
import { useState } from "react";
import Chat from "../components/Chat";
import { STATUS_COLOR, STATUS_LABEL, minutesSince, status, useFleet, type Status } from "../lib/fleet";

const FleetMap = dynamic(() => import("../components/FleetMap"), { ssr: false });

const MAX_ROWS = 50;

export default function Dashboard() {
  const { vehicles, alerts, zones, connected } = useFleet();
  const [selected, setSelected] = useState<string>();

  const counts: Record<Status, number> = { moving: 0, stopped: 0, critical: 0, silent: 0 };
  vehicles.forEach((v) => counts[status(v)]++);
  const stopped = vehicles
    .filter((v) => v.stoppedSince && status(v) !== "silent")
    .sort((a, b) => Date.parse(a.stoppedSince!) - Date.parse(b.stoppedSince!));

  return (
    <main>
      <header>
        <h1>Monitoreo de flota</h1>
        <ul className="counts">
          {(Object.keys(counts) as Status[]).map((s) => (
            <li key={s}>
              <span className="dot" style={{ background: STATUS_COLOR[s] }} />
              <strong>{counts[s]}</strong> {STATUS_LABEL[s]}
            </li>
          ))}
        </ul>
        <span className={connected ? "link on" : "link off"}>{connected ? "En vivo" : "Reconectando…"}</span>
      </header>

      <FleetMap vehicles={vehicles} zones={zones} focus={vehicles.find((v) => v.vehicleId === selected)} />

      <aside>
        <section>
          <h2>Alertas ({alerts.length})</h2>
          <ul className="list" aria-live="polite">
            {alerts.length === 0 && <li className="muted">Sin alertas.</li>}
            {alerts.slice(0, MAX_ROWS).map((a) => (
              <li key={a.vehicleId + a.stoppedSince}>
                <button onClick={() => setSelected(a.vehicleId)}>
                  <strong>{a.vehicleId}</strong> en {a.zoneName}
                  <small>detenido desde {new Date(a.stoppedSince).toLocaleTimeString("es-CO")}</small>
                </button>
              </li>
            ))}
          </ul>
        </section>
        <section>
          <h2>Detenidos ({stopped.length})</h2>
          <ul className="list">
            {stopped.slice(0, MAX_ROWS).map((v) => (
              <li key={v.vehicleId}>
                <button onClick={() => setSelected(v.vehicleId)}>
                  <span className="dot" style={{ background: STATUS_COLOR[status(v)] }} />
                  <strong>{v.vehicleId}</strong> {minutesSince(v.stoppedSince!)} min
                  <small>{v.zoneName ?? "Fuera de zonas"}</small>
                </button>
              </li>
            ))}
          </ul>
        </section>
        <Chat />
      </aside>
    </main>
  );
}

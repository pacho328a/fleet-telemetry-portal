"use client";

import dynamic from "next/dynamic";
import { useState } from "react";
import Chat from "../components/Chat";
import DriverLog from "../components/DriverLog";
import { STATUS_COLOR, STATUS_LABEL, isOnline, minutesSince, status, useFleet, type Route, type Status } from "../lib/fleet";

const FleetMap = dynamic(() => import("../components/FleetMap"), { ssr: false });

const MAX_ROWS = 50;

type Tab = "online" | "alerts" | "stopped";

export default function Dashboard() {
  const { vehicles, alerts, zones, connected } = useFleet();
  const [selected, setSelected] = useState<string>();
  const [tab, setTab] = useState<Tab>("online");
  const [search, setSearch] = useState("");
  const [showOffline, setShowOffline] = useState(false);
  const [route, setRoute] = useState<Route>();

  const counts: Record<Status, number> = { moving: 0, stopped: 0, critical: 0, silent: 0 };
  vehicles.forEach((v) => counts[status(v)]++);
  const online = vehicles.filter(isOnline).sort((a, b) => a.vehicleId.localeCompare(b.vehicleId));
  const listed = showOffline ? [...vehicles].sort((a, b) => Date.parse(b.lastSeen) - Date.parse(a.lastSeen)) : online;
  const found = listed.filter((v) => v.vehicleId.toLowerCase().includes(search.trim().toLowerCase()));
  const stopped = vehicles
    .filter((v) => v.stoppedSince && status(v) !== "silent")
    .sort((a, b) => Date.parse(a.stoppedSince!) - Date.parse(b.stoppedSince!));
  const driver = vehicles.find((v) => v.vehicleId === selected);

  const tabs: [Tab, string][] = [
    ["online", `En línea (${online.length})`],
    ["alerts", `Alertas (${alerts.length})`],
    ["stopped", `Detenidos (${stopped.length})`],
  ];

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

      <FleetMap vehicles={vehicles} zones={zones} focus={driver} route={route} onSelect={setSelected} />

      <aside>
        {driver && <DriverLog key={driver.vehicleId} vehicle={driver} onClose={() => setSelected(undefined)} onRoute={setRoute} />}
        {/* Hidden rather than unmounted, so the chat history survives. */}
        <div className="panels" hidden={!!driver}>
          <section>
            <nav className="tabs">
              {tabs.map(([key, label]) => (
                <button key={key} aria-pressed={tab === key} onClick={() => setTab(key)}>
                  {label}
                </button>
              ))}
            </nav>

            {tab === "online" && (
              <>
                <input className="search" value={search} onChange={(e) => setSearch(e.target.value)} placeholder="Buscar conductor" aria-label="Buscar conductor" />
                <label className="check">
                  <input type="checkbox" checked={showOffline} onChange={(e) => setShowOffline(e.target.checked)} />
                  Incluir desconectados
                </label>
                <ul className="list">
                  {found.length === 0 && <li className="muted">{listed.length ? "Sin coincidencias." : "Nadie ha reportado en el último minuto."}</li>}
                  {found.slice(0, MAX_ROWS).map((v) => (
                    <li key={v.vehicleId}>
                      <button onClick={() => setSelected(v.vehicleId)}>
                        <span className="dot" style={{ background: STATUS_COLOR[status(v)] }} />
                        <strong>{v.vehicleId}</strong> {isOnline(v) ? `${Math.round(v.speedKmh)} km/h` : "desconectado"}
                        <small>último dato {new Date(v.lastSeen).toLocaleString("es-CO")}</small>
                      </button>
                    </li>
                  ))}
                  {found.length > MAX_ROWS && <li className="muted">…y {found.length - MAX_ROWS} más. Usa el buscador.</li>}
                </ul>
              </>
            )}

            {tab === "alerts" && (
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
            )}

            {tab === "stopped" && (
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
            )}
          </section>
          <Chat />
        </div>
      </aside>
    </main>
  );
}

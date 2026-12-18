"use client";

import { useEffect, useState, type FormEvent } from "react";
import { API, type HistorySpan, type Route } from "../lib/fleet";

const HOUR = 3_600_000;
const PRESETS: [string, number][] = [
  ["15 min", HOUR / 4],
  ["1 hora", HOUR],
  ["24 horas", 24 * HOUR],
  ["7 días", 7 * 24 * HOUR],
];

const full = (iso: string | number) => new Date(iso).toLocaleString("es-CO", { dateStyle: "medium", timeStyle: "short" });

/** Value for a datetime-local input, which works in local time. */
const local = (ms: number) => {
  const d = new Date(ms);
  return new Date(ms - d.getTimezoneOffset() * 60_000).toISOString().slice(0, 16);
};

const duration = (ms: number) => {
  const minutes = Math.round(ms / 60_000);
  const days = Math.floor(minutes / 1440);
  return `${days ? `${days} d ` : ""}${Math.floor((minutes % 1440) / 60)} h ${minutes % 60} min`;
};

export default function RoutePanel({ vehicleId, onRoute }: { vehicleId: string; onRoute: (route?: Route) => void }) {
  const [span, setSpan] = useState<HistorySpan>();
  const [from, setFrom] = useState(() => local(Date.now() - HOUR));
  const [to, setTo] = useState(() => local(Date.now()));
  const [result, setResult] = useState<Route>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const base = `${API}/v1/vehicles/${encodeURIComponent(vehicleId)}`;

  useEffect(() => {
    fetch(`${base}/history`)
      .then((res) => (res.ok ? res.json() : Promise.reject()))
      .then(setSpan)
      .catch(() => setError("No se pudo consultar el historial."));
    return () => onRoute(undefined); // The line leaves the map with the panel.
  }, [base, onRoute]);

  async function load(start: string, end: string) {
    setError("");
    setBusy(true);
    try {
      // The inputs have minute precision: include the whole final minute.
      const query = new URLSearchParams({
        from: new Date(start).toISOString(),
        to: new Date(Date.parse(end) + 59_999).toISOString(),
      });
      const res = await fetch(`${base}/route?${query}`);
      const body = await res.json();
      if (!res.ok) throw new Error(body.error);
      setResult(body);
      onRoute(body);
    } catch (e) {
      setResult(undefined);
      onRoute(undefined);
      setError(e instanceof Error && e.message ? e.message : "No se pudo consultar la ruta.");
    } finally {
      setBusy(false);
    }
  }

  function preset(ms: number) {
    // Counted back from the latest data, so a driver who stopped still has a route.
    const end = span?.last ? Date.parse(span.last) : Date.now();
    const range = [local(end - ms + 60_000), local(end)] as const;
    setFrom(range[0]);
    setTo(range[1]);
    load(...range);
  }

  const submit = (e: FormEvent) => {
    e.preventDefault();
    load(from, to);
  };

  const points = result?.segments.flat() ?? [];

  return (
    <div className="route">
      <p className="summary">
        {!span && "Consultando historial…"}
        {span?.count === 0 && "Todavía no hay datos registrados."}
        {span?.first && span.last && (
          <>
            <strong>Datos registrados</strong>
            <br />
            desde {full(span.first)}
            <br />
            hasta {full(span.last)}
            <br />
            {duration(Date.parse(span.last) - Date.parse(span.first))} · {span.count.toLocaleString("es-CO")} puntos
          </>
        )}
      </p>
      <div className="presets">
        {PRESETS.map(([label, ms]) => (
          <button key={label} disabled={busy} onClick={() => preset(ms)}>
            {label}
          </button>
        ))}
      </div>
      <form onSubmit={submit}>
        <label>
          Desde
          <input type="datetime-local" value={from} onChange={(e) => setFrom(e.target.value)} required />
        </label>
        <label>
          Hasta
          <input type="datetime-local" value={to} onChange={(e) => setTo(e.target.value)} required />
        </label>
        <button disabled={busy}>{busy ? "Consultando…" : "Ver ruta"}</button>
      </form>
      {error && <p className="link off">{error}</p>}
      {result && (
        <p className="summary" aria-live="polite">
          {result.total === 0 ? (
            "No hay datos en ese rango."
          ) : (
            <>
              <strong>{(result.distanceM / 1000).toFixed(2)} km</strong> · {result.total.toLocaleString("es-CO")} puntos
              <br />
              de {full(points[0].at)} a {full(points[points.length - 1].at)}
              {result.segments.length > 1 && (
                <>
                  <br />
                  {result.segments.length} tramos: la línea se corta donde hubo más de 5 minutos sin datos.
                </>
              )}
              {result.truncated && (
                <>
                  <br />
                  Rango muy grande: se muestra solo la primera parte.
                </>
              )}
            </>
          )}
        </p>
      )}
    </div>
  );
}

"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { API } from "../lib/fleet";

type Evidence = { tool: string; args: unknown; result: unknown };
type Turn = { from: "user" | "agent"; text: string; evidence?: Evidence[] };

const EXAMPLE = "¿Qué vehículos llevan detenidos más de 20 minutos en zonas críticas?";

export default function Chat() {
  const [turns, setTurns] = useState<Turn[]>([]);
  const [question, setQuestion] = useState("");
  const [busy, setBusy] = useState(false);
  const end = useRef<HTMLDivElement>(null);

  // Block body on purpose: an effect must return nothing or a cleanup function.
  useEffect(() => {
    end.current?.scrollIntoView({ block: "nearest" });
  }, [turns, busy]);

  async function ask(text: string) {
    if (!text.trim() || busy) return;
    setTurns((t) => [...t, { from: "user", text }]);
    setQuestion("");
    setBusy(true);
    try {
      const res = await fetch(`${API}/v1/chat`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ question: text }),
      });
      const body = await res.json();
      setTurns((t) => [...t, { from: "agent", text: res.ok ? body.answer : body.error, evidence: body.evidence }]);
    } catch {
      setTurns((t) => [...t, { from: "agent", text: "No hay conexión con el servidor." }]);
    } finally {
      setBusy(false);
    }
  }

  const submit = (e: FormEvent) => {
    e.preventDefault();
    ask(question);
  };

  return (
    <section className="chat">
      <h2>Asistente de operaciones</h2>
      <div className="turns" aria-live="polite">
        {turns.length === 0 && (
          <button className="example" onClick={() => ask(EXAMPLE)}>
            {EXAMPLE}
          </button>
        )}
        {turns.map((turn, i) => (
          <div key={i} className={`turn ${turn.from}`}>
            <p>{turn.text}</p>
            {turn.evidence && turn.evidence.length > 0 && (
              <details>
                <summary>Datos consultados</summary>
                <pre>{JSON.stringify(turn.evidence, null, 2)}</pre>
              </details>
            )}
          </div>
        ))}
        {busy && <p className="muted">Consultando la flota…</p>}
        <div ref={end} />
      </div>
      <form onSubmit={submit}>
        <input value={question} onChange={(e) => setQuestion(e.target.value)} maxLength={500} placeholder="Pregunta sobre la flota" aria-label="Pregunta" />
        <button disabled={busy || !question.trim()}>Enviar</button>
      </form>
    </section>
  );
}

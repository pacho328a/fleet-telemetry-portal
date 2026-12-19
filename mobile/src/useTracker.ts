import NetInfo from "@react-native-community/netinfo";
import * as Crypto from "expo-crypto";
import { useKeepAwake } from "expo-keep-awake";
import * as Location from "expo-location";
import { useCallback, useEffect, useRef, useState } from "react";
import { enqueue, outbox, pending } from "./db";
import { nextReading } from "./position";
import { drain, httpSend } from "./sync";

const SAMPLE_MS = 5_000;

export type Config = { serverUrl: string; apiKey: string; vehicleId: string };

/**
 * Every fix goes to SQLite first and is then sent from there, so online and
 * offline follow the same path.
 */
export function useTracker(config: Config) {
  useKeepAwake(); // Foreground tracking: see the README for background limits.
  const [tracking, setTracking] = useState(false);
  const [queued, setQueued] = useState(0);
  const [sent, setSent] = useState(0);
  const [network, setNetwork] = useState(true);
  // The OS can keep reporting a network that does not reach the server.
  const [reachable, setReachable] = useState(true);
  const [message, setMessage] = useState("");
  const [gpsLost, setGpsLost] = useState(false);
  const syncing = useRef(false);
  const latest = useRef<Location.LocationObject>(null);
  const lastRecorded = useRef(0);
  const settings = useRef(config);
  settings.current = config;

  const sync = useCallback(async () => {
    if (syncing.current) return; // One drain at a time keeps the order.
    syncing.current = true;
    try {
      const { serverUrl, apiKey } = settings.current;
      const result = await drain(outbox, httpSend(serverUrl, apiKey));
      setSent((n) => n + result.sent);
      // An empty queue sends nothing, so it says nothing about the server.
      if (result.error) setReachable(false);
      else if (result.sent + result.rejected > 0) setReachable(true);
      setMessage(result.error ?? (result.rejected ? `${result.rejected} puntos inválidos descartados` : ""));
    } finally {
      syncing.current = false;
      setQueued(await pending());
    }
  }, []);

  useEffect(() => {
    sync();
    const retry = setInterval(sync, SAMPLE_MS);
    const unsubscribe = NetInfo.addEventListener((state) => {
      setNetwork(state.isConnected !== false);
      if (state.isConnected) sync();
    });
    return () => {
      clearInterval(retry);
      unsubscribe();
    };
  }, [sync]);

  useEffect(() => {
    if (!tracking) return;
    let cancelled = false;
    let watcher: Location.LocationSubscription | undefined;
    let timer: ReturnType<typeof setInterval> | undefined;

    const record = async () => {
      const position = await nextReading(latest.current, lastRecorded.current, () =>
        Location.getCurrentPositionAsync({ accuracy: Location.Accuracy.High }),
      );
      // Stopped meanwhile, or another call already took this reading.
      if (cancelled || (position && position.timestamp <= lastRecorded.current)) return;
      setGpsLost(!position);
      if (!position) return;
      lastRecorded.current = position.timestamp;
      const { latitude, longitude, speed } = position.coords;
      await enqueue({
        eventId: Crypto.randomUUID(),
        vehicleId: settings.current.vehicleId,
        recordedAt: new Date(position.timestamp).toISOString(), // time of the GPS reading
        lat: latitude,
        lon: longitude,
        speedKmh: Math.min(300, Math.max(0, (speed ?? 0) * 3.6)), // iOS reports -1 when unknown
      });
      setQueued(await pending());
    };

    (async () => {
      const { granted } = await Location.requestForegroundPermissionsAsync();
      if (!granted) {
        setMessage("Se necesita permiso de ubicación");
        setTracking(false);
        return;
      }
      watcher = await Location.watchPositionAsync({ accuracy: Location.Accuracy.High, distanceInterval: 0 }, (p) => {
        const first = !latest.current;
        latest.current = p;
        if (first) record();
      });
      if (cancelled) return watcher.remove();
      // A timer, not GPS events: a parked vehicle must keep reporting.
      timer = setInterval(record, SAMPLE_MS);
    })().catch((e) => setMessage(String(e)));

    return () => {
      cancelled = true;
      watcher?.remove();
      if (timer) clearInterval(timer);
      latest.current = null;
      setGpsLost(false);
    };
  }, [tracking]);

  return { tracking, setTracking, queued, sent, online: network && reachable, message: gpsLost ? "Sin señal GPS: no se registra la posición" : message };
}

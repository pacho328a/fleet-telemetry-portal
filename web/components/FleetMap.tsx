"use client";

import maplibregl, { type GeoJSONSource } from "maplibre-gl";
import "maplibre-gl/dist/maplibre-gl.css";
import { useEffect, useRef, useState } from "react";
import { STATUS_COLOR, status, type Route, type Vehicle, type Zone } from "../lib/fleet";

function circle(z: Zone): GeoJSON.Feature {
  const ring = Array.from({ length: 65 }, (_, i) => {
    const angle = (i / 64) * 2 * Math.PI;
    const dLat = (z.radiusM * Math.sin(angle)) / 111_320;
    const dLon = (z.radiusM * Math.cos(angle)) / (111_320 * Math.cos((z.lat * Math.PI) / 180));
    return [z.lon + dLon, z.lat + dLat];
  });
  return { type: "Feature", properties: { critical: z.critical }, geometry: { type: "Polygon", coordinates: [ring] } };
}

const collection = (features: GeoJSON.Feature[]): GeoJSON.FeatureCollection => ({ type: "FeatureCollection", features });

type Props = { vehicles: Vehicle[]; zones: Zone[]; focus?: Vehicle; route?: Route; onSelect: (id: string) => void };

export default function FleetMap({ vehicles, zones, focus, route, onSelect }: Props) {
  const container = useRef<HTMLDivElement>(null);
  const map = useRef<maplibregl.Map>(null);
  const [ready, setReady] = useState(false);

  useEffect(() => {
    const m = new maplibregl.Map({
      container: container.current!,
      center: [-74.11, 4.67],
      zoom: 11.4,
      style: {
        version: 8,
        sources: {
          osm: {
            type: "raster",
            tiles: ["https://tile.openstreetmap.org/{z}/{x}/{y}.png"],
            tileSize: 256,
            attribution: "© OpenStreetMap",
          },
        },
        layers: [{ id: "osm", type: "raster", source: "osm", paint: { "raster-saturation": -0.7 } }],
      },
    });
    m.addControl(new maplibregl.NavigationControl(), "top-right");
    m.on("load", () => {
      m.addSource("zones", { type: "geojson", data: collection([]) });
      m.addSource("vehicles", { type: "geojson", data: collection([]) });
      const zoneColor: maplibregl.ExpressionSpecification = ["case", ["get", "critical"], "#c53030", "#2b6cb0"];
      m.addLayer({ id: "zone-fill", type: "fill", source: "zones", paint: { "fill-color": zoneColor, "fill-opacity": 0.1 } });
      m.addLayer({ id: "zone-line", type: "line", source: "zones", paint: { "line-color": zoneColor, "line-width": 1.5 } });
      m.addSource("route", { type: "geojson", data: collection([]) });
      m.addLayer({
        id: "route-line",
        type: "line",
        source: "route",
        filter: ["==", ["geometry-type"], "LineString"],
        layout: { "line-cap": "round", "line-join": "round" },
        paint: { "line-color": "#174ea6", "line-width": 4, "line-opacity": 0.85 },
      });
      m.addLayer({
        id: "route-ends",
        type: "circle",
        source: "route",
        filter: ["==", ["geometry-type"], "Point"],
        paint: { "circle-radius": 8, "circle-color": ["get", "color"], "circle-stroke-width": 3, "circle-stroke-color": "#fff" },
      });
      m.addLayer({
        id: "vehicles",
        type: "circle",
        source: "vehicles",
        paint: {
          "circle-radius": ["case", ["get", "selected"], 11, 6],
          "circle-color": ["get", "color"],
          "circle-stroke-width": ["case", ["get", "selected"], 4, 1.5],
          "circle-stroke-color": ["case", ["get", "selected"], "#174ea6", "#fff"],
        },
      });
      m.on("click", "vehicles", (e) => onSelect(e.features![0].properties.id));
      m.on("mouseenter", "vehicles", () => (m.getCanvas().style.cursor = "pointer"));
      m.on("mouseleave", "vehicles", () => (m.getCanvas().style.cursor = ""));
      setReady(true);
    });
    map.current = m;
    return () => m.remove();
  }, []);

  useEffect(() => {
    if (ready) (map.current!.getSource("zones") as GeoJSONSource).setData(collection(zones.map(circle)));
  }, [ready, zones]);

  useEffect(() => {
    if (!ready) return;
    (map.current!.getSource("vehicles") as GeoJSONSource).setData(
      collection(
        vehicles.map((v) => ({
          type: "Feature",
          properties: { id: v.vehicleId, color: STATUS_COLOR[status(v)], selected: v.vehicleId === focus?.vehicleId },
          geometry: { type: "Point", coordinates: [v.lon, v.lat] },
        })),
      ),
    );
  }, [ready, vehicles, focus?.vehicleId]);

  useEffect(() => {
    if (!ready) return;
    const lines = (route?.segments ?? []).map((s) => s.map((p) => [p.lon, p.lat] as [number, number]));
    const all = lines.flat();
    const end = (at: [number, number], color: string): GeoJSON.Feature => ({ type: "Feature", properties: { color }, geometry: { type: "Point", coordinates: at } });
    (map.current!.getSource("route") as GeoJSONSource).setData(
      collection([
        ...lines.filter((l) => l.length > 1).map((l): GeoJSON.Feature => ({ type: "Feature", properties: {}, geometry: { type: "LineString", coordinates: l } })),
        ...(all.length ? [end(all[0], "#16804b"), end(all[all.length - 1], "#c53030")] : []),
      ]),
    );
    if (all.length) {
      const bounds = all.reduce((b, p) => b.extend(p), new maplibregl.LngLatBounds(all[0], all[0]));
      map.current!.fitBounds(bounds, { padding: 60, maxZoom: 16 });
    }
  }, [ready, route]);

  useEffect(() => {
    if (focus) map.current?.flyTo({ center: [focus.lon, focus.lat], zoom: 14 });
    // Only when another vehicle is chosen, not on each position update.
  }, [focus?.vehicleId]);

  return <div ref={container} className="map" />;
}

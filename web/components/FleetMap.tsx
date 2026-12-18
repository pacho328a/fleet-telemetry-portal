"use client";

import maplibregl, { type GeoJSONSource } from "maplibre-gl";
import "maplibre-gl/dist/maplibre-gl.css";
import { useEffect, useRef, useState } from "react";
import { STATUS_COLOR, STATUS_LABEL, status, type Vehicle, type Zone } from "../lib/fleet";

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

export default function FleetMap({ vehicles, zones, focus }: { vehicles: Vehicle[]; zones: Zone[]; focus?: Vehicle }) {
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
      m.addLayer({
        id: "vehicles",
        type: "circle",
        source: "vehicles",
        paint: { "circle-radius": 6, "circle-color": ["get", "color"], "circle-stroke-width": 1.5, "circle-stroke-color": "#fff" },
      });
      m.on("click", "vehicles", (e) => {
        const p = e.features![0].properties;
        // setText, never setHTML: identifiers come from devices.
        new maplibregl.Popup().setLngLat(e.lngLat).setText(`${p.id} · ${p.label} · ${p.speed} km/h`).addTo(m);
      });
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
          properties: { id: v.vehicleId, color: STATUS_COLOR[status(v)], label: STATUS_LABEL[status(v)], speed: Math.round(v.speedKmh) },
          geometry: { type: "Point", coordinates: [v.lon, v.lat] },
        })),
      ),
    );
  }, [ready, vehicles]);

  useEffect(() => {
    if (focus) map.current?.flyTo({ center: [focus.lon, focus.lat], zoom: 14 });
    // Only when another vehicle is chosen, not on each position update.
  }, [focus?.vehicleId]);

  return <div ref={container} className="map" />;
}

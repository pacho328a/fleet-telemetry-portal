// Chaos and load: each virtual user is a vehicle. About 10% of the requests are
// exact duplicates and 5% carry errors.
import http from "k6/http";
import { check, sleep } from "k6";
import exec from "k6/execution";
import { Counter } from "k6/metrics";

const URL = __ENV.INGEST_URL || "http://localhost:8090";
const KEY = __ENV.INGEST_API_KEY || "dev-local-key";
const RUN = __ENV.RUN_ID || "K6";

export const options = {
  scenarios: {
    fleet: { executor: "constant-vus", vus: Number(__ENV.VEHICLES || 300), duration: __ENV.DURATION || "60s" },
  },
  thresholds: {
    checks: ["rate>0.99"],
    "http_req_duration{kind:new}": ["p(95)<500"],
  },
};

const unique = new Counter("fixes_unique_accepted");
const duplicates = new Counter("requests_duplicated");
const faults = new Counter("requests_faulty");

const CRITICAL = [[4.6735, -74.145], [4.698, -74.14], [4.63, -74.156]];
let last; // previous accepted request of this vehicle
let seq = 0;
let lat, lon;

function fix(vehicle, minutesAgo, speed) {
  seq += 1;
  return {
    eventId: `${RUN}-${vehicle}-${seq}`,
    vehicleId: vehicle,
    recordedAt: new Date(Date.now() - minutesAgo * 60000).toISOString(),
    lat,
    lon,
    speedKmh: speed,
  };
}

function post(body, kind, expected, key = KEY) {
  return http.post(`${URL}/v1/positions`, body, {
    headers: { "Content-Type": "application/json", "X-API-Key": key },
    tags: { kind, name: "positions" },
    responseCallback: http.expectedStatuses(expected),
  });
}

export default function () {
  const id = exec.vu.idInTest;
  const vehicle = `${RUN}-${String(id).padStart(4, "0")}`;
  const parkedCritical = id % 20 === 0; // stopped inside a critical zone
  const parked = parkedCritical || id % 10 === 0;

  if (lat === undefined) {
    const zone = CRITICAL[id % CRITICAL.length];
    lat = parkedCritical ? zone[0] : 4.6 + Math.random() * 0.14;
    lon = parkedCritical ? zone[1] : -74.16 + Math.random() * 0.1;
  }

  const dice = Math.random();
  if (dice < 0.1 && last) {
    const res = post(last, "duplicate", 202);
    check(res, { "duplicate accepted": (r) => r.status === 202 });
    duplicates.add(1);
  } else if (dice < 0.15) {
    faults.add(1);
    const bad = { eventId: "x", vehicleId: vehicle, recordedAt: new Date().toISOString(), lat: 999, lon: 0, speedKmh: 0 };
    switch (Math.floor(Math.random() * 3)) {
      case 0:
        check(post("{not json", "fault", 400), { "bad JSON refused": (r) => r.status === 400 });
        break;
      case 1:
        check(post(JSON.stringify({ positions: [bad] }), "fault", 401, "wrong"), { "bad key refused": (r) => r.status === 401 });
        break;
      default:
        check(post(JSON.stringify({ positions: [bad] }), "fault", 202), {
          "invalid fix rejected": (r) => r.json("rejected").length === 1,
        });
    }
  } else {
    if (!parked) {
      lat += (Math.random() - 0.5) * 0.002;
      lon += (Math.random() - 0.5) * 0.002;
    }
    const speed = parked ? 0 : 15 + Math.random() * 45;
    // A parked vehicle starts by syncing what it stored offline: 25 minutes stopped.
    const fixes = parked && seq === 0 ? [25, 15, 5, 0].map((m) => fix(vehicle, m, 0)) : [fix(vehicle, 0, speed)];
    const body = JSON.stringify({ positions: fixes });
    const res = post(body, "new", 202);
    if (check(res, { "fixes accepted": (r) => r.status === 202 && r.json("accepted") === fixes.length })) {
      unique.add(fixes.length);
      last = body;
    }
  }
  sleep(1 + Math.random());
}

export function handleSummary(data) {
  const count = (name) => data.metrics[name]?.values.count ?? 0;
  const summary = {
    run: RUN,
    requests: count("http_reqs"),
    uniqueFixesAccepted: count("fixes_unique_accepted"),
    duplicatedRequests: count("requests_duplicated"),
    faultyRequests: count("requests_faulty"),
    p95Ms: Math.round(data.metrics["http_req_duration{kind:new}"].values["p(95)"]),
    checksRate: data.metrics.checks.values.rate,
  };
  return { stdout: JSON.stringify(summary, null, 2) + "\n", [__ENV.SUMMARY || "summary.json"]: JSON.stringify(summary) };
}

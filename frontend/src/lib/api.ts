import { useEffect, useState } from "react";

export type Point = { lat: number; lon: number };
export type Place = Point & { name?: string };
export type Route = {
  geometry: { coordinates: [number, number][] };
  distance_meters: number;
  duration_seconds: number;
  estimator: string;
  is_estimate: boolean;
};
export type Ride = {
  id: string;
  status: "REQUESTED" | "MATCHED" | "PICKED_UP" | "CANCELLED" | "COMPLETED";
  driver_id: string | null;
  pickup: Point;
  destination: Point;
  requested_at: string;
  pickup_eta_seconds?: number;
  pickup_is_estimate?: boolean;
};
export type Driver = {
  id: string;
  display_name: string;
  available: boolean;
  location: (Point & { is_estimate: boolean; observed_at: string }) | null;
};
export type Options = {
  driver_count: number;
  orders_per_minute: number;
  seed: number;
};
export type Simulation = Options & {
  run_id: string;
  state: "READY" | "PAUSED" | "RUNNING";
  tick: number;
};
export type Frame = {
  run_id: string;
  seq: number;
  server_time: string;
  simulation: Simulation;
  orders: Ride[];
  drivers: Driver[];
};

export const defaults: Options = {
  driver_count: 16,
  orders_per_minute: 2,
  seed: 42,
};
export const coords = (p: Point) => p.lat.toFixed(5) + ", " + p.lon.toFixed(5);
export const point = ({ lat, lon }: Point) => ({ lat, lon });
export const minutes = (s: number) => Math.max(1, Math.ceil(s / 60)) + " min";
export const statusLabel = {
  REQUESTED: "Finding a driver",
  MATCHED: "Driver on the way",
  PICKED_UP: "On the way to destination",
  CANCELLED: "Ride canceled",
  COMPLETED: "Trip completed",
};
export async function request<T>(
  path: string,
  id?: string,
  body?: unknown,
  signal?: AbortSignal,
): Promise<T> {
  const res = await fetch("/api" + path, {
    method: id ? "POST" : "GET",
    signal,
    cache: "no-store",
    headers: id ? { "Content-Type": "application/json", "X-Run-Id": id } : {},
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (!res.ok) {
    const code = (await res.json().catch(() => null))?.error?.code;
    const messages: Record<string, string> = {
      OUTSIDE_AREA: "Choose a location within the Jakarta service area.",
      INVALID_COORDINATES: "Choose two different locations.",
      INVALID_REQUEST: "Check your simulation settings.",
      NOT_RUNNING: "Start the simulation before booking a ride.",
      INVALID_TRANSITION: "The order status has changed. Check your ride.",
      RUN_CHANGED: "The session has changed. Choose your locations again.",
    };
    throw new Error(messages[code] || "The API is unavailable. Try again.");
  }
  return res.json();
}

export function useStream() {
  const [frame, setFrame] = useState<Frame>();
  const [online, setOnline] = useState(false);
  useEffect(() => {
    let source: EventSource | undefined;
    let watchdog: number | undefined;
    function disconnect() {
      source?.close();
      window.clearTimeout(watchdog);
      setOnline(false);
    }
    function connect() {
      disconnect();
      if (!navigator.onLine) return;
      source = new EventSource("/api/events");
      source.addEventListener("snapshot", update);
      source.addEventListener("update", update);
      source.onerror = () => setOnline(false);
    }
    function update(event: MessageEvent) {
      if (event.target !== source || !navigator.onLine) return;
      const data: Frame = JSON.parse(event.data);
      setFrame((prev) =>
        event.type === "snapshot" ||
        !prev ||
        data.run_id !== prev.run_id ||
        data.seq > prev.seq
          ? data
          : prev,
      );
      setOnline(true);
      window.clearTimeout(watchdog);
      watchdog = window.setTimeout(connect, 6500);
    }
    connect();
    window.addEventListener("offline", disconnect);
    window.addEventListener("online", connect);
    return () => {
      window.removeEventListener("offline", disconnect);
      window.removeEventListener("online", connect);
      disconnect();
    };
  }, []);
  return { frame, online };
}

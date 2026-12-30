import L from "leaflet";
import { useEffect, useRef, useState } from "react";
import { Marker, useMap, type MarkerProps } from "react-leaflet";
import type { Driver } from "../lib/api";

type Props = Omit<MarkerProps, "position"> & {
  location: NonNullable<Driver["location"]>;
  running: boolean;
};

// Leaflet rounds marker positions to whole pixels. Apply only the remaining
// fraction to the car, leaving the marker's zoom transform to Leaflet.
function place(map: L.Map, marker: L.Marker, point: L.LatLng) {
  marker.setLatLng(point);
  const car = marker.getElement()?.querySelector("svg");
  if (car) {
    const { x, y } = map.project(point);
    car.style.translate = `${x - Math.round(x)}px ${y - Math.round(y)}px`;
  }
}

export function DriverMarker({ location, running, ...props }: Props) {
  const map = useMap();
  const marker = useRef<L.Marker>(null);
  // A new position prop would make React Leaflet jump straight to the target.
  const [initial] = useState(() => L.latLng(location.lat, location.lon));
  const { lat, lon, observed_at } = location;
  const previous = useRef(Date.parse(observed_at));
  const zooming = useRef(false);

  useEffect(() => {
    const start = () => {
      zooming.current = true;
    };
    const end = () => {
      zooming.current = false;
    };
    map.on("zoomstart", start).on("zoomend", end);
    return () => {
      map.off("zoomstart", start).off("zoomend", end);
    };
  }, [map]);

  useEffect(() => {
    const car = marker.current;
    if (!car) return;
    const from = car.getLatLng();
    const to = L.latLng(lat, lon);
    const observed = Date.parse(observed_at);
    const interval = observed - previous.current;
    previous.current = observed;

    // A long gap usually means a reconnect. Don't replay a stale journey.
    const reduced = window.matchMedia(
      "(prefers-reduced-motion: reduce)",
    ).matches;
    const duration =
      !from.equals(to) &&
      running &&
      !reduced &&
      interval > 0 &&
      interval <= 3000
        ? interval
        : 0;
    let elapsed = 0;
    let last = performance.now();
    let frame: number;

    const animate = (now: number) => {
      if (!zooming.current) {
        elapsed += Math.max(0, now - last);
        const t = duration ? Math.min(1, elapsed / duration) : 1;
        place(
          map,
          car,
          t === 1
            ? to
            : L.latLng(
                from.lat + (to.lat - from.lat) * t,
                from.lng + (to.lng - from.lng) * t,
              ),
        );
        if (t === 1) return;
      }
      // Zoom time must not turn into a large catch-up step on zoomend.
      last = now;
      frame = requestAnimationFrame(animate);
    };
    frame = requestAnimationFrame(animate);
    return () => cancelAnimationFrame(frame);
  }, [map, lat, lon, observed_at, running]);

  return <Marker ref={marker} position={initial} {...props} />;
}

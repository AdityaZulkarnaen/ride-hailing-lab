"use client";

import L from "leaflet";
import {
  MapContainer,
  Marker,
  Polyline,
  Polygon,
  Tooltip,
  Popup,
  TileLayer,
  useMap,
  useMapEvents,
} from "react-leaflet";
import { useEffect, useState } from "react";
import { Crosshair, Minus, Plus } from "lucide-react";
import { DriverMarker } from "./DriverMarker";
import {
  coords,
  multiplier,
  statusLabel,
  type Frame,
  type Point,
  type Route,
} from "../lib/api";

type Props = {
  frame?: Frame;
  route?: Route;
  pickup?: Point;
  destination?: Point;
  onPick: (p: Point) => void;
  onInspect: (id: string) => void;
  selected?: string;
  picking: boolean;
};
const center: L.LatLngTuple = [-6.188, 106.827];
const latlng = (p: Point): L.LatLngTuple => [p.lat, p.lon];
function icon(kind: string, svg: string, anchor = 17) {
  return L.divIcon({
    className: "map-pin " + kind,
    html: svg,
    iconSize: [34, 34],
    iconAnchor: [17, anchor],
    popupAnchor: [0, -20],
  });
}
function car(color: string) {
  return icon(
    "vehicle",
    `<svg viewBox="0 0 34 34" aria-hidden="true"><circle cx="17" cy="17" r="15" fill="${color}" stroke="white" stroke-width="2.4"/><g fill="none" stroke="white" stroke-width="1.65" stroke-linejoin="round"><path d="M9 17l2.5-5h11l2.5 5v5H9zM9 17h16M11 22v2m12-2v2M11 19.5h2m8 0h2"/></g></svg>`,
  );
}
const vehicles = {
  available: car("#00835e"),
  MATCHED: car("#1460c6"),
  PICKED_UP: car("#7746bd"),
};
const person = icon(
  "passenger",
  '<svg viewBox="0 0 34 34"><circle cx="17" cy="17" r="13" fill="#c65a10" stroke="white" stroke-width="2"/><circle cx="17" cy="13" r="3" fill="white"/><path d="M11 23q0-10 12 0" fill="white"/></svg>',
);
const pin = (destination: boolean) =>
  icon(
    "waypoint",
    `<svg viewBox="0 0 34 34"><path d="M17 33S4 21 4 14a13 13 0 1 1 26 0c0 7-13 19-13 19Z" fill="${destination ? "#df5935" : "#00684f"}" stroke="white" stroke-width="2"/>${destination ? '<rect x="12" y="9" width="10" height="10" rx="2" fill="white"/>' : '<circle cx="17" cy="14" r="5" fill="white"/>'}</svg>`,
    33,
  );
const origin = pin(false),
  end = pin(true);
const waitingPassenger = icon(
  "waypoint passenger",
  '<svg viewBox="0 0 34 34"><path d="M17 33S4 21 4 14a13 13 0 1 1 26 0c0 7-13 19-13 19Z" fill="#00684f" stroke="white" stroke-width="2"/><circle cx="17" cy="10" r="3.5" fill="white"/><path d="M10 20q0-11 14 0Z" fill="white"/></svg>',
  33,
);

function Interactions({ onPick, route, picking }: Props) {
  const map = useMapEvents({
    click(ev) {
      if (picking) onPick({ lat: ev.latlng.lat, lon: ev.latlng.lng });
    },
  });
  useEffect(() => {
    const resize = new ResizeObserver(() => map.invalidateSize());
    resize.observe(map.getContainer());
    return () => resize.disconnect();
  }, [map]);
  useEffect(() => {
    if (!route) return;
    const bounds = L.latLngBounds(
      route.geometry.coordinates.map(([lon, lat]) => [lat, lon]),
    );
    map.fitBounds(bounds, {
      paddingTopLeft: [35, 100],
      paddingBottomRight: [55, 65],
      maxZoom: 16,
      animate: false,
    });
  }, [map, route]);
  return null;
}
function Tools() {
  const map = useMap();
  return (
    <div
      className="map-tools"
      ref={(el) => {
        if (el) L.DomEvent.disableClickPropagation(el);
      }}
    >
      <button
        title="Center on Jakarta"
        aria-label="Center on Jakarta"
        onClick={() => map.setView(center, 14)}
      >
        <Crosshair size={19} />
      </button>
      <div>
        <button aria-label="Zoom in" onClick={() => map.zoomIn()}>
          <Plus size={19} />
        </button>
        <button aria-label="Zoom out" onClick={() => map.zoomOut()}>
          <Minus size={19} />
        </button>
      </div>
    </div>
  );
}
export default function JakartaMap(props: Props) {
  const { frame, route, pickup, destination, selected } = props;
  const [tileError, setTileError] = useState(false);
  const assignments = new Map(frame?.orders.map((o) => [o.driver_id, o]));
  const path =
    route?.geometry.coordinates.map(
      ([lon, lat]): L.LatLngTuple => [lat, lon],
    ) ?? [];
  return (
    <MapContainer
      className={props.picking ? "picking" : ""}
      center={center}
      zoom={14}
      minZoom={10}
      maxZoom={19}
      zoomControl={false}
      maxBounds={[
        [-6.46, 106.57],
        [-6.0, 107.08],
      ]}
      maxBoundsViscosity={1}
    >
      <TileLayer
        url="https://tile.openstreetmap.org/{z}/{x}/{y}.png"
        attribution='<a href="https://www.openstreetmap.org/copyright" target="_blank" rel="noopener noreferrer">© OpenStreetMap contributors</a>'
        eventHandlers={{
          tileerror: () => setTileError(true),
          tileload: () => setTileError(false),
        }}
      />
      <Interactions {...props} />
      <Tools />
      {tileError && (
        <div className="tile-error">
          Map tiles failed to load. Check your connection.
        </div>
      )}
      {frame?.surge_cells.map((zone) => {
        const high = zone.surge_bps >= 15000;
        return (
          <Polygon
            key={zone.cell_id}
            positions={zone.polygon.map(latlng)}
            interactive={false}
            pathOptions={{
              color: high ? "#b43c1f" : "#b96a0b",
              fillColor: high ? "#f97350" : "#ffbd50",
              fillOpacity: 0.28,
              weight: 1.5,
            }}
          >
            <Tooltip permanent direction="center" className="surge-label">
              {multiplier(zone.surge_bps)}
            </Tooltip>
          </Polygon>
        );
      })}
      {route && (
        <>
          <Polyline
            positions={path}
            pathOptions={{ color: "#fff", weight: 9, opacity: 0.95 }}
          />
          <Polyline
            positions={path}
            pathOptions={{
              color: "#00694e",
              weight: 5,
              dashArray: route.is_estimate ? "10 9" : undefined,
            }}
          />
        </>
      )}
      {frame?.drivers.map((d) => {
        if (!d.location) return null;
        const ride = assignments.get(d.id);
        const state =
          ride?.status === "PICKED_UP"
            ? "PICKED_UP"
            : ride
              ? "MATCHED"
              : "available";
        return (
          <DriverMarker
            key={frame.run_id + d.id}
            icon={vehicles[state]}
            location={d.location}
            running={frame.simulation.state === "RUNNING"}
            title={d.display_name}
            zIndexOffset={ride?.id === selected && selected ? 600 : 0}
          >
            <Popup>
              <strong>{d.display_name}</strong>
              <br />
              {ride ? statusLabel[ride.status] : "Available"}
              {d.location.is_estimate ? " · Estimate" : ""}
              {ride && (
                <button
                  className="popup-action"
                  onClick={() => props.onInspect(ride.id)}
                >
                  View trip
                </button>
              )}
            </Popup>
          </DriverMarker>
        );
      })}
      {frame?.orders
        .filter((o) => o.status !== "PICKED_UP")
        .map((o) => (
          <Marker
            key={o.id}
            icon={o.id === selected ? waitingPassenger : person}
            zIndexOffset={o.id === selected ? 650 : 0}
            position={latlng(o.pickup)}
            title="Waiting passenger"
          >
            <Popup>
              <strong>{statusLabel[o.status]}</strong>
              <br />
              {coords(o.pickup)}
              <button
                className="popup-action"
                onClick={() => props.onInspect(o.id)}
              >
                View trip
              </button>
            </Popup>
          </Marker>
        ))}
      {pickup &&
        !frame?.orders.some(
          (o) => o.id === selected && o.status !== "PICKED_UP",
        ) && (
          <Marker
            position={latlng(pickup)}
            icon={origin}
            zIndexOffset={500}
            title="Pickup"
          />
        )}
      {destination && (
        <Marker
          position={latlng(destination)}
          icon={end}
          zIndexOffset={500}
          title="Destination"
        />
      )}
    </MapContainer>
  );
}

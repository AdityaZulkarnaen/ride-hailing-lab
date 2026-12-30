"use client";

import dynamic from "next/dynamic";
import { useEffect, useRef, useState } from "react";
import {
  ArrowDownUp,
  ArrowRight,
  CarFront,
  Check,
  ChevronRight,
  Clock3,
  Flag,
  Landmark,
  List,
  MapPin,
  Navigation,
  Play,
  Route as RouteIcon,
  SlidersHorizontal,
  TrainFront,
  Trees,
  X,
} from "lucide-react";
import { FareDetails, useCountdown } from "../components/Fare";
import { TripUpdates } from "../components/TripUpdates";
import { Controls } from "../components/Controls";
import {
  coords,
  defaults,
  minutes,
  point,
  rupiah,
  type Quote,
  type Zone,
  request,
  statusLabel,
  useStream,
  type Frame,
  type Options,
  type Place,
  type Ride,
  type Route,
  type Simulation,
} from "../lib/api";

const JakartaMap = dynamic(() => import("../components/Map"), { ssr: false });
const places = [
  {
    name: "National Monument",
    area: "Gambir",
    lat: -6.1754,
    lon: 106.8272,
    Icon: Landmark,
  },
  {
    name: "Hotel Indonesia Roundabout",
    area: "Menteng",
    lat: -6.195,
    lon: 106.823,
    Icon: MapPin,
  },
  {
    name: "Gambir Station",
    area: "Gambir",
    lat: -6.1768,
    lon: 106.8305,
    Icon: TrainFront,
  },
  {
    name: "Suropati Park",
    area: "Menteng",
    lat: -6.1994,
    lon: 106.8321,
    Icon: Trees,
  },
];
const liveLabels = { READY: "Ready", RUNNING: "Running", PAUSED: "Paused" };

function Activity({ frame }: { frame: Frame }) {
  const counts = [
    ["Available", "available", frame.drivers.filter((d) => d.available).length],
    [
      "Picking up",
      "pickup",
      frame.orders.filter((o) => o.status === "MATCHED").length,
    ],
    [
      "On trip",
      "enroute",
      frame.orders.filter((o) => o.status === "PICKED_UP").length,
    ],
    [
      "Waiting",
      "waiting",
      frame.orders.filter((o) => o.status === "REQUESTED").length,
    ],
  ];
  return (
    <div className="activity surface">
      {counts.map(([label, kind, n]) => (
        <span key={label}>
          <i className={"dot " + kind} />
          <b>{n}</b>
          {label}
        </span>
      ))}
    </div>
  );
}

export default function Home() {
  const { frame, online } = useStream();
  const [settings, setSettings] = useState(false);
  const [showList, setShowList] = useState(false);
  const [pickup, setPickup] = useState<Place>();
  const [destination, setDestination] = useState<Place>();
  const [focus, setFocus] = useState<"pickup" | "destination">("pickup");
  const [route, setRoute] = useState<Route>();
  const [quote, setQuote] = useState<Quote & { deadline: number }>();
  const seconds = useCountdown(quote?.deadline);
  const [routing, setRouting] = useState(false);
  const [retry, setRetry] = useState(0);
  const [ride, setRide] = useState<Ride>();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const [manual, setManual] = useState(false);
  const session = frame?.simulation;
  const id = session?.run_id;
  const active = frame?.orders.find((o) => o.id === ride?.id);
  const current = active && ride?.status !== "CANCELLED" ? active : ride;
  const driver = frame?.drivers.find((d) => d.id === current?.driver_id);
  const running = session?.state === "RUNNING";
  const canQuote = running && frame?.pricing_ready && !current;
  const terminal =
    current?.status === "CANCELLED" || current?.status === "COMPLETED";
  const isPickup = focus === "pickup";

  function clear() {
    setRide(undefined);
    setPickup(undefined);
    setDestination(undefined);
    setRoute(undefined);
    setQuote(undefined);
    setFocus("pickup");
    setManual(false);
    setError("");
    setShowList(false);
  }
  const previousRun = useRef(id);
  useEffect(() => {
    // Keep locations selected while waiting for the first SSE snapshot.
    if (previousRun.current && previousRun.current !== id) clear();
    previousRun.current = id;
  }, [id]);
  useEffect(() => {
    function escape(e: KeyboardEvent) {
      if (e.key === "Escape") {
        setSettings(false);
        setShowList(false);
        setManual(false);
      }
    }
    window.addEventListener("keydown", escape);
    return () => window.removeEventListener("keydown", escape);
  }, []);

  useEffect(() => {
    if (!pickup || !destination || !id) {
      setRouting(false);
      return;
    }
    // Keep the locked price across SSE updates, pauses and reconnects.
    if (quote || (current && route)) return;
    const controller = new AbortController();
    const started = Date.now();
    setRouting(true);
    request<Quote | Route>(
      canQuote ? "/quotes" : "/routes",
      id,
      { pickup: point(pickup), destination: point(destination) },
      controller.signal,
    )
      .then((data) => {
        if (controller.signal.aborted) return;
        setError("");
        if ("quote_id" in data) {
          const lifetime =
            Date.parse(data.expires_at) - Date.parse(data.created_at);
          setQuote({ ...data, deadline: started + lifetime });
          setRoute(data.route);
        } else {
          setRoute(data);
        }
      })
      .catch((e) => {
        if (!controller.signal.aborted) setError(e.message);
      })
      .finally(() => {
        if (!controller.signal.aborted) setRouting(false);
      });
    return () => controller.abort();
  }, [pickup, destination, id, retry, canQuote]);

  // Terminal orders leave the active snapshot. Read the server's final state.
  useEffect(() => {
    if (!ride || active || terminal || !online) return;
    const controller = new AbortController();
    request<Ride>("/orders/" + ride.id, undefined, undefined, controller.signal)
      .then((o) => {
        if (!controller.signal.aborted) setRide(o);
      })
      .catch(() => {
        if (!controller.signal.aborted)
          setError("Trip status is currently unavailable.");
      });
    return () => controller.abort();
  }, [ride?.id, active?.id, terminal, online, frame?.seq]);

  function choose(p: Place) {
    if (current) return;
    setRoute(undefined);
    setQuote(undefined);
    setError("");
    setManual(false);
    if (isPickup) {
      setPickup(p);
      setFocus("destination");
    } else {
      setDestination(p);
      if (!pickup) setFocus("pickup");
    }
  }
  function inspect(order: Ride) {
    setError("");
    setShowList(false);
    setManual(false);
    setRide(order);
    setRoute(undefined);
    setQuote(undefined);
    setPickup(order.pickup);
    setDestination(order.destination);
  }
  async function perform(fn: () => Promise<void>) {
    if (pending || !id) return;
    setError("");
    setPending(true);
    try {
      await fn();
    } catch (e) {
      setError(
        e instanceof Error ? e.message : "Could not connect to the API.",
      );
    } finally {
      setPending(false);
    }
  }
  function control(action: "start" | "pause" | "reset", options?: Options) {
    perform(async () => {
      await request<Simulation>("/simulation/" + action, id, options);
      if (action === "reset") clear();
      setSettings(false);
    });
  }
  function book() {
    if (!quote || !seconds) return;
    perform(async () => {
      const order = await request<Ride>("/orders", id, {
        quote_id: quote.quote_id,
      });
      setRide(order);
      setQuote(undefined);
    });
  }
  function refreshFare() {
    setQuote(undefined);
    setRoute(undefined);
    setRetry(retry + 1);
    setError("");
  }
  function spike() {
    if (!frame || !pickup) return;
    perform(async () => {
      const [zone] = await request<Zone[]>(
        "/surge?lat=" + pickup.lat + "&lon=" + pickup.lon,
      );
      await request("/simulation/spikes", id, {
        cell_id: zone.cell_id,
        extra_orders_per_minute: frame.spike_orders_per_minute,
        duration_seconds: frame.spike_duration_seconds,
      });
      setSettings(false);
    });
  }
  function locationInput(kind: "pickup" | "destination", place?: Place) {
    const first = kind === "pickup";
    return (
      <button
        className={"location " + (focus === kind && !current ? "selected" : "")}
        onClick={() => {
          setFocus(kind);
          setManual(false);
        }}
        disabled={!!current || pending}
      >
        <span className={first ? "point-icon start" : "point-icon finish"} />
        <span>
          <small>{first ? "Pickup" : "Destination"}</small>
          <strong>
            {place
              ? place.name || coords(place)
              : first
                ? "Choose pickup"
                : "Choose destination"}
          </strong>
        </span>
      </button>
    );
  }
  return (
    <main>
      <header>
        <div className="brand">
          <span className="brand-mark">
            <Navigation fill="currentColor" size={23} />
          </span>
          Ride-Hailing Lab
        </div>
        <span className="city">
          <MapPin size={16} />
          Jakarta
        </span>
        <div className="ml-auto flex items-center gap-4">
          <div className="connection" role="status">
            <i className={"dot " + (online ? "available" : "waiting")} />
            {online ? "Connected" : frame ? "Reconnecting" : "Connecting"}
          </div>
          <button
            className={"control-btn " + (settings ? "opened" : "")}
            aria-label="Simulation controls"
            aria-expanded={settings}
            disabled={!session}
            onClick={() => {
              setSettings(!settings);
              setShowList(false);
            }}
          >
            <SlidersHorizontal size={17} />
            <span>Simulation controls</span>
          </button>
        </div>
      </header>
      <div className="workspace">
        <section className="map-space" aria-label="Jakarta map">
          <JakartaMap
            frame={frame}
            pickup={pickup}
            destination={destination}
            route={route}
            onPick={choose}
            picking={!current && !settings && !pending}
            selected={current?.id}
            onInspect={(key) => {
              const o = frame?.orders.find((r) => r.id === key);
              if (o) inspect(o);
            }}
          />
          {frame && <Activity frame={frame} />}
          <button
            className="orders-btn surface"
            onClick={() => {
              setShowList(!showList);
              setSettings(false);
            }}
            aria-expanded={showList}
          >
            <List size={18} />
            Active orders <b>{frame?.orders.length ?? 0}</b>
          </button>
          {showList && (
            <div className="order-list surface">
              <div className="row between">
                <h3>Active orders</h3>
                <button
                  className="icon-btn"
                  aria-label="Close list"
                  onClick={() => setShowList(false)}
                >
                  <X />
                </button>
              </div>
              {!frame?.orders.length && <p>No active orders.</p>}
              {frame?.orders.map((o) => (
                <button key={o.id} onClick={() => inspect(o)}>
                  <span>#{o.id.slice(0, 6)}</span>
                  {statusLabel[o.status]}
                  <ChevronRight size={15} />
                </button>
              ))}
            </div>
          )}
          {settings && session && frame && (
            <Controls
              key={session.state}
              simulation={session}
              close={() => setSettings(false)}
              control={control}
              onSpike={spike}
              hasPickup={!!pickup}
              frame={frame}
              pending={pending}
            />
          )}
        </section>
        <section className={route ? "booking has-route" : "booking"}>
          <div className="scroll">
            <div className="row between">
              <h1>{current ? "Your trip" : "Where to?"}</h1>
              {(pickup || destination) && !pending && (
                <button onClick={clear} className="text-btn">
                  {current ? "Book another" : "Clear"}
                </button>
              )}
            </div>
            <p className="intro">
              {current
                ? terminal
                  ? "Review your trip details."
                  : "Follow your ride on the map."
                : "Select points on the map or use a shortcut."}
            </p>
            <div className="stops">
              {locationInput("pickup", pickup)}
              {!current && (
                <button
                  className="swap"
                  aria-label="Swap locations"
                  disabled={pending || (!pickup && !destination)}
                  onClick={() => {
                    setPickup(destination);
                    setDestination(pickup);
                    setRoute(undefined);
                    setQuote(undefined);
                    setFocus(pickup && !destination ? "pickup" : "destination");
                    setError("");
                  }}
                >
                  <ArrowDownUp size={16} />
                </button>
              )}
              {locationInput("destination", destination)}
            </div>
            {!current && (
              <button className="manual-btn" onClick={() => setManual(!manual)}>
                {manual ? "Hide coordinates" : "Enter coordinates"}
              </button>
            )}
            {manual && !current && (
              <form
                className="coordinates"
                key={focus}
                onSubmit={(ev) => {
                  ev.preventDefault();
                  const values = new FormData(ev.currentTarget);
                  choose({
                    lat: Number(values.get("lat")),
                    lon: Number(values.get("lon")),
                  });
                }}
              >
                <input
                  name="lat"
                  type="number"
                  aria-label="Latitude"
                  required
                  step="any"
                  min={-6.38}
                  max={-6.080001}
                  placeholder="-6.1754"
                />
                <input
                  name="lon"
                  type="number"
                  aria-label="Longitude"
                  required
                  step="any"
                  min={106.68}
                  max={106.979999}
                  placeholder="106.8272"
                />
                <button aria-label="Use coordinates">
                  <Check size={18} />
                </button>
              </form>
            )}
            {current && (
              <div className="ride-status" role="status">
                <div className="row gap-2">
                  <CarFront size={20} />
                  <strong>{statusLabel[current.status]}</strong>
                </div>
                <p>
                  Order #{current.id.slice(0, 6)} · {rupiah(current.fare_idr)}
                  {driver ? " · " + driver.display_name : ""}
                </p>
                {current.status === "MATCHED" && (
                  <p>
                    Pickup ETA {minutes(current.pickup_eta_seconds ?? 0)}
                    {current.pickup_is_estimate ? " · Estimate" : ""}
                  </p>
                )}
              </div>
            )}
            {current && frame && (
              <TripUpdates
                key={current.id}
                ride={current}
                frame={frame}
                online={online}
              />
            )}
            {routing && <p className="notice">Calculating route…</p>}
            {route && (
              <section className="summary">
                <h3>Trip details</h3>
                <div className="figures">
                  <div>
                    <span>
                      <RouteIcon size={16} />
                      Distance
                    </span>
                    <strong>
                      {(route.distance_meters / 1000).toLocaleString("en-US", {
                        maximumFractionDigits: 2,
                      })}{" "}
                      km
                    </strong>
                  </div>
                  <div>
                    <span>
                      <Clock3 size={16} />
                      Duration
                    </span>
                    <strong>{minutes(route.duration_seconds)}</strong>
                  </div>
                </div>
                <p className={route.is_estimate ? "warning" : ""}>
                  {route.is_estimate
                    ? "Straight-line estimate. Road routing is unavailable."
                    : "Driving route via OSRM"}
                </p>
              </section>
            )}
            {quote && !current && <FareDetails fare={quote.fare} />}
            {running && !frame?.pricing_ready && !quote && !current && (
              <p className="notice" role="status">
                Waiting for fresh demand data…
              </p>
            )}
            {!current && (!pickup || !destination) && (
              <section className="quick">
                <h3>Quick picks</h3>
                {places.map(({ Icon, area, ...place }) => (
                  <button
                    key={place.name}
                    onClick={() => choose(place)}
                    disabled={pending}
                  >
                    <span className="place-icon">
                      <Icon size={19} />
                    </span>
                    <span className="place-name">
                      {place.name}
                      <small>{area}, Central Jakarta</small>
                    </span>
                    <ChevronRight className="ml-auto" size={16} />
                  </button>
                ))}
              </section>
            )}
            {error && (
              <p role="alert" className="warning">
                {error}
                {pickup && destination && !quote && !current && (
                  <button
                    className="text-btn ml-2"
                    onClick={() => {
                      setRetry(retry + 1);
                      setError("");
                    }}
                  >
                    Try again
                  </button>
                )}
              </p>
            )}
          </div>
          <footer>
            {quote && !current ? (
              <div className="quote-total row between">
                <span className={seconds ? "" : "expired"}>
                  {seconds ? "Fare locked · " + seconds + "s" : "Fare expired"}
                </span>
                <strong>{rupiah(quote.fare.total_idr)}</strong>
              </div>
            ) : (
              <div className="session-line">
                <span>
                  Simulation{" "}
                  {session ? liveLabels[session.state].toLowerCase() : ""}
                </span>
                <span>
                  {session?.state === "READY"
                    ? defaults.driver_count
                    : (session?.driver_count ?? 0)}{" "}
                  {session?.driver_count === 1 ? "driver" : "drivers"} ·{" "}
                  {session?.state === "READY"
                    ? defaults.orders_per_minute
                    : (session?.orders_per_minute ?? 0)}{" "}
                  orders/min
                </span>
              </div>
            )}
            {!running && !terminal ? (
              <button
                className="primary"
                disabled={!online || pending}
                onClick={() =>
                  control(
                    "start",
                    session?.state === "READY" ? defaults : undefined,
                  )
                }
              >
                <Play />
                {session?.state === "PAUSED"
                  ? "Resume simulation"
                  : "Start simulation"}
              </button>
            ) : !current && quote && !seconds ? (
              <button
                className="primary"
                disabled={!online || pending}
                onClick={refreshFare}
              >
                Refresh fare
              </button>
            ) : !current ? (
              <button
                className="primary"
                disabled={!online || pending || !quote || !seconds}
                onClick={book}
              >
                Book ride
                <ArrowRight />
              </button>
            ) : terminal ? (
              <button className="primary" onClick={clear}>
                <Flag />
                New trip
              </button>
            ) : current.status !== "PICKED_UP" ? (
              <button
                className="secondary danger"
                disabled={pending || !online}
                onClick={() =>
                  perform(async () =>
                    setRide(
                      await request<Ride>(
                        "/orders/" + current.id + "/cancel",
                        id,
                      ),
                    ),
                  )
                }
              >
                Cancel ride
              </button>
            ) : (
              <button className="secondary" onClick={() => setShowList(true)}>
                View active orders
              </button>
            )}
          </footer>
        </section>
      </div>
    </main>
  );
}

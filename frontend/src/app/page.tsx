"use client";

import dynamic from "next/dynamic";
import { useEffect, useState } from "react";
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
import { Controls } from "../components/Controls";
import {
  coords,
  defaults,
  minutes,
  point,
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
    name: "Monumen Nasional",
    area: "Gambir",
    lat: -6.1754,
    lon: 106.8272,
    Icon: Landmark,
  },
  {
    name: "Bundaran HI",
    area: "Menteng",
    lat: -6.195,
    lon: 106.823,
    Icon: MapPin,
  },
  {
    name: "Stasiun Gambir",
    area: "Gambir",
    lat: -6.1768,
    lon: 106.8305,
    Icon: TrainFront,
  },
  {
    name: "Taman Suropati",
    area: "Menteng",
    lat: -6.1994,
    lon: 106.8321,
    Icon: Trees,
  },
];
const liveLabels = { READY: "Siap", RUNNING: "Berjalan", PAUSED: "Dijeda" };

function Activity({ frame }: { frame: Frame }) {
  const counts = [
    ["Tersedia", "available", frame.drivers.filter((d) => d.available).length],
    [
      "Menjemput",
      "pickup",
      frame.orders.filter((o) => o.status === "MATCHED").length,
    ],
    [
      "Mengantar",
      "enroute",
      frame.orders.filter((o) => o.status === "PICKED_UP").length,
    ],
    [
      "Menunggu",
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
  const terminal =
    current?.status === "CANCELLED" || current?.status === "COMPLETED";
  const isPickup = focus === "pickup";

  function clear() {
    setRide(undefined);
    setPickup(undefined);
    setDestination(undefined);
    setRoute(undefined);
    setFocus("pickup");
    setManual(false);
    setError("");
    setShowList(false);
  }
  useEffect(() => {
    clear();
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
    const controller = new AbortController();
    setRouting(true);
    request<Route>(
      "/routes",
      id,
      { pickup: point(pickup), destination: point(destination) },
      controller.signal,
    )
      .then((data) => {
        if (!controller.signal.aborted) setRoute(data);
      })
      .catch((e) => {
        if (!controller.signal.aborted) setError(e.message);
      })
      .finally(() => {
        if (!controller.signal.aborted) setRouting(false);
      });
    return () => controller.abort();
  }, [pickup, destination, id, retry]);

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
          setError("Status perjalanan belum tersedia.");
      });
    return () => controller.abort();
  }, [ride?.id, active?.id, terminal, online, frame?.seq]);

  function choose(p: Place) {
    if (current) return;
    setRoute(undefined);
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
      setError(e instanceof Error ? e.message : "Gagal terhubung ke API.");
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
    if (!pickup || !destination || !route) return;
    perform(async () =>
      setRide(
        await request<Ride>("/orders", id, {
          pickup: point(pickup),
          destination: point(destination),
        }),
      ),
    );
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
          <small>{first ? "Titik jemput" : "Tujuan"}</small>
          <strong>
            {place
              ? place.name || coords(place)
              : first
                ? "Pilih titik jemput"
                : "Pilih tujuan"}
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
            {online
              ? "Terhubung"
              : frame
                ? "Menyambungkan ulang"
                : "Menghubungkan"}
          </div>
          <button
            className={"control-btn " + (settings ? "opened" : "")}
            aria-label="Kontrol simulasi"
            aria-expanded={settings}
            disabled={!session}
            onClick={() => {
              setSettings(!settings);
              setShowList(false);
            }}
          >
            <SlidersHorizontal size={17} />
            <span>Kontrol simulasi</span>
          </button>
        </div>
      </header>
      <div className="workspace">
        <section className="map-space" aria-label="Peta Jakarta">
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
            Order aktif <b>{frame?.orders.length ?? 0}</b>
          </button>
          {showList && (
            <div className="order-list surface">
              <div className="row between">
                <h3>Order aktif</h3>
                <button
                  className="icon-btn"
                  aria-label="Tutup daftar"
                  onClick={() => setShowList(false)}
                >
                  <X />
                </button>
              </div>
              {!frame?.orders.length && <p>Belum ada order aktif.</p>}
              {frame?.orders.map((o) => (
                <button key={o.id} onClick={() => inspect(o)}>
                  <span>#{o.id.slice(0, 6)}</span>
                  {statusLabel[o.status]}
                  <ChevronRight size={15} />
                </button>
              ))}
            </div>
          )}
          {settings && session && (
            <Controls
              key={session.state}
              simulation={session}
              close={() => setSettings(false)}
              control={control}
              pending={pending}
            />
          )}
        </section>
        <section className="booking">
          <div className="scroll">
            <div className="row between">
              <h1>{current ? "Perjalanan" : "Mau ke mana?"}</h1>
              {(pickup || destination) && !pending && (
                <button onClick={clear} className="text-btn">
                  {current ? "Pesan lagi" : "Hapus"}
                </button>
              )}
            </div>
            <p className="intro">
              {current
                ? "Pantau status perjalanan di peta."
                : "Pilih titik di peta atau gunakan lokasi cepat."}
            </p>
            <div className="stops">
              {locationInput("pickup", pickup)}
              {!current && (
                <button
                  className="swap"
                  aria-label="Tukar lokasi"
                  disabled={pending || (!pickup && !destination)}
                  onClick={() => {
                    setPickup(destination);
                    setDestination(pickup);
                    setRoute(undefined);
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
                {manual ? "Tutup input koordinat" : "Masukkan koordinat"}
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
                  aria-label="Lintang"
                  required
                  step="any"
                  min={-6.38}
                  max={-6.080001}
                  placeholder="-6.1754"
                />
                <input
                  name="lon"
                  type="number"
                  aria-label="Bujur"
                  required
                  step="any"
                  min={106.68}
                  max={106.979999}
                  placeholder="106.8272"
                />
                <button aria-label="Gunakan koordinat">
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
                  Order #{current.id.slice(0, 6)}
                  {driver ? " · " + driver.display_name : ""}
                </p>
                {current.status === "MATCHED" && (
                  <p>
                    ETA jemput {minutes(current.pickup_eta_seconds ?? 0)}
                    {current.pickup_is_estimate ? " · Perkiraan" : ""}
                  </p>
                )}
              </div>
            )}
            {routing && <p className="notice">Menghitung rute…</p>}
            {route && (
              <section className="summary">
                <h3>Rute perjalanan</h3>
                <div className="figures">
                  <div>
                    <span>
                      <RouteIcon size={16} />
                      Jarak
                    </span>
                    <strong>
                      {(route.distance_meters / 1000).toLocaleString("id-ID", {
                        maximumFractionDigits: 2,
                      })}{" "}
                      km
                    </strong>
                  </div>
                  <div>
                    <span>
                      <Clock3 size={16} />
                      Durasi
                    </span>
                    <strong>{minutes(route.duration_seconds)}</strong>
                  </div>
                </div>
                <p className={route.is_estimate ? "warning" : ""}>
                  {route.is_estimate
                    ? "Perkiraan garis lurus. Rute jalan belum tersedia."
                    : "Rute mobil melalui OSRM"}
                </p>
              </section>
            )}
            {!current && (!pickup || !destination) && (
              <section className="quick">
                <h3>Lokasi cepat</h3>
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
                      <small>{area}, Jakarta Pusat</small>
                    </span>
                    <ChevronRight className="ml-auto" size={16} />
                  </button>
                ))}
              </section>
            )}
            {error && (
              <p role="alert" className="warning">
                {error}
                {pickup && destination && !route && (
                  <button
                    className="text-btn ml-2"
                    onClick={() => {
                      setRetry(retry + 1);
                      setError("");
                    }}
                  >
                    Coba lagi
                  </button>
                )}
              </p>
            )}
          </div>
          <footer>
            <div className="session-line">
              <span>
                Simulasi{" "}
                {session ? liveLabels[session.state].toLowerCase() : ""}
              </span>
              <span>
                {session?.state === "READY"
                  ? defaults.driver_count
                  : (session?.driver_count ?? 0)}{" "}
                driver ·{" "}
                {session?.state === "READY"
                  ? defaults.orders_per_minute
                  : (session?.orders_per_minute ?? 0)}{" "}
                order/menit
              </span>
            </div>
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
                  ? "Lanjutkan simulasi"
                  : "Mulai simulasi"}
              </button>
            ) : !current ? (
              <button
                className="primary"
                disabled={!online || pending || !route}
                onClick={book}
              >
                Pesan perjalanan
                <ArrowRight />
              </button>
            ) : terminal ? (
              <button className="primary" onClick={clear}>
                <Flag />
                Perjalanan baru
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
                Batalkan pesanan
              </button>
            ) : (
              <button className="secondary" onClick={() => setShowList(true)}>
                Lihat order aktif
              </button>
            )}
          </footer>
        </section>
      </div>
    </main>
  );
}

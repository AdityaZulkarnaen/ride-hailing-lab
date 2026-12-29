import { Pause, Play, RotateCcw, X } from "lucide-react";
import { useState } from "react";
import { defaults, type Options, type Simulation } from "../lib/api";

type Props = {
  simulation: Simulation;
  pending: boolean;
  close: () => void;
  control: (action: "start" | "pause" | "reset", options?: Options) => void;
};

export function Controls({ simulation: s, pending, close, control }: Props) {
  const ready = s.state === "READY";
  const running = s.state === "RUNNING";
  const [options, setOptions] = useState<Options>(ready ? defaults : s);
  const [confirm, setConfirm] = useState(false);
  function field(name: keyof Options, label: string, min: number, max: number) {
    return (
      <label className="number-field">
        {label}
        <input
          type="number"
          min={min}
          max={max}
          required
          disabled={!ready}
          value={
            ready ? (Number.isNaN(options[name]) ? "" : options[name]) : s[name]
          }
          onChange={(event) =>
            setOptions({ ...options, [name]: event.target.valueAsNumber })
          }
        />
      </label>
    );
  }
  return (
    <form
      className="settings"
      onSubmit={(event) => {
        event.preventDefault();
        control(running ? "pause" : "start", ready ? options : undefined);
      }}
    >
      <div className="row between">
        <h2>Kontrol simulasi</h2>
        <button
          className="icon-btn"
          aria-label="Tutup kontrol"
          type="button"
          onClick={close}
        >
          <X />
        </button>
      </div>
      <p>
        {ready
          ? "Atur armada dan permintaan otomatis."
          : "Reset untuk mengubah pengaturan sesi."}
      </p>
      {field("driver_count", "Jumlah driver", 1, 100)}
      {field("orders_per_minute", "Order otomatis / menit", 0, 60)}
      {field("seed", "Random seed", 0, 2147483647)}
      <button disabled={pending} className="primary" type="submit">
        {running ? <Pause /> : <Play />}
        {ready
          ? "Mulai simulasi"
          : running
            ? "Jeda simulasi"
            : "Lanjutkan simulasi"}
      </button>
      {!ready &&
        (!confirm ? (
          <button
            type="button"
            className="secondary"
            disabled={pending}
            onClick={() => setConfirm(true)}
          >
            <RotateCcw />
            Reset simulasi
          </button>
        ) : (
          <div className="confirm">
            <p>Arsipkan sesi ini dan kosongkan peta?</p>
            <div className="row between">
              <button type="button" onClick={() => setConfirm(false)}>
                Kembali
              </button>
              <button
                type="button"
                className="danger"
                disabled={pending}
                onClick={() => control("reset")}
              >
                Ya, reset
              </button>
            </div>
          </div>
        ))}
    </form>
  );
}

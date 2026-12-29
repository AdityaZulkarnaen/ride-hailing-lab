import { Pause, Play, RotateCcw, X } from "lucide-react";
import { useState } from "react";
import {
  defaults,
  type Frame,
  type Options,
  type Simulation,
} from "../lib/api";

type Props = {
  simulation: Simulation;
  pending: boolean;
  hasPickup: boolean;
  frame: Frame;
  onSpike: () => void;
  close: () => void;
  control: (action: "start" | "pause" | "reset", options?: Options) => void;
};

export function Controls({
  simulation: s,
  pending,
  close,
  control,
  hasPickup,
  frame,
  onSpike,
}: Props) {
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
        <h2>Simulation controls</h2>
        <button
          className="icon-btn"
          aria-label="Close controls"
          type="button"
          onClick={close}
        >
          <X />
        </button>
      </div>
      <p>
        {ready
          ? "Set the fleet size and automatic order rate."
          : "Reset the session to change these settings."}
      </p>
      {field("driver_count", "Number of drivers", 1, 100)}
      {field("orders_per_minute", "Auto orders per minute", 0, 60)}
      {field("seed", "Random seed", 0, 2147483647)}
      <button disabled={pending} className="primary" type="submit">
        {running ? <Pause /> : <Play />}
        {ready
          ? "Start simulation"
          : running
            ? "Pause simulation"
            : "Resume simulation"}
      </button>
      {running && (
        <div className="spike">
          <h3>Demand spike</h3>
          {s.spike && s.tick < s.spike.end_tick ? (
            <p role="status">
              Generating extra orders in cell {s.spike.cell_id}.
            </p>
          ) : (
            <>
              <p>
                {hasPickup
                  ? "Add " +
                    frame.spike_orders_per_minute +
                    " orders/min for " +
                    frame.spike_duration_seconds +
                    "s around the pickup point."
                  : "Choose a pickup point on the map to target its area."}
              </p>
              <button
                type="button"
                className="secondary"
                onClick={onSpike}
                disabled={!hasPickup || !frame.pricing_ready || pending}
              >
                Trigger demand spike
              </button>
            </>
          )}
        </div>
      )}
      {!ready &&
        (!confirm ? (
          <button
            type="button"
            className="secondary"
            disabled={pending}
            onClick={() => setConfirm(true)}
          >
            <RotateCcw />
            Reset simulation
          </button>
        ) : (
          <div className="confirm">
            <p>Archive this session and clear the map?</p>
            <div className="row between">
              <button type="button" onClick={() => setConfirm(false)}>
                Go back
              </button>
              <button
                type="button"
                className="danger"
                disabled={pending}
                onClick={() => control("reset")}
              >
                Yes, reset
              </button>
            </div>
          </div>
        ))}
    </form>
  );
}

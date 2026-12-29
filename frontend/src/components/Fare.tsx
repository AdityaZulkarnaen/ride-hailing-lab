import { useEffect, useState } from "react";
import { multiplier, rupiah, type Quote } from "../lib/api";

// Use the server's quote lifetime so a skewed browser clock cannot extend it.
// PostgreSQL checks the actual deadline when the rider confirms.
export function useCountdown(deadline?: number) {
  const [now, setNow] = useState(0);
  useEffect(() => {
    if (!deadline) return;
    setNow(Date.now());
    const timer = window.setInterval(() => setNow(Date.now()), 500);
    return () => window.clearInterval(timer);
  }, [deadline]);
  return deadline
    ? Math.max(0, Math.ceil((deadline - (now || Date.now())) / 1000))
    : 0;
}

export function FareDetails({ fare }: { fare: Quote["fare"] }) {
  const rows: [string, number][] = [
    ["Base fare", fare.base_idr],
    ["Distance charge", fare.distance_idr],
    ["Time charge", fare.time_idr],
    ["Surge · " + multiplier(fare.surge_bps), fare.surge_extra_idr],
  ];
  if (fare.minimum_adjustment_idr > 0) {
    rows.push(["Minimum fare adjustment", fare.minimum_adjustment_idr]);
  }
  return (
    <section className="fare">
      <h3>Fare breakdown</h3>
      <dl>
        {rows.map(([label, value]) => (
          <div className="row between" key={label}>
            <dt>{label}</dt>
            <dd>{rupiah(value)}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

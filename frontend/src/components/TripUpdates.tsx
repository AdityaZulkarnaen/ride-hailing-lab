import { useEffect, useState } from "react";
import { request, rupiah, type Frame, type Ride } from "../lib/api";

type Notice = { event_id: string; event_type: string; occurred_at: string };
type Payment = {
  payment_id: string;
  amount_idr: number;
  status: "SUCCEEDED" | "FAILED";
};
const labels: Record<string, string> = {
  "order.requested": "Request received",
  "order.matched": "Driver assigned",
  "order.picked_up": "Passenger picked up",
  "order.completed": "Drop-off confirmed",
  "order.cancelled": "Cancellation confirmed",
  "payment.succeeded": "Payment confirmed",
  "payment.failed": "Payment declined",
};
const clock = new Intl.DateTimeFormat("en-GB", {
  timeZone: "Asia/Jakarta",
  timeStyle: "medium",
});

function PaymentStatus({
  id,
  run,
  online,
}: {
  id: string;
  run: string;
  online: boolean;
}) {
  const [payment, setPayment] = useState<Payment>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  // Payment is authoritative even while Kafka is offline.
  useEffect(() => {
    if (!online || payment?.status === "SUCCEEDED" || busy) return;
    const controller = new AbortController();
    let timer: number;
    async function read() {
      try {
        const latest = await request<Payment | null>(
          "/orders/" + id + "/payment",
          undefined,
          undefined,
          controller.signal,
        );
        if (controller.signal.aborted) return;
        if (latest) {
          setPayment(latest);
          if (latest.status === "SUCCEEDED") {
            setError("");
            return;
          }
        }
      } catch {
        if (controller.signal.aborted) return;
      }
      timer = window.setTimeout(read, payment ? 5000 : 1500);
    }
    read();
    return () => {
      controller.abort();
      window.clearTimeout(timer);
    };
  }, [id, online, busy, payment?.status]);

  async function retry() {
    if (!payment || busy) return;
    setBusy(true);
    setError("");
    try {
      // A lost response must replay this same attempt, even in another tab.
      setPayment(
        await request<Payment>(
          "/payments",
          run,
          { order_id: id },
          undefined,
          "retry:" + payment.payment_id,
        ),
      );
    } catch (e) {
      setError(e instanceof Error ? e.message : "Payment unavailable.");
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <div className="row between" role="status">
        <span>Simulated payment</span>
        <strong>
          {!payment
            ? "Pending"
            : payment.status === "SUCCEEDED"
              ? "Paid · " + rupiah(payment.amount_idr)
              : "Failed"}
        </strong>
      </div>
      {payment?.status === "FAILED" && (
        <button className="text-btn" disabled={!online || busy} onClick={retry}>
          {busy ? "Retrying…" : "Retry payment"}
        </button>
      )}
      {error && (
        <p role="alert" className="warning">
          {error}
        </p>
      )}
    </>
  );
}

export function TripUpdates({
  ride,
  frame,
  online,
}: {
  ride: Ride;
  frame: Frame;
  online: boolean;
}) {
  const [notes, setNotes] = useState<Notice[]>([]);
  useEffect(() => {
    if (!online) return;
    const controller = new AbortController();
    let timer: number;
    async function refresh() {
      try {
        const data = await request<Notice[]>(
          "/orders/" + ride.id + "/notifications",
          undefined,
          undefined,
          controller.signal,
        );
        if (!controller.signal.aborted) setNotes(data);
      } catch {
        if (!controller.signal.aborted)
          timer = window.setTimeout(refresh, 2000);
      }
    }
    refresh();
    return () => {
      controller.abort();
      window.clearTimeout(timer);
    };
  }, [online, ride.id, frame.notification_count]);

  return (
    <section className="trip-updates">
      {ride.status === "COMPLETED" && (
        <PaymentStatus id={ride.id} run={frame.run_id} online={online} />
      )}
      <details>
        <summary>Trip updates ({notes.length})</summary>
        {!notes.length && <p>Waiting for notifications…</p>}
        <ol aria-label="Trip updates in Jakarta time">
          {notes.map((n) => (
            <li key={n.event_id} className="row between">
              <span>{labels[n.event_type] || "Trip updated"}</span>
              <time dateTime={n.occurred_at}>
                {clock.format(new Date(n.occurred_at))}
              </time>
            </li>
          ))}
        </ol>
      </details>
    </section>
  );
}

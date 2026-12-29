import "@fontsource-variable/manrope";
import "leaflet/dist/leaflet.css";
import "./globals.css";
import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Ride-Hailing Lab · Jakarta",
  description:
    "Plan a ride in Jakarta and follow simulated drivers in real time.",
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="en">
      <body>{children}</body>
    </html>
  );
}

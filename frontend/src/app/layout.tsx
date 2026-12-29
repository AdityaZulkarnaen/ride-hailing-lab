import "@fontsource-variable/manrope";
import "leaflet/dist/leaflet.css";
import "./globals.css";
import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Ride-Hailing Lab · Jakarta",
  description:
    "Pilih rute di Jakarta dan pantau perjalanan driver simulasi secara langsung.",
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="id">
      <body>{children}</body>
    </html>
  );
}

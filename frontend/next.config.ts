import type { NextConfig } from "next";

const config: NextConfig = {
  devIndicators: false,
  // The repository maintains its own AGENTS.md at the workspace root.
  agentRules: false,
  experimental: { cpus: 2, agentUpgrade: false },
  async rewrites() {
    const api = process.env.API_URL || "http://127.0.0.1:18080";
    return [{ source: "/api/:path*", destination: api + "/:path*" }];
  },
};

export default config;

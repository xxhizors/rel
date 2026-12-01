import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  // Workspace packages ship TypeScript source.
  transpilePackages: ["@rel/core", "@rel/contracts"],
  // The dev badge sits over the reader's bottom bar.
  devIndicators: false,
};

export default nextConfig;

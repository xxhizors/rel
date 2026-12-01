import type { MetadataRoute } from "next";

export default function manifest(): MetadataRoute.Manifest {
  return {
    name: "REL",
    short_name: "REL",
    description: "Short, verified cards in decks you finish in one sitting.",
    start_url: "/",
    display: "standalone",
    background_color: "#f1f3f0",
    theme_color: "#f1f3f0",
  };
}

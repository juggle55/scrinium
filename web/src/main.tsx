import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { QueryClientProvider } from "@tanstack/react-query";
import App from "./App";
import { keepWriting } from "./drafts";
import { startApp } from "./install";
import { queryClient } from "./session";
import "./index.css";

const root = createRoot(document.getElementById("root")!);

// The building blocks in every theme. Vite leaves this out of a release.
if (import.meta.env.DEV && window.location.pathname === "/dev/ui") {
  void import("./dev/Blocks").then(({ default: Blocks }) => root.render(<Blocks />));
} else {
  startApp();
  keepWriting();
  root.render(
    <StrictMode>
      <QueryClientProvider client={queryClient}>
        <App />
      </QueryClientProvider>
    </StrictMode>,
  );
}

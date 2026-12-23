// Empties web/dist before a build but keeps dist/.gitkeep, so `go build`
// still works on a fresh checkout where the frontend was never built.
import { mkdirSync, readdirSync, rmSync } from "node:fs";

mkdirSync("dist", { recursive: true });
for (const entry of readdirSync("dist")) {
  if (entry !== ".gitkeep") {
    rmSync(`dist/${entry}`, { recursive: true, force: true });
  }
}

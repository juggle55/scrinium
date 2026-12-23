import type { ServerText } from "../apiTypes.ts";

/** What the server says. */
export const say = (text: ServerText = []): string => text.map((s) => s.text).join(" ");

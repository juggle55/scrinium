import type { DragEvent } from "react";

/** For a block that something can be dropped on. Without it, blocks take nothing. */
export type Dropping = {
  /** Something is above it that would be taken. */
  over?: boolean;
} & Partial<Record<"onDragEnter" | "onDragOver" | "onDragLeave" | "onDrop", (e: DragEvent<HTMLElement>) => void>>;

/** How the field behind a row shows that it would take what is above it. */
export const overRow = "before:bg-selected before:ring-2 before:ring-accent before:ring-inset";

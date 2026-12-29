import type { ComponentProps } from "react";
import { useDropOn, useRest } from "./dragging";
import type { DropTarget } from "./drop.ts";
import { AccountRow } from "./ui/AccountRow";
import { FolderRow } from "./ui/FolderRow";

/** A row of the column that messages or contacts can be dropped on. */
export const DropRow = ({ target, ...row }: ComponentProps<typeof FolderRow> & { target: DropTarget }) => <FolderRow {...row} drop={useDropOn(target)} />;

/** An account or an owner in the column. It takes nothing itself, but opens when something rests on it. */
export const OpeningRow = (row: ComponentProps<typeof AccountRow>) => <AccountRow {...row} drop={useRest(row.open ? undefined : row.onToggle)} />;

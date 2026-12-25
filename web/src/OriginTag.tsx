import type { Origin } from "./shared.ts";
import { shareLabel } from "./sharing";
import { Tag } from "./ui/Tag";
import { useOrigin } from "./useShares";

/** The account that a message is in, or who shares it. */
export const OriginTag = ({ origin: { name, color, shared }, className }: { origin: Origin; className?: string }) => (
  <Tag color={color} shared={!!shared} title={shared && shareLabel(shared)} className={className}>
    {name}
  </Tag>
);

/** The same for a message. */
export function AccountTag({ of }: { of: { accountId: number; mailboxId: number } }) {
  const origin = useOrigin()(of);
  return origin && <OriginTag origin={origin} />;
}

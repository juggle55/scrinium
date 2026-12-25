import { useEffect, useId, useRef } from "react";
import type { UserInvitation } from "../api";
import { copy } from "../copy";
import { dateTime } from "../format";
import { t } from "../i18n";
import { Button } from "../ui/Button";

type Props = { name: string; locked?: boolean; invitation: UserInvitation; onDone: () => void };

/**
 * A link that was just made. Nobody can show it again, so it is only here: not in the address,
 * not in the history and not in what the browser stores.
 */
export function InvitationBox({ name, locked = false, invitation: { link, expiresAt }, onDone }: Props) {
  const heading = useRef<HTMLHeadingElement>(null);
  const id = useId();
  useEffect(() => {
    heading.current?.focus({ preventScroll: true });
    heading.current?.parentElement?.scrollIntoView({ block: "nearest" });
  }, [link]);
  return (
    <section aria-labelledby={id} data-invitation className="space-y-3 rounded-card border border-accent p-4">
      <h2 id={id} ref={heading} tabIndex={-1} className="text-16 font-semibold outline-none">
        {t.users.invitationFor({ name })}
      </h2>
      <p>{t.users.invitationText({ name, date: dateTime(expiresAt) })}</p>
      {locked && <p className="text-warning">{t.users.invitationLocked({ name })}</p>}
      {/* No field: some browsers keep what is in one over a restart. */}
      <p translate="no" className="rounded-control border border-line-strong bg-surface-raised p-3 font-mono text-13 break-all select-all">
        {link}
      </p>
      <p className="text-13 text-muted">{t.users.invitationOnce}</p>
      <div className="flex flex-wrap gap-2">
        <Button kind="main" icon="copy" onClick={() => void copy(link, t.users.linkCopied)}>
          {t.users.copyLink}
        </Button>
        <Button onClick={onDone}>{t.users.done}</Button>
      </div>
    </section>
  );
}

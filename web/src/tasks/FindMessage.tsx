import { useEffect } from "react";
import { useQuery } from "@tanstack/react-query";
import { api, isNotFound } from "../api";
import { MenuButton } from "../frame/MenuButton";
import { t } from "../i18n";
import { mailboxPath } from "../place.ts";
import { navigate } from "../router";
import { Button } from "../ui/Button";

/** Leads from the link in a task to where the message is now. */
export function FindMessage({ messageRef }: { messageRef: string }) {
  const found = useQuery({ queryKey: ["findMessage", messageRef], queryFn: () => api.findMessage({ ref: messageRef }), gcTime: 0, retry: false });
  const { data } = found;
  useEffect(() => {
    if (data) {
      navigate(`${mailboxPath(data.mailboxId)}/m/${data.id}`, { replace: true });
    }
  }, [data]);
  return (
    <main className="flex min-w-0 flex-1 flex-col bg-surface-read">
      <header data-bar className="box-content flex h-15 shrink-0 items-center gap-2 border-b border-line bg-surface-side px-3.5 md:px-6">
        <MenuButton />
        <h1 className="truncate text-18 font-bold">{t.message.label}</h1>
      </header>
      <div className="space-y-4 p-6 text-center text-14">
        <p role="status" className="text-muted">
          {!found.isError ? t.tasks.finding : isNotFound(found.error) ? t.tasks.messageGone : found.error.message}
        </p>
        {found.isError && <Button onClick={() => window.history.back()}>{t.tasks.back}</Button>}
      </div>
    </main>
  );
}

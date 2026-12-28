import { useMutation, useQuery } from "@tanstack/react-query";
import { notify } from "../actions";
import { api, type User } from "../api";
import { someSyncing } from "../davStatus";
import { t } from "../i18n";
import type { Part, Place } from "../place.ts";
import { calendarsQuery, davAccountsQuery, mailAccountsQuery } from "../queries";
import { navigate } from "../router";
import { moveFocus } from "../ui/focus.ts";
import { useHasTasks } from "../tasks/useTasks.ts";
import { RailItem, RailLine } from "../ui/RailItem";
import { shareLabel } from "../sharing";
import { useShares } from "../useShares";
import { Create } from "./Create";
import { hasProblem, useStatuses, useUnread } from "./statuses";
import { UserMenu } from "./UserMenu";

type RailProps = { user: User; place: Place; /** Where in the mail the user is, also while searching or writing. */ context: Place; /** The account that is chosen there, or 0. */ chosen: number };

/** The narrow bar on the left: what the open part is for, the parts, and the user. Tab leads to the open part, and the arrow keys to the rest. */
export function Rail({ user, place: { part }, context, chosen }: RailProps) {
  const accounts = useQuery(mailAccountsQuery).data ?? [];
  const statuses = useStatuses();
  const shares = useShares();
  const unread = useUnread();
  const hasTasks = useHasTasks();
  const login = !!useQuery(davAccountsQuery).data?.length;
  const calendars = useQuery({ ...calendarsQuery, enabled: login }).data;
  const refresh = useMutation({
    // The calendars, too: the button is also there.
    mutationFn: () => Promise.all([api.refreshAccounts(), ...(login ? [api.refreshCalendars(), api.refreshAddressBooks()] : [])]),
    onError: (err) => notify(t.thatFailed({ reason: err.message }), true),
  });
  const syncing = someSyncing(calendars?.statuses) || [...statuses.values()].some((s) => s.state === "syncing");
  // The accounts themselves only show in the column, which is not there everywhere.
  const trouble = [...accounts.filter((a) => hasProblem(statuses.get(a.id))).map((a) => a.name), ...shares.filter((s) => s.state === "stopped").map(shareLabel)];
  const stop = (name: Part) => (part === name ? undefined : -1);
  const page = (name: Exclude<Part, "mail">) => (
    <RailItem icon={name} tone={name === "settings" ? "plain" : name} label={t.pages[name]} current={part === name} tabIndex={stop(name)} onClick={() => navigate(name === "tasks" ? "/tasks/today" : `/${name}`)} />
  );
  return (
    <nav aria-label={t.frame.rail} onKeyDown={moveFocus} className="box-content flex w-16 shrink-0 flex-col items-center gap-1.5 border-r border-line bg-surface-rail py-3 [&>span]:my-0.5">
      {/* Its place stays where there is nothing to create, so that nothing moves. */}
      <div className="flex h-11 w-full shrink-0">
        <Create place={context} chosen={chosen} />
      </div>
      <RailItem icon="refresh" label={t.frame.refresh} busy={syncing || refresh.isPending} tabIndex={-1} onClick={() => refresh.mutate()} />
      <RailLine />
      <div className="-mt-0.5 flex min-h-0 w-full flex-1 flex-col gap-1.5 overflow-x-hidden overflow-y-auto py-1 [scrollbar-width:none] [&>*]:shrink-0">
        <RailItem
          icon="inbox"
          tone="mail"
          label={t.frame.mail}
          current={part === "mail"}
          tabIndex={stop("mail")}
          count={unread}
          countLabel={t.pages.unread({ n: unread })}
          alert={trouble.length > 0 ? t.frame.trouble({ names: trouble.join(", ") }) : undefined}
          onClick={() => navigate("/")}
        />
        {page("calendar")}
        {(hasTasks || part === "tasks") && page("tasks")}
        {page("contacts")}
      </div>
      {page("settings")}
      <UserMenu user={user} above tabIndex={-1} />
    </nav>
  );
}

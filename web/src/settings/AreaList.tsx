import { useMutation } from "@tanstack/react-query";
import { api, type User } from "../api";
import { MenuButton } from "../frame/MenuButton";
import { t } from "../i18n";
import { Failure } from "../parts";
import type { Place } from "../place.ts";
import { navigate } from "../router";
import { setUser } from "../session";
import { Button } from "../ui/Button";
import { Dot } from "../ui/Dot";
import { EntryRow } from "../ui/EntryRow";
import { FolderRow } from "../ui/FolderRow";
import { areaPath, areasOf } from "./areas.ts";
import { useAttention } from "./attention";
import { openBelow } from "./leave";

/** In the column on computers. Without a chosen one, the first is open. */
export function AreaColumn({ user, place }: { user: User; place: Place }) {
  const attention = useAttention();
  const list = areasOf(user);
  const chosen = place.area ?? list[0].id;
  return list.map(({ id, icon }) => (
    <FolderRow key={id} name={t.areas[id].title} icon={icon} tone="plain" current={id === chosen} onSelect={() => navigate(areaPath(id))}>
      {attention.has(id) && <Dot alert size={10} label={t.settings.attention} className="ml-auto" />}
    </FolderRow>
  ));
}

/** All of the page on phones. */
export function AreaPage({ user }: { user: User }) {
  const attention = useAttention();
  return (
    <main className="flex min-w-0 flex-1 flex-col bg-surface-list">
      <header data-bar className="box-content flex h-15 shrink-0 items-center border-b border-line bg-surface-side px-3.5">
        <MenuButton />
        <h1 className="ml-1 truncate text-18 font-bold">{t.pages.settings}</h1>
      </header>
      <div className="min-h-0 flex-1 overflow-y-auto">
        <nav aria-label={t.pages.settings}>
          {areasOf(user).map(({ id, icon }) => (
            <EntryRow
              key={id}
              data-entry={areaPath(id)}
              icon={icon}
              name={t.areas[id].title}
              detail={t.areas[id].about}
              alert={attention.has(id) ? t.settings.attention : undefined}
              onClick={() => openBelow(areaPath(id))}
            />
          ))}
        </nav>
        <LogOut user={user} />
      </div>
    </main>
  );
}

/** On computers, it is in the menu above the column. */
function LogOut({ user }: { user: User }) {
  const logout = useMutation({ mutationFn: api.logout, onSuccess: () => setUser(null) });
  return (
    <div className="space-y-3 px-4.5 py-6">
      <p className="text-14 text-muted">{t.frame.loggedIn({ name: user.name })}</p>
      <Button disabled={logout.isPending} onClick={() => logout.mutate()} className="w-full">
        {t.login.logOut}
      </Button>
      {logout.isError && <Failure>{t.thatFailed({ reason: logout.error.message })}</Failure>}
    </div>
  );
}

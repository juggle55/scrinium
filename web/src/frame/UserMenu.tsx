import { showDialog } from "../actions";
import type { User } from "../api";
import { initials } from "../contacts/contacts.ts";
import { t } from "../i18n";
import { useLogout } from "../logout";
import { navigate } from "../router";
import { areaPath } from "../settings/areas.ts";
import { Menu } from "../ui/Menu";

type Props = {
  user: User;
  /** At the foot of the rail, the menu opens upwards. */
  above?: boolean;
  /** Next to the button, where there is room, as in the drawer. */
  named?: boolean;
  tabIndex?: number;
};

/** The button of the user, with what belongs to no part: the shortcuts, the settings, the page about Scrinium, and logging out. */
export function UserMenu({ user, above, named = false, tabIndex }: Props) {
  const logout = useLogout();
  return (
    <Menu
      label={t.frame.userMenu({ name: user.name })}
      align="left"
      above={above}
      className={named ? "min-w-0" : "shrink-0"}
      items={[
        { label: t.shortcuts.title, shortcut: "?", onSelect: () => showDialog({ kind: "shortcuts" }) },
        { label: t.pages.settings, icon: "settings", onSelect: () => navigate("/settings") },
        { label: t.areas.about.title, icon: "about", onSelect: () => navigate(areaPath("about")) },
        { label: logout.isError ? t.login.logOutFailed : t.frame.logOut({ name: user.name }), disabled: logout.isPending, onSelect: logout.logOut, group: true },
      ]}
    >
      {(trigger) => (
        <button
          type="button"
          aria-label={t.frame.userMenu({ name: user.name })}
          title={named ? undefined : user.name}
          tabIndex={tabIndex}
          {...trigger}
          className={`flex min-w-0 items-center gap-2.5 rounded-row text-left ${named ? "min-h-12 pr-2" : "size-11 justify-center rounded-full"}`}
        >
          <span aria-hidden className="flex size-9 shrink-0 items-center justify-center rounded-full bg-accent text-14 font-semibold text-on-accent">
            {initials({ name: user.name, firstName: "", lastName: "" })}
          </span>
          {named && <span className="truncate text-18 font-semibold">{user.name}</span>}
        </button>
      )}
    </Menu>
  );
}

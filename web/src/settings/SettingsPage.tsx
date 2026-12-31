import { useEffect, useRef, type ComponentType } from "react";
import type { User } from "../api";
import { Panel } from "../frame/Panel";
import { t } from "../i18n";
import type { Place } from "../place.ts";
import { useScreen } from "../screen";
import { meKey, queryClient } from "../session";
import AboutArea from "./AboutArea";
import AccountPage from "./AccountPage";
import Accounts from "./Accounts";
import AdvancedArea from "./AdvancedArea";
import AppArea from "./AppArea";
import AppearanceArea from "./AppearanceArea";
import { AreaPage } from "./AreaList";
import { areasOf, type AreaId } from "./areas.ts";
import CalendarArea from "./CalendarArea";
import EncryptionArea from "./EncryptionArea";
import { useUp } from "./leave";
import MailArea from "./MailArea";
import NotificationArea from "./NotificationArea";
import Received from "./Received";
import { Content } from "./Section";
import SecurityArea from "./SecurityArea";
import UserPage from "./UserPage";
import Users from "./Users";

const pages: Record<AreaId, ComponentType<{ user: User }>> = {
  accounts: Accounts,
  mail: MailArea,
  calendar: CalendarArea,
  appearance: AppearanceArea,
  notifications: NotificationArea,
  shared: Received,
  security: SecurityArea,
  encryption: EncryptionArea,
  users: Users,
  advanced: AdvancedArea,
  app: AppArea,
  about: AboutArea,
};

/** One area. Without a chosen one, phones have the list, and computers the first area. */
export default function SettingsPage({ user, place }: { user: User; place: Place }) {
  const phone = useScreen() === "phone";
  useFocus(place);
  // Someone may have become an administrator meanwhile, which nobody announces.
  useEffect(() => void queryClient.invalidateQueries({ queryKey: meKey }), []);
  const up = useUp("/settings");
  if (phone && !place.area) {
    return <AreaPage user={user} />;
  }
  if (place.account !== undefined) {
    return <AccountPage key={`${place.account} ${place.detail}`} id={place.account} detail={place.detail} />;
  }
  if (place.user !== undefined) {
    return <UserPage key={place.user} id={place.user} me={user} />;
  }
  const area = place.area ?? areasOf(user)[0].id;
  const Area = pages[area];
  return (
    <Panel key={area} main label={t.areas[area].title} named heads exit="none" back={t.settings.back} onClose={up}>
      <Content>
        <Area user={user} />
      </Content>
    </Panel>
  );
}

/** Whoever chooses an area gets to its heading, and back in a list to the entry they came from. */
function useFocus({ path: area, account, user, detail }: Place) {
  // Not from usePath, which can know of another page before this one shows it.
  const one = account ?? user;
  const path = [area, one, detail].filter((part) => part !== undefined).join("/");
  const before = useRef<string>(undefined);
  useEffect(() => {
    const from = before.current;
    before.current = path;
    if (from === path || (from === undefined && path === "/settings")) {
      return;
    }
    const entry = from?.startsWith(`${path}/`) && [...document.querySelectorAll<HTMLElement>("[data-entry]")].find((e) => e.dataset.entry === from);
    const main = document.querySelector("main");
    if (entry) {
      entry.focus();
    } else if (!main?.contains(document.activeElement)) {
      main?.querySelector("h1")?.focus({ preventScroll: true });
    }
  }, [path]);
}

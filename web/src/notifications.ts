// Turning notifications on and off in this browser. What they say is decided by
// the server, and web/public/sw.js shows them.

import { useEffect } from "react";
import { useQuery } from "@tanstack/react-query";
import { api, type NotificationSettings } from "./api";
import { currentZone } from "./calendar/zone.ts";
import { language, t } from "./i18n";
import { notify } from "./actions";
import { failedButton, installWay, thisDevice } from "./install";
import { deviceName } from "./deviceName";
import { accountsQuery, mailboxesQuery, notificationsQuery, preferencesQuery } from "./queries";
import { unreadOfShares } from "./shared.ts";
import { useShares } from "./useShares";
import { queryClient } from "./session";

export type NotificationState = "on" | "off" | "insecure" | "install" | "unsupported" | "denied";

export function notificationState(settings: NotificationSettings): NotificationState {
  const way = installWay(thisDevice(false));
  if (way === "insecure") {
    return "insecure";
  }
  if (!("serviceWorker" in navigator && "PushManager" in window && "Notification" in window)) {
    return way === "ios" ? "install" : "unsupported";
  }
  if (Notification.permission === "denied") {
    return "denied";
  }
  return Notification.permission === "granted" && settings.devices.some((d) => d.current) ? "on" : "off";
}

const base64url = (data: ArrayBuffer) =>
  btoa(String.fromCharCode(...new Uint8Array(data)))
    .replace(/\+/g, "-")
    .replace(/\//g, "_")
    .replace(/=+$/, "");

/** What the server knows from this window. Reminders of whole days depend on it. */
let sentZone: string | undefined;

/** Gets an address at the push service, and tells the server. */
async function register(publicKey: string) {
  // "ready" would wait forever if there is none.
  await navigator.serviceWorker.register("/sw.js");
  const { pushManager } = await navigator.serviceWorker.ready;
  let subscription = await pushManager.getSubscription();
  const key = subscription?.options.applicationServerKey;
  if (subscription && (!key || base64url(key) !== publicKey)) {
    await subscription.unsubscribe(); // from a time with another secret key
    subscription = null;
  }
  subscription ??= await pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: publicKey });
  const { endpoint = "", keys = {} } = subscription.toJSON();
  await api.registerDevice({
    subscription: { endpoint, p256dh: keys.p256dh ?? "", auth: keys.auth ?? "" },
    name: deviceName(navigator.userAgent, navigator.maxTouchPoints),
    language,
    timeZone: currentZone(),
  });
  sentZone = currentZone();
}

/** Has to be called by a click: iPhones do not ask for permission otherwise. */
export async function turnOn(publicKey: string) {
  if ((await Notification.requestPermission()) !== "granted") {
    throw new Error(t.notifications.notAllowed);
  }
  await register(publicKey);
}

/** Browsers can change their address at any time, so tell the server with every start. */
export async function renewDevice() {
  const settings = await queryClient.fetchQuery(notificationsQuery);
  if (notificationState(settings) === "on") {
    await register(settings.publicKey);
  }
}

/** Renews the device now, and after travelling to another time zone. */
export function useRenewDevice() {
  useEffect(() => {
    const renew = () => void renewDevice().catch((err: unknown) => console.warn("notifications:", err));
    const back = () => {
      if (document.visibilityState === "visible" && sentZone && sentZone !== currentZone()) {
        renew();
      }
    };
    renew();
    document.addEventListener("visibilitychange", back);
    return () => document.removeEventListener("visibilitychange", back);
  }, []);
}

/** Says that a button in a notification did not work. The service worker has opened what it is about. */
export function useFailedButton() {
  const failed = failedButton.use();
  useEffect(() => {
    if (failed) {
      failedButton.set(undefined);
      notify(t.notifications.didNotWork[failed], true);
    }
  }, [failed]);
}

/** Keeps the number on the app's icon current while Scrinium is open. The service worker does it otherwise. */
export function useUnreadBadge() {
  const settings = useQuery(notificationsQuery).data;
  const wanted = useQuery(preferencesQuery).data?.unreadBadge;
  const accounts = useQuery(accountsQuery).data;
  const mailboxes = useQuery(mailboxesQuery).data;
  const counted = new Set(accounts?.filter((a) => a.enabled && !settings?.silent.includes(a.id)).map((a) => a.id));
  const shares = useShares();
  const loaded = settings && accounts && mailboxes;
  const unread =
    loaded && wanted && notificationState(settings) === "on"
      ? mailboxes.reduce((sum, m) => (m.role === "inbox" && counted.has(m.accountId) ? sum + m.unread : sum), unreadOfShares(shares, mailboxes))
      : 0;
  useEffect(() => {
    if (loaded) {
      setBadge(unread);
    }
  }, [!loaded, unread]);
  useEffect(() => () => setBadge(0), []); // after logging out
}

function setBadge(unread: number) {
  if ("setAppBadge" in navigator) {
    navigator.setAppBadge(unread).catch(() => {}); // not allowed, or not installed
  }
}

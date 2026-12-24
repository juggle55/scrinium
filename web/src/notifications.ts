// Turning notifications on and off in this browser. What they say is decided by
// the server, and web/public/sw.js shows them.

import { api, type NotificationSettings } from "./api";
import { language, t } from "./i18n";
import { installWay, thisDevice } from "./install";
import { deviceName } from "./deviceName";
import { notificationsQuery } from "./queries";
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
  });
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

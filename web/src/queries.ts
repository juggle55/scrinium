import { queryOptions, type DataTag, type QueryKey } from "@tanstack/react-query";
import { api, request, type MessageDetail, type SearchRequest, type ShareKind, type View } from "./api";
import { withDAV, withMail } from "./accounts.ts";
import { addLanguage, t } from "./i18n";
import { page } from "./missed.ts";
import { reloadQueries, saving } from "./reload";
import { queryClient } from "./session";

// Everything that several components load, for useQuery. The keys are for
// loading it again.

/**
 * For what the server announces when it changes, see live.ts: it stays as it was loaded until then, as long as this page hears of
 * it. Without that, several parts of a page that need the same would each load it, and so would whoever comes back to the window.
 * For everything else, that is right, such as for what the commands of Scrinium change: they are another process, and tell nobody.
 * The server has a test for what it has to announce, TestChangesAreAnnounced.
 */
export const announced = { staleTime: () => (page.hears() ? Infinity : 0), meta: { announced: true } };

/** The languages of the interface. See session.ts: they outlive the login. */
export const localesQuery = queryOptions({ queryKey: ["locales"], queryFn: api.listLocales, staleTime: Infinity });
/** Loads one, and makes it ready for setLanguage. */
export const localeQuery = (code: string) =>
  queryOptions({
    queryKey: ["locales", code],
    queryFn: async () => {
      addLanguage(code, await request("GET", api.getLocaleUrl(`${code}.json`)));
      return code;
    },
    staleTime: Infinity,
  });

/** All accounts, for the settings. The pages only need those that have what they show. */
export const accountsQuery = queryOptions({ ...announced, queryKey: ["accounts"], queryFn: api.listAccounts });
export const mailAccountsQuery = queryOptions({ ...accountsQuery, select: withMail });
export const davAccountsQuery = queryOptions({ ...accountsQuery, select: withDAV });
/** The rules and the holiday reply of an account. The mail server is asked, which takes a while, so only when they are opened. */
const rulesKey = ["rules"];
export const rulesQuery = (account: number) =>
  queryOptions({ queryKey: [...rulesKey, account], queryFn: () => api.getRules(account), refetchOnWindowFocus: false, retry: false });
/** Requests that store rules. Until the last one is back, the page is ahead of the server. */
export const savingRules = ["saveRules"];
export function reloadRules() {
  if (queryClient.isMutating({ mutationKey: savingRules }) === 0) {
    void reloadQueries(queryClient, { queryKey: rulesKey });
  }
}
export const statusQuery = queryOptions({ queryKey: ["status"], queryFn: api.status });
export const providersQuery = queryOptions({ queryKey: ["providers"], queryFn: api.oauthProviders, staleTime: Infinity });
export const preferencesQuery = queryOptions({ ...announced, queryKey: ["preferences"], queryFn: api.getPreferences });
export const mailboxesQuery = queryOptions({ ...announced, queryKey: ["mailboxes"], queryFn: api.listMailboxes });
/** What is unread in the views across accounts, for the menu. */
export const tagsQuery = queryOptions({ ...announced, queryKey: ["tags"], queryFn: api.listTags });
export const keysQuery = queryOptions({ ...announced, queryKey: ["keys"], queryFn: api.listKeys });
/** After a change of the keys, or once they can be used: what is open can perhaps be read now. */
export function reloadKeys() {
  void reloadQueries(queryClient, { queryKey: keysQuery.queryKey });
  void reloadQueries(queryClient, {
    queryKey: ["message"],
    predicate: ({ state }) => {
      const m = state.data as MessageDetail | undefined;
      return !!m?.protection || !!m?.senderKey;
    },
  });
}
export const viewsQuery = queryOptions({ ...announced, queryKey: ["views"], queryFn: api.listViews });
export const templatesQuery = queryOptions({ ...announced, queryKey: ["templates"], queryFn: api.listTemplates });
export const reloadTemplates = () => void queryClient.invalidateQueries({ queryKey: templatesQuery.queryKey });
export const draftsQuery = queryOptions({ queryKey: ["drafts"], queryFn: api.listDrafts });
export const outboxQuery = queryOptions({ ...announced, queryKey: ["outbox"], queryFn: api.listOutbox });
/** What was put away, and what waits for an answer. */
export const laterQuery = queryOptions({ ...announced, queryKey: ["later"], queryFn: api.listLater });
export const calendarsQuery = queryOptions({
  ...announced,
  queryKey: ["calendars"],
  queryFn: async () => {
    const list = await api.listCalendars();
    // The server does not know the language.
    return { ...list, calendars: list.calendars.map((c) => (c.birthdays ? { ...c, name: t.birthdays.title } : c)) };
  },
});
export const addressBooksQuery = queryOptions({ ...announced, queryKey: ["addressBooks"], queryFn: api.listAddressBooks });
export const contactsQuery = queryOptions({
  ...announced,
  queryKey: ["contacts"],
  queryFn: api.listContacts,
});
/** Groups of contacts, with the ids of their members. */
export const groupsQuery = queryOptions({ ...announced, queryKey: ["contactGroups"], queryFn: api.listContactGroups });
/** Contacts that look the same. */
export const duplicatesQuery = queryOptions({ ...announced, queryKey: ["duplicates"], queryFn: api.listDuplicates });
export const contactKey = ["contact"];
export const contactQuery = (id: number) => queryOptions({ ...announced, queryKey: [...contactKey, id], queryFn: () => api.getContact(id) });
const contactMessagesKey = ["contactMessages"];
/** The latest messages from a contact and to them. */
export const contactMessagesQuery = (id: number) => queryOptions({ ...announced, queryKey: [...contactMessagesKey, id], queryFn: () => api.listContactMessages(id) });
export const reloadContactMessages = () => reloadQueries(queryClient, { queryKey: contactMessagesKey });
export const imageSendersQuery = queryOptions({ queryKey: ["imageSenders"], queryFn: api.listImageSenders });
export const notificationsQuery = queryOptions({ queryKey: ["notifications"], queryFn: api.getNotifications });
export const passkeysQuery = queryOptions({ ...announced, queryKey: ["passkeys"], queryFn: api.listPasskeys });
/** Whether the user needs a code after the password. */
export const secondFactorQuery = queryOptions({ queryKey: ["secondFactor"], queryFn: api.getSecondFactor });
/** Where the user is logged in. */
export const loginsQuery = queryOptions({ queryKey: ["logins"], queryFn: api.listLogins });
/** Everything that depends on a login, also its notifications. */
export function reloadLogins() {
  [passkeysQuery.queryKey, secondFactorQuery.queryKey, loginsQuery.queryKey, notificationsQuery.queryKey].forEach((queryKey) => reloadQueries(queryClient, { queryKey }));
}
/**
 * For administrators. Nobody announces what another one or the command line does, so it is loaded
 * again every half a minute while someone looks at it, and whenever they come back to the window.
 */
export const usersQuery = queryOptions({ queryKey: ["users"], queryFn: api.listUsers, refetchInterval: 30_000 });
export const backupsQuery = queryOptions({ queryKey: ["backups"], queryFn: api.getBackups, refetchInterval: 60_000 });
export const reloadUsers = () => void reloadQueries(queryClient, { queryKey: usersQuery.queryKey });
/** Everyone else, for choosing whom to share with. */
export const othersQuery = queryOptions({ queryKey: ["others"], queryFn: api.listOthers });
export const sharesKey = ["shares"];
/** With whom something of the user is shared. */
export const sharesQuery = (kind: ShareKind, id: number) => queryOptions({ ...announced, queryKey: [...sharesKey, kind, id], queryFn: () => api.getShares(kind, id) });
/** Shares that have ended because of another program, until the user has read that. */
export const endedSharesQuery = queryOptions({ ...announced, queryKey: [...sharesKey, "ended"], queryFn: api.listEnded });
/** What others share with the user. */
export const receivedQuery = queryOptions({ ...announced, queryKey: ["received"], queryFn: api.listReceived });
/** What others have changed, in the dialog of the owner. */
/** What others share is in one's own lists, too. */
export function reloadShares() {
  [sharesKey, receivedQuery.queryKey, mailboxesQuery.queryKey, viewsQuery.queryKey, ["messages"]].forEach((queryKey) => void reloadQueries(queryClient, { queryKey }));
  reloadCalendar();
  reloadContacts();
}

export const importQuery = queryOptions({ ...announced, queryKey: ["import"], queryFn: api.getImport });
/** What an import would do. */
export const importPreviewKey = ["importPreview"];

export const accountStatusKey = ["accountStatus"];
export const accountStatusQuery = (id: number) =>
  queryOptions({ ...announced, queryKey: [...accountStatusKey, id], queryFn: () => api.accountStatus(id) });

/** An opened message. */
export const messageQuery = (id: number) =>
  queryOptions({
    queryKey: ["message", id],
    queryFn: () => api.getMessage(id),
    staleTime: Infinity, // a message never changes
    gcTime: 0, // and rarely comes back
    retry: false, // the server has already tried twice
  });

export const conversationKey = ["conversation"];
/** The messages that belong together with one. */
export const conversationQuery = (id: number) =>
  queryOptions({ ...announced, queryKey: [...conversationKey, id], queryFn: () => api.getConversation(id), gcTime: 0 });

export const messagesKey = (mailbox: number) => ["messages", mailbox];
/** A view across accounts, or only what one account has there. */
export const viewKey = (view: View, account: number) => ["messages", "view", view, account];
export const tagKey = (tag: number) => ["messages", "tag", tag];
export const searchKey = (query: string, scope: SearchScope) => ["messages", "search", query, scope];
export type SearchScope = Pick<SearchRequest, "mailboxId" | "view" | "accountId">;

export const eventsKey = ["calendarEvents"];
export const eventKey = ["calendarEvent"];
export const foundEventsKey = ["foundEvents"];
export const foundContactsKey = ["foundContacts"];
const invitationKey = ["invitation"];
/** The invitation in a message, compared with the calendar. */
export const invitationQuery = (messageId: number, timeZone: string) =>
  queryOptions({ ...announced, queryKey: [...invitationKey, messageId, timeZone], queryFn: () => api.getInvitation(messageId, { timeZone }), gcTime: 0 });
/** Lists of tasks, one's own and those of others. */
export const taskListsQuery = queryOptions({ ...announced, queryKey: ["taskLists"], queryFn: api.listTaskLists });
const tasksKey = ["tasks"];
/** All that is to do, or the last ones that are done. Changes are announced, see live.ts. */
export const tasksQuery = (timeZone: string, done = false) =>
  queryOptions({ ...announced, queryKey: [...tasksKey, done, timeZone], queryFn: async () => (await api.listTasks({ timeZone, ...(done && { done }) })).tasks });
export const taskKey = ["task"];
export const foundTasksKey = ["foundTasks"];
/** The form that is open keeps the version it was opened with. */
const taskKeys = [taskListsQuery.queryKey, tasksKey, foundTasksKey];
export const calendarKeys: QueryKey[] = [calendarsQuery.queryKey, eventsKey, eventKey, foundEventsKey, invitationKey, ...taskKeys];
/** Loads the tasks again, and waits for them. */
export const reloadTasks = () => Promise.all(taskKeys.map((queryKey) => queryClient.invalidateQueries({ queryKey }, { cancelRefetch: true })));

/** Loads everything again that depends on the accounts, and waits for those. Calendars and contacts do, too. */
export function reloadAccounts(): Promise<void> {
  reloadCalendar();
  reloadContacts();
  for (const queryKey of [statusQuery.queryKey, accountStatusKey, mailboxesQuery.queryKey, viewsQuery.queryKey, tagsQuery.queryKey, ["messages", "view"], ["messages", "tag"], contactMessagesKey]) {
    queryClient.invalidateQueries({ queryKey });
  }
  return queryClient.invalidateQueries({ queryKey: accountsQuery.queryKey });
}

export function reloadCalendar() {
  calendarKeys.forEach((queryKey) => reloadQueries(queryClient, { queryKey }));
}

/** Contacts have changed, and birthdays come from them. */
export function reloadBirthdays() {
  if (queryClient.getQueryData(calendarsQuery.queryKey)?.birthdays.shown) {
    void reloadQueries(queryClient, { queryKey: eventsKey });
  }
}

/** Suggestions come from contacts, too. */
export const suggestionsKey = ["addresses"];
export const contactKeys: QueryKey[] = [addressBooksQuery.queryKey, contactsQuery.queryKey, groupsQuery.queryKey, duplicatesQuery.queryKey, contactKey, contactMessagesKey, foundContactsKey, suggestionsKey];

export function reloadContacts() {
  contactKeys.forEach((queryKey) => reloadQueries(queryClient, { queryKey }));
}

/**
 * Shows a change before the server has confirmed it, and then what is true. Changes of the same wait for each other, because
 * two requests at once can arrive in the other order, and the first one would win.
 */
export async function updateNow<T>(queryKey: DataTag<string[], T, Error>, change: (old: T) => T, save: () => Promise<unknown>) {
  const name = JSON.stringify(queryKey);
  const before = saving.get(name)?.catch(() => {}); // whoever asked for it hears of that
  const shown = queryClient.cancelQueries({ queryKey }).then(() => queryClient.setQueryData<T>(queryKey, (old) => old && change(old)));
  const mine = Promise.all([before, shown]).then(save);
  saving.set(name, mine);
  try {
    await mine;
  } finally {
    if (saving.get(name) === mine) { // until then, an answer would not have the last change
      saving.delete(name);
      void queryClient.invalidateQueries({ queryKey });
    }
  }
}

/** Open newsletters say whether they were ended, which can change with another one of the same list, or once a mail was sent. */
export const reloadNewsletters = () =>
  reloadQueries(queryClient, { queryKey: ["message"], predicate: (query) => !!(query.state.data as MessageDetail | undefined)?.unsubscribe });

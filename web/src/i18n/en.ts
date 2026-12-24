// Everything the interface says, in English. de.ts has the same in German; the
// compiler complains about what is missing there. Between `backquotes` stands
// what <Marked> shows as code.

import type { Rule } from "../calendar/words.ts";

const count = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;
const list = (words: string[]) =>
  words.length < 2 ? words.join("") : `${words.slice(0, -1).join(", ")} and ${words.at(-1)}`;

export const en = {
  // Several pages
  search: "Search",
  close: "Close",
  cancel: "Cancel",
  keep: "Keep",
  edit: "Edit",
  delete: "Delete",
  discard: "Discard",
  reallyDiscard: "Really discard",
  move: "Move",
  archive: "Archive",
  loading: "Loading…",
  save: "Save",
  saving: "Saving…",
  menu: "Menu",
  userName: "User name",
  password: "Password",
  openSettings: "Open settings",
  noSubject: "(no subject)",
  noServer: "Can't reach the Scrinium server.",
  badAnswer: (path: string, status: number) => `${path} answered ${status}`,
  thatFailed: (reason: string) => `That did not work: ${reason}`,
  removalFailed: (reason: string) => `Failed: ${reason}`,
  passwordUnreadable: "The stored password can't be read with the current key.",

  login: {
    logIn: "Log in",
    loggingIn: "Logging in…",
    logOut: "Log out",
    logOutFailed: "Log out failed, retry",
    wrong: "Wrong user name or password.",
    wait: (seconds: number) => `Too many failed attempts. Try again in ${seconds} seconds.`,
    failed: (reason: string) => `Login failed: ${reason}`,
  },

  folders: {
    inbox: "Inbox",
    drafts: "Drafts",
    sent: "Sent",
    archive: "Archive",
    junk: "Junk",
    trash: "Trash",
  },

  pages: {
    unified: "Unified inbox",
    drafts: "Drafts",
    outbox: "Outbox",
    calendar: "Calendar",
    contacts: "Contacts",
    settings: "Settings",
    soon: "soon",
    newMessage: "New message",
    newMessageFailed: "That failed, try again",
    noAccounts: "No accounts connected",
    syncing: "syncing…",
    paused: "paused",
    // For screen readers
    unread: (n: number) => `${n} unread`,
    draftCount: (n: number) => count(n, "draft", "drafts"),
    waiting: (n: number) => `${count(n, "message", "messages")} waiting`,
    stuck: (n: number) => `${count(n, "message", "messages")}, some need your attention`,
  },

  list: {
    addAccount: "Add a mail account to see your messages here.",
    empty: "No messages.",
    emptyFolder: "No messages in this folder.",
    noFolder: "Folder not found",
    noFolderText: "This folder does not exist any more. It may have been renamed or deleted.",
    failed: (reason: string) => `Can't load the messages: ${reason}`,
    olderFailed: "Can't load older messages.",
    retry: "Retry",
    messages: "Messages",
    pickOne: "Select a message, or press j to open the first one.",
    markUnread: "Mark unread",
    markRead: "Mark read",
    flag: "Flag",
    unflag: "Unflag",
    select: (subject: string) => `Select: ${subject}`,
    unread: "Unread: ",
    noSender: "(no sender)",
    flagged: "Flagged",
    hasAttachments: "Has attachments",
    selected: (n: number) => `${n} selected`,
    selectAll: "Select all",
    selectLoaded: "Select all loaded",
    selectedMessages: "Selected messages",
    markAsRead: "Mark as read",
    markAsUnread: "Mark as unread",
    moveOneAccount: "Move (only within one account)",
  },

  message: {
    label: "Message",
    back: "Back to the list",
    tryAgain: "Try again",
    from: "From",
    to: "To",
    cc: "Cc",
    attachments: "Attachments",
    formatted: "Show formatted message",
    plain: "Show plain text",
    incomplete: "This message is damaged or unusually large. Some of it may be missing.",
    remoteImages: "This message has remote images. Loading them can tell the sender that you opened it.",
    loadThem: "Load them",
    loadingImages: "Loading images…",
    imagesFailed: (n: number) => `${n === 1 ? "One image" : `${n} images`} could not be loaded.`,
    text: "Message text",
    noText: "(This message has no text.)",
    reply: "Reply",
    replyAll: "Reply all",
    forward: "Forward",
  },

  compose: {
    back: "Back",
    newMessage: "New message",
    saved: "Saved",
    notSaved: "Not saved, trying again…",
    send: "Send",
    sending: "Sending…",
    from: "From",
    to: "To",
    cc: "Cc",
    bcc: "Bcc",
    copies: "Cc, Bcc",
    subject: "Subject",
    text: "Text",
    chooseAccount: "Choose an account",
    attach: "Attach files",
    remove: (name: string) => `Remove ${name}`,
    uploading: "Uploading…",
    tooLarge: (limit: string, total: string) =>
      `The attachments of a message can have ${limit} at most, these have ${total}.`,
  },

  outbox: {
    draftsFailed: (reason: string) => `Can't load your drafts: ${reason}`,
    noDrafts: "No drafts.",
    draftsStored: "These are stored in Scrinium only. Other mail programs do not see them.",
    noRecipient: "(no recipient)",
    failed: (reason: string) => `Can't load the outbox: ${reason}`,
    empty: "Nothing is waiting to be sent.",
    to: (recipients: string) => `To ${recipients}`,
    sending: "Sending…",
    notSent: "Not sent.",
    unclear: "This may have been sent. Check with the recipient before you send it again, or they may get it twice.",
    noCopy: "Sent, but the copy could not be stored in the Sent folder yet.",
    nextTry: (time: string) => `Not sent yet. Next try at ${time}.`,
    waiting: "Waiting to be sent.",
    sendAgain: "Send again",
    retry: "Retry now",
    reallyNoCopy: "Really give up the copy",
  },

  actions: {
    archived: (n: number) => `${n === 1 ? "Message" : `${n} messages`} archived`,
    trashed: (n: number) => `${n === 1 ? "Message" : `${n} messages`} moved to the trash`,
    deleted: (n: number) => `${n === 1 ? "Message" : `${n} messages`} deleted`,
    moved: (n: number, folder?: string) =>
      `${n === 1 ? "Message" : `${n} messages`} moved to ${folder ?? "another folder"}`,
    movedBack: (n: number) => `${n === 1 ? "Message" : `${n} messages`} moved back`,
    notChanged: (n: number, reason: string) => `${n === 1 ? "Message" : `${n} messages`} not changed. ${reason}`,
    notMovedBack: (n: number, reason: string) => `${n === 1 ? "Message" : `${n} messages`} not moved back. ${reason}`,
    undo: "Undo",
    removeOthers: "Remove other messages, too?",
    removeOthersText: (reason: string) =>
      `${reason} If you go on, those are deleted for good. ` +
      "Another mail program marked them, usually because you deleted them there.",
    goOn: "Go on",
    deleteForGood: (n: number) => (n === 1 ? "Delete this message for good?" : `Delete ${n} messages for good?`),
    noUndo: "This cannot be undone.",
    moveTo: (n: number) => (n === 1 ? "Move the message to" : `Move ${n} messages to`),
    findFolder: "Find a folder",
    noOtherFolder: "No other folder.",
    whereArchive: "Where should archived messages go?",
    noArchive: (account?: string) =>
      `${account ?? "This account"} has no archive folder. Scrinium will remember your choice.`,
    createArchive: "Create “Archive”",
  },

  shortcuts: {
    title: "Keyboard shortcuts",
    note:
      "With messages selected, e, #, u and s apply to all of them. After a click into a formatted message, " +
      "click outside of it first.",
    inCalendar: "In the calendar",
    keys: {
      search: "Search",
      step: "Open the next or previous message",
      escape: "Clear the selection, close the message, or leave the search",
      select: "Select the open message",
      archive: "Archive",
      delete: "Delete",
      seen: "Mark as unread or read",
      flag: "Flag or unflag",
      reply: "Reply",
      replyAll: "Reply all",
      forward: "Forward",
      write: "Write a new message",
      help: "Show this overview",
      today: "Go to today",
      period: "Next or previous period",
      views: "Month, week, day or list",
      closeEvent: "Close the event",
      newEvent: "New event at the next full hour",
    },
  },

  searching: {
    label: "Search messages",
    where: "Where to search",
    everywhere: "Everywhere",
    only: (folder: string) => `Only ${folder}`,
    nothing: "Nothing found in subjects and names.",
    nothingYet: "Nothing found yet.",
    nothingAtAll:
      "Nothing found. Some mail servers only find whole words or their beginnings, and need the exact accents.",
    anAccount: "an account",
    withoutTexts: "Subjects and names only.",
    running: (accounts: string[]) =>
      `Searching message texts${accounts.length > 0 ? ` in ${accounts.join(", ")}` : ""}…`,
    soFar: (n: number) => `${count(n, "more message", "more messages")} so far.`,
    cancelled: (n: number) => `Cancelled. ${count(n, "more message", "more messages")} found in texts.`,
    done: (n: number) => `${count(n, "more message", "more messages")} found in texts.`,
    start: "Search message texts",
    again: "Search again",
    incomplete: "Some matching messages are still loading. Search again in a while.",
    stopped: {
      limit: "There are more. Add a word or a filter to narrow the search.",
      replaced: "Stopped, because you started another search in a different window.",
      failed: "The connection to Scrinium was lost, so the search is not complete.",
    },
    help:
      "Finds subjects and people while you type. Press Enter to search message texts, too. " +
      "Trash and Junk are left out, unless you name them.",
    examples: [
      ["from:anna", "Sender"],
      ["to:anna", "Recipient, also in copy"],
      ["subject:invoice", "Subject"],
      ["in:archive", "Folder"],
      ["is:unread", "Also is:read and is:flagged"],
      ["has:attachment", "With attachments"],
      ["after:2026-01-31", "Received on this day or later"],
      ["before:2026-01-31", "Received before this day"],
      ['"annual report"', "Exactly these words"],
      ["-newsletter", "Without this word. Also works with filters"],
    ],
  },

  settings: {
    accountsFailed: (reason: string) => `Can't load your accounts: ${reason}`,
    accounts: "Mail accounts",
    noKey:
      "Scrinium has no secret key, so it cannot store or read mail passwords. Create one with `scrinium keygen` " +
      "and set `SCRINIUM_SECRET_KEY_FILE`; the README explains how.",
    signInFailed: (reason: string) => `Signing in did not work. ${reason}`,
    signedIn: "You are signed in.",
    noAccounts: "No accounts yet.",
    addAccount: "Add account",
    reading: "Reading",
    markSeen: "Mark messages as read when I open them",
    language: "Language",
    automatic: "Automatic",
    languageNote: "Automatic follows your browser.",
    pause: "Pause",
    resume: "Resume",
    passwordAgain: "Edit the account and enter it again.",
    syncStopped: "Syncing has stopped; edit the account to try again.",
    signInAgain: "Sign in again",
    deleteAccount: "Delete account",
    reallyDelete: "Remove this account from Scrinium? Your mail stays on the server.",
    // The middle part is a link.
    permissionStays: [
      "Scrinium forgets its access, but the permission itself stays until you ",
      "remove it at the provider",
      ".",
    ],
    states: {
      syncing: "Syncing",
      idle: "Up to date",
      retrying: "Will try again soon",
      stopped: "Stopped",
      paused: "Paused",
    },
    lastSynced: (time: string) => `last synced ${time}`,
    neverSynced: "never synced",
  },

  account: {
    edit: (name: string) => `Edit ${name}`,
    add: "Add account",
    provider: "Provider",
    otherProvider: "Other",
    hints: {
      imapFirst: "Turn on access via IMAP in the webmail's settings first.",
      google: "Needs an app password, which requires 2-Step Verification. Your normal password will not work.",
      microsoft:
        "Microsoft accepts no passwords here, only signing in on its own page. " +
        "Scrinium is not set up for that yet: its administrator finds the steps in docs/oauth.md.",
      appPassword: "Needs an app password. Your normal password will not work.",
    },
    chooseMicrosoft: (name: string) => `Outlook.com accepts no passwords here. Choose “${name}” as the provider.`,
    email: "Email address",
    name: "Account name",
    nameExamples: "Private, Work, ...",
    unchanged: "unchanged",
    passwordAgain: "Enter the password again, because it would now be sent to a different server or user name.",
    incoming: "Incoming mail (IMAP)",
    outgoing: "Outgoing mail (SMTP)",
    server: "Server",
    port: "Port",
    encryption: "Encryption",
    noEncryption: "None",
    saveSent: "Store sent messages in the Sent folder. Turn this off if they appear there twice.",
    unencrypted:
      "Without encryption, anyone on the network can read your password and mail. " +
      "Use this only for servers on the same machine.",
    test: "Test connection",
    testing: "Testing…",
    loginWorks: (protocol: string) => `${protocol} login works.`,
    signInWith: (provider: string) => `Sign in with ${provider}`,
    signInInstead: (provider: string) => `Sign in with ${provider} instead`,
    passwordInstead: "Use an app password instead",
    saveFirst: "Save or cancel your changes before signing in.",
    color: "Colour",
    colorNamed: (color: string) => `Colour ${color}`,
    otherColor: "Other colour",
  },

  /** The login to the server for calendar and contacts, and what is there. */
  davLogin: {
    title: "Calendar and contacts",
    failed: (reason: string) => `Can't load the settings for calendar and contacts: ${reason}`,
    notSetUp:
      "Calendar and contacts are not set up. The administrator has to connect a server with `SCRINIUM_DAV_URL`; " +
      "the README explains how.",
    note:
      "Log in to your calendar and contacts server. This is not your Scrinium password. Some servers, such as RustiCal, " +
      "need an app token instead of a password.",
    loggedInAs: "Logged in as",
    change: "Change login",
    remove: "Remove",
    removeLogin: "Remove login",
    reallyRemove: "Remove this login from Scrinium? Your calendars and contacts stay on the server.",
    passwordAgain: "Change the login and enter it again.",
    calendarsFailed: (reason: string) => `Can't load the calendars: ${reason}`,
    readOnly: "read-only",
    unreadableEvents: (n: number) => count(n, "unreadable event", "unreadable events"),
    noCalendars: "There are no calendars on the server yet.",
    loadingCalendars: "Loading the calendars…",
    addressBooks: "Address books",
    addressBooksFailed: (reason: string) => `Can't load the address books: ${reason}`,
    contacts: (n: number) => count(n, "contact", "contacts"),
    unreadableContacts: (n: number) => count(n, "unreadable contact", "unreadable contacts"),
    noAddressBooks: "There are no address books on the server.",
    loadingContacts: "Loading the contacts…",
    changeToContinue: "Change the login to continue.",
    willRetry: "Scrinium will try again.",
    lastSynced: (time: string) => `Last synced ${time}.`,
  },

  calendar: {
    title: "Calendar",
    calendars: "Calendars",
    create: "New calendar",
    change: "Change calendar",
    changeOne: (name: string) => `Change calendar ${name}`,
    name: "Name",
    save: "Save",
    remove: "Delete calendar",
    removeText: (name: string) =>
      `This deletes “${name}” with all its events from the calendar server, and so on all your devices. It cannot be undone.`,
    typeName: "To confirm, type the name of the calendar",
    removeForGood: "Delete for good",
    removed: (name: string) => `Calendar “${name}” deleted`,
    notSetUp:
      "The calendar is not set up. The administrator has to connect a calendar server with `SCRINIUM_DAV_URL`; " +
      "the README explains how.",
    logIn: "Log in to your calendar server to see your events here.",
    failed: (reason: string) => `Can't load the calendar: ${reason}`,
    eventsFailed: (reason: string) => `Can't load the events: ${reason}`,
    notSaved: (reason: string) => `Not saved: ${reason}`,
    outdated: "You see the events as they were loaded last.",
    truncated: "There are too many events to show all of them here. A shorter period shows more.",
    view: "View",
    views: { month: "Month", week: "Week", day: "Day", list: "List" },
    // What the arrows lead to. On phones, a week has three days.
    previous: {
      month: "Previous month",
      week: "Previous week",
      threeDays: "Previous three days",
      day: "Previous day",
      list: "Previous 30 days",
    },
    next: { month: "Next month", week: "Next week", threeDays: "Next three days", day: "Next day", list: "Next 30 days" },
    today: "Today",
    goTo: "Go to a date",
    week: (n: number) => `Week ${n}`,
    nothing: "Nothing planned",
    nothingInDays: (n: number) => `Nothing planned in these ${n} days.`,
    allDay: "All day",
    dayOf: (n: number, total: number) => `Day ${n} of ${total}`,
    until: (time: string) => `Until ${time}`,
    more: (n: number) => `${n} more`,
    moreOn: (n: number, day: string) => `${n} more on ${day}`,
    events: (n: number) => count(n, "event", "events"),
    // Parts of a list for screen readers
    isToday: "today",
    isAllDay: "all day",
    isCancelled: "cancelled",
  },

  event: {
    label: "Event",
    gone: "This event does not exist any more.",
    noTitle: "(no title)",
    cancelled: "Cancelled",
    when: "When",
    repeats: "Repeats",
    incomplete: "Scrinium cannot calculate this repetition and only shows the first date.",
    calendar: "Calendar",
    place: "Place",
    link: "Link",
    description: "Description",
    organizer: "Organizer",
    participants: "Participants",
    answers: {
      accepted: "accepted",
      declined: "declined",
      tentative: "maybe",
      delegated: "sent someone else",
    } as Record<string, string>,
    noAnswer: "no answer yet",
    optional: "optional",
    unknownPerson: "Unknown",
    reminders: "Reminders",
    noReminders: "On your phone or in your calendar program. Scrinium does not remind you.",
    /** Without a rule, it is too unusual for a sentence. */
    rule: (rule?: Rule) => (rule ? describeRule(rule) : "Repeats"),
    reminder: (n: number, unit: "minute" | "hour" | "day" | "week", before: boolean) =>
      n === 0 ? "At the start" : `${count(n, unit, `${unit}s`)} ${before ? "before" : "after the start"}`,
  },

  form: {
    create: "New event",
    change: "Change event",
    changeOne: "Change only this event",
    changeAll: "Change all events of the series",
    edit: "Edit",
    remove: "Delete",
    editWhich: "This event repeats. What do you want to change?",
    removeWhich: "This event repeats. What do you want to delete?",
    onlyThis: "Only this event",
    allEvents: "All events",
    title: "Title",
    allDay: "All day",
    start: "Start",
    end: "End",
    startTime: "Start time",
    endTime: "End time",
    timeZone: "Time zone",
    ownZone: "The time zone of the event",
    noZone: "None: the same time everywhere",
    repeat: "Repeat",
    units: { "": "Never", day: "Daily", week: "Weekly", month: "Monthly", year: "Yearly" },
    keepRepeat: (rule: string) => `As before: ${rule}`,
    every: "Every",
    unitsAfter: { day: "days", week: "weeks", month: "months", year: "years" },
    onDays: "On these days",
    monthly: "In the month",
    sameDate: (day: number) => `On day ${day}`,
    sameWeekday: (position: 1 | 2 | 3 | 4 | -1, weekday: number) => `On the ${positions[position]} ${weekdays[weekday]}`,
    ends: "Ends",
    endKinds: { never: "Never", until: "On a day", count: "After a number of times" },
    lastDay: "Last day",
    times: "Times",
    reminder: "Reminder",
    noReminder: "None",
    keepReminder: "As before",
    noInvitations: "Scrinium keeps the participants, but does not tell them about your changes.",
    save: "Save",
    saving: "Saving…",
    created: "Event created",
    saved: "Event saved",
    removed: "Event deleted",
    restored: "Event restored",
    notRemoved: (reason: string) => `Not deleted. ${reason}`,
    notRestored: (reason: string) => `Not restored. ${reason}`,
    discard: "Discard your changes?",
    discardText: "The event has not been saved.",
    discardButton: "Discard",
    discarded: "Event not saved",
    keepEditing: "Go on editing",
    misfits: "If you save, they are removed, and the series takes place there as usual.",
    saveAnyway: "Save and remove them",
    conflict: "Your changes are not saved yet. If you overwrite the other version, only your changes go into it.",
    there: "There now",
    yours: "With your changes",
    keepOther: "Keep the other version",
    overwrite: "Overwrite",
    goneText: "Your input is still here. You can create the event again from it, but without participants and other details.",
    createAgain: "Create again",
    nothing: "–",
  },
};

export type Texts = typeof en;

const weekdays = ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"];
const months = [
  "January", "February", "March", "April", "May", "June",
  "July", "August", "September", "October", "November", "December",
];
const positions = { 1: "first", 2: "second", 3: "third", 4: "fourth", 5: "fifth", [-1]: "last", [-2]: "second to last" };

function describeRule({ unit, interval, weekdays: days, dates, months: inMonths, count: times, until }: Rule): string {
  let text = interval === 1 ? `Every ${unit}` : `Every ${interval} ${unit}s`;
  if (days === "workdays") {
    text = interval === 1 ? "Every weekday, Monday to Friday" : `${text} from Monday to Friday`;
  } else if (days) {
    text += ` on ${list(days.map((d) => (d.position ? `the ${positions[d.position]} ${weekdays[d.day]}` : weekdays[d.day])))}`;
  }
  if (dates) {
    text += ` on ${list(dates.map((d) => (d === -1 ? "the last day" : `day ${d}`)))}`;
  }
  if (inMonths) {
    text += ` ${days || dates ? "of" : "in"} ${list(inMonths.map((m) => months[m - 1]))}`;
  }
  if (times) {
    text += times === 1 ? ", once" : `, ${times} times`;
  }
  return until ? `${text} until ${until}` : text;
}

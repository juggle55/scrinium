// The colours of the interface by what they are for. Every theme sets all of them,
// for light and for dark, and index.css makes classes of them: "surface-side" is
// bg-surface-side, "text-muted" is text-muted. Components use nothing else.
//
// The tests read this list: see themes.test.ts for what has to be readable on what.

export const tokens = {
  "surface-rail": "The narrow bar, and the bar at the bottom on phones.",
  "surface-side": "Folders, headers, toolbars.",
  "surface-list": "The list of messages, and pages without a list.",
  "surface-read": "An open message, forms.",
  "surface-raised": "Fields, attachments, menus, dialogs.",
  selected: "Behind the chosen folder, message or part.",
  line: "Lines between parts. Only decoration, so it may be faint.",
  "line-soft": "Lines between the rows of a list.",
  "line-short": "Short lines between groups in a bar.",
  "line-strong": "Borders of fields, filters and buttons.",
  shade: "Dims the page behind the drawer and dialogs. Used with transparency.",

  text: "Text.",
  "text-muted": "Times, previews, counts, notes.",
  icon: "Icons without a colour of their own, and names next to them in the bars.",

  accent: "The main button, the chosen filter, the marker in the rail, links.",
  "on-accent": "Text and icons on accent.",
  "accent-text": "Text of the chosen folder.",
  unread: "The dot for unread messages.",
  count: "Behind numbers of unread messages.",
  "on-count": "These numbers.",
  focus: "Focus rings.",

  danger: "Deleting, and what went wrong.",
  "on-danger": "Text on a button that deletes.",
  warning: "What needs attention, but still works.",
  success: "What has worked.",

  mail: "The part for mail.",
  calendar: "The part for the calendar.",
  contacts: "The part for contacts.",
  tasks: "The part for tasks.",
  "mail-text": "The name of the part for mail while it is chosen.",
  "calendar-text": "The same for the calendar.",
  "contacts-text": "The same for contacts.",
  "tasks-text": "The same for tasks.",

  "folder-inbox": "The icon of inboxes.",
  "folder-starred": "The icon of starred messages, and a set star.",
  "folder-sent": "The icon of sent messages.",
  "folder-drafts": "The icon of drafts.",
  "folder-archive": "The icon of archives.",
  "folder-junk": "The icon of junk.",
  "folder-trash": "The icon of the trash.",
  "folder-other": "The icon of the user's own folders.",

  shared: "The mark for shares.",
  "on-shared": "The icon in that mark.",

  "surface-brand": "The left half of the pages in front of Scrinium, such as the login.",
  "on-brand": "Text on it. The same for light and dark.",
  "on-brand-muted": "Notes on it. The same for light and dark.",
} as const;

export type Token = keyof typeof tokens;
export const tokenNames = Object.keys(tokens) as Token[];

/** What the class of a token is called. "text-text-muted" would be too much. */
export const className = (token: string) => (token === "text" ? token : token.replace(/^text-/, ""));

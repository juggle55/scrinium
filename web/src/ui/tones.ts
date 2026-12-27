/** Colours of icons by what they stand for. Whole class names, because Tailwind looks for those. */
export const tones = {
  plain: "text-icon",
  text: "text-text",
  muted: "text-muted",
  danger: "text-danger",
  mail: "text-mail",
  calendar: "text-calendar",
  contacts: "text-contacts",
  tasks: "text-tasks",
  inbox: "text-folder-inbox",
  starred: "text-folder-starred",
  sent: "text-folder-sent",
  drafts: "text-folder-drafts",
  archive: "text-folder-archive",
  junk: "text-folder-junk",
  trash: "text-folder-trash",
  folder: "text-folder-other",
} as const;

export type Tone = keyof typeof tones;

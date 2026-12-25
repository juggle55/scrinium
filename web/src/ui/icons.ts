// The line icons, 24 units wide and high. The first ones are those of the designs, the
// same as in docs/ui/icons.json; a test compares them. The others were drawn for pages
// that have no design.
export const icons = {
  archive: "M4 4h16a1 1 0 0 1 1 1v3a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1zM5 9v10h14V9M10 13h4",
  back: "M15 5l-7 7 7 7",
  bell: "M6 16v-5a6 6 0 0 1 12 0v5l1.5 2h-15L6 16zM10 20a2 2 0 0 0 4 0",
  calendar: "M5.5 5h13a2 2 0 0 1 2 2v11a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2zM3.5 10h17M8 3v4M16 3v4",
  chevronDown: "M6 9l6 6 6-6",
  chevronRight: "M9 6l6 6-6 6",
  attachment: "M20 11.5l-8.5 8.5a5 5 0 0 1-7-7L13 4.5a3.5 3.5 0 0 1 5 5L9.5 18a2 2 0 0 1-3-3L14 7.5",
  close: "M6 6l12 12M18 6L6 18",
  compose: "M12 20h8M15.5 4.5l4 4L9 19H5v-4L15.5 4.5z",
  download: "M12 4v11M7 10l5 5 5-5M5 20h14",
  drafts: "M4 20h4L19 9l-4-4L4 16v4zM13.5 6.5l4 4",
  folder: "M4.5 6H9l2 2h8.5A1.5 1.5 0 0 1 21 9.5v8a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 17.5v-10A1.5 1.5 0 0 1 4.5 6z",
  forward: "M15 7l5 5-5 5M20 12H10a6 6 0 0 0-6 6v1",
  inbox: "M3 13h5l1.5 2.5h5L16 13h5M5.5 5h13L21 13v5a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 18v-5L5.5 5z",
  menu: "M4 7h16M4 12h16M4 17h16",
  more: "M12 5.5v.01M12 12v.01M12 18.5v.01",
  contacts: "M12 5a3.5 3.5 0 1 0 0 7a3.5 3.5 0 1 0 0-7zM5 20c.8-3.6 3.6-5.5 7-5.5s6.2 1.9 7 5.5",
  refresh: "M20 12a8 8 0 1 1-2.34-5.66M20 4v4.5h-4.5",
  reply: "M9 7l-5 5 5 5M4 12h10a6 6 0 0 1 6 6v1",
  replyAll: "M8 7l-5 5 5 5M12 7l-5 5 5 5M7 12h8a6 6 0 0 1 6 6v1",
  search: "M11 4a7 7 0 1 0 0 14a7 7 0 1 0 0-14zM20 20l-4-4",
  sent: "M21 3L10 14M21 3l-7 18-4-7-7-4 18-7z",
  settings: "M4 7h10M18 7h2M4 17h4M12 17h8M16 5a2 2 0 1 0 0 4a2 2 0 1 0 0-4zM10 15a2 2 0 1 0 0 4a2 2 0 1 0 0-4z",
  shared: "M9 6a3 3 0 1 0 0 6a3 3 0 1 0 0-6zM3.5 19c.6-3 2.8-4.5 5.5-4.5s4.9 1.5 5.5 4.5M17 7a2.5 2.5 0 1 0 0 5a2.5 2.5 0 1 0 0-5zM16 14.6c2.3.1 4 1.5 4.5 4.4",
  junk: "M12 3a9 9 0 1 0 0 18a9 9 0 1 0 0-18zM12 7.5V13M12 16.5v.01",
  starred: "M12 3.5l2.6 5.4 5.9.7-4.3 4 1.1 5.9L12 16.6l-5.3 2.9 1.1-5.9-4.3-4 5.9-.7z",
  trash: "M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13",

  add: "M12 5v14M5 12h14",
  copy: "M10 8.5h8.5A1.5 1.5 0 0 1 20 10v9a1.5 1.5 0 0 1-1.5 1.5H10A1.5 1.5 0 0 1 8.5 19v-9A1.5 1.5 0 0 1 10 8.5zM5.5 15.5A1.5 1.5 0 0 1 4 14V5a1.5 1.5 0 0 1 1.5-1.5h8.5A1.5 1.5 0 0 1 15.5 5",
  envelope: "M3 6h18v12H3zM3 7l9 7 9-7",
  outbox: "M12 3a9 9 0 1 0 0 18a9 9 0 1 0 0-18zM12 7.5V12l3 2",
  link: "M9.5 14.5l5-5M8 11l-2.5 2.5a3.5 3.5 0 0 0 5 5L13 16M11 8l2.5-2.5a3.5 3.5 0 0 1 5 5L16 13",
  lock: "M6 11h12v9H6zM8.5 11V7.5a3.5 3.5 0 0 1 7 0V11",
  phone: "M5 4h3.5l2 5-2.5 1.8a12 12 0 0 0 5.2 5.2L15 13.5l5 2V19a2 2 0 0 1-2.2 2A16.5 16.5 0 0 1 3 6.2 2 2 0 0 1 5 4z",
  move: "M3 19V5h6l2 3h10v11zM9 13.5h6M13 11l2.5 2.5L13 16",
};

export type IconName = keyof typeof icons;

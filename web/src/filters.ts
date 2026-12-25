// The filters above a list of messages. They are those that the search knows, so the
// server needs nothing else for them.

export const filterQueries = { unread: "is:unread", starred: "is:flagged", attachments: "has:attachment" } as const;

export type Filter = keyof typeof filterQueries;

/** Kept in the browser history, so that it survives going back and reloading. */
export type FilterState = { filter?: Filter };

/** What a page has stored, which may be from another version. */
export const knownFilter = (state: FilterState | null | undefined): Filter | undefined =>
  state?.filter && Object.hasOwn(filterQueries, state.filter) ? state.filter : undefined;

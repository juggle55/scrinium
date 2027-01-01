// Generated from the Go code by `make types`. Do not edit.

// One function for each route, named like its handler in internal/server. Where the
// answer is not JSON, it returns the address.

import { request, withQuery } from "./api.ts";
import type {
  Account,
  AccountChange,
  AccountNotify,
  AccountOrder,
  AccountPace,
  AccountStatus,
  AccountTest,
  AccountTestResult,
  ActionRequest,
  ActionResults,
  AddressBookChange,
  AddressBookRemoval,
  AddressBooks,
  AnsweredInvitation,
  ArchiveFolder,
  AuthServer,
  AwaitRequest,
  BackupState,
  BirthdaysChange,
  CalendarAddress,
  CalendarChange,
  CalendarEventDetails,
  CalendarPeriod,
  CalendarPreview,
  CalendarRemoval,
  CalendarServerOf,
  Calendars,
  ChosenPassword,
  CodeLogin,
  Confirmation,
  ConfirmedServer,
  Contact,
  ContactCategory,
  ContactChange,
  ContactDetails,
  ContactGroup,
  ContactGroupChange,
  ContactMerger,
  ContactMessage,
  ContactPair,
  ContactRemoval,
  ConversationMessage,
  ConvertRequest,
  ConvertedText,
  CreatedContactGroup,
  CreatedFolder,
  CreatedUser,
  CurrentImport,
  DeletedUser,
  Draft,
  DraftContent,
  DraftRequest,
  DraftSummary,
  DuplicateContacts,
  EditResponse,
  EndedShare,
  EventAnswer,
  EventChange,
  EventInvite,
  EventRemoval,
  FactorProof,
  FirstUser,
  FolderContents,
  FolderLimit,
  FolderMarked,
  FolderPlace,
  FolderProgress,
  FolderToEmpty,
  FolderUnmark,
  FoundCalendarServer,
  FoundContacts,
  FoundEvents,
  FoundMailServer,
  FoundTasks,
  ImageSender,
  Import,
  ImportPreview,
  ImportPreviewRequest,
  ImportStart,
  Invitation,
  InvitationAnswer,
  InvitationToken,
  InvitedUser,
  KeyAddress,
  KeyBackup,
  KeyFile,
  KeyList,
  KeyPassphrase,
  KeyVerified,
  LaterList,
  LaterRequest,
  Locale,
  LoginAnswer,
  LoginEntry,
  LoginRequest,
  LoginWithCode,
  MailServerOf,
  Mailbox,
  MergePreview,
  MergedContact,
  MessageDetail,
  MessagePage,
  MessagePlace,
  NewAccount,
  NewAddressBook,
  NewCalendar,
  NewContact,
  NewContactGroup,
  NewDevice,
  NewEvent,
  NewFactor,
  NewKey,
  NewOtherKeys,
  NewPasskey,
  NewPasskeyRequest,
  NewSender,
  NewSubscription,
  NewTag,
  NewTask,
  NewTemplate,
  NewTime,
  NewUser,
  NotificationAction,
  NotificationSettings,
  OtherUser,
  OutboxItem,
  PageVisibility,
  PasskeyAssertion,
  PasskeyLogin,
  PasskeyName,
  PasskeyRequest,
  PasskeySettings,
  PasswordChange,
  PasswordReset,
  PasswordResetDone,
  Preferences,
  Provider,
  ReceivedShare,
  ReceivedShareChoice,
  RecoveryCodes,
  ReminderMark,
  RemovedContact,
  RemovedEvent,
  RemovedTag,
  RemovedTask,
  RenamedFolder,
  RulesChange,
  RulesPage,
  SavedContact,
  SavedEvent,
  SavedTask,
  SearchElsewhereRequest,
  SearchRequest,
  SecondFactorSettings,
  SendRequest,
  SendResponse,
  Sender,
  SenderChange,
  ShareChange,
  ShareKind,
  Sharing,
  SignInRequest,
  SignInResponse,
  SignInResult,
  Status,
  SubscriptionChange,
  Suggestion,
  Tag,
  TagList,
  TagLook,
  TagOrder,
  TaskChange,
  TaskDetails,
  TaskLists,
  TaskRemoval,
  Tasks,
  Template,
  TemplateContent,
  UndoneMerge,
  UnreadNumber,
  UnsubscribeAnswer,
  UnsubscribeRequest,
  User,
  UserInvitation,
  UserList,
  UserLock,
  UserRole,
  View,
  ViewSummary,
} from "./apiTypes.ts";

/** healthz reports whether the process is up and the database answers. */
export const healthzUrl = () => "/healthz";

/** listLocales names the languages that users can choose. */
export const listLocales = () =>
  request<Locale[]>("GET", "/locales/");

/** getLocale answers with everything of one language. */
export const getLocaleUrl = (file: string) => `/locales/${encodeURIComponent(file)}`;

/** status tells the frontend what this installation can do, and its version. */
export const status = () =>
  request<Status>("GET", "/api/v1/status");

/**
 * events streams changes to the browser as server-sent events. Whatever happened before the
 * stream opened is not repeated. The browser knows from the state in the first event whether
 * that was anything, and then reloads its data.
 */
export const eventsUrl = (query: { page?: string } = {}) => withQuery("/api/v1/events", query);

export const setVisibility = (body: PageVisibility) =>
  request<void>("POST", "/api/v1/visibility", body);

export const login = (body: LoginRequest) =>
  request<LoginAnswer>("POST", "/api/v1/auth/login", body);

export const loginCode = (body: LoginWithCode) =>
  request<CodeLogin>("POST", "/api/v1/auth/login/code", body);

/** askPasskey begins a login with a passkey. */
export const askPasskey = () =>
  request<PasskeyRequest>("POST", "/api/v1/auth/passkey/options");

export const loginPasskey = (body: PasskeyAssertion) =>
  request<PasskeyLogin>("POST", "/api/v1/auth/passkey", body);

export const logout = () =>
  request<void>("POST", "/api/v1/auth/logout");

/** me returns the logged-in user. */
export const me = () =>
  request<User>("GET", "/api/v1/auth/me");

export const listLogins = () =>
  request<LoginEntry[]>("GET", "/api/v1/auth/sessions");

/** endOtherLogins logs out all browsers but the one that asks. */
export const endOtherLogins = () =>
  request<void>("DELETE", "/api/v1/auth/sessions");

export const endLogin = (id: number) =>
  request<void>("DELETE", `/api/v1/auth/sessions/${id}`);

/** askConfirmation begins a confirmation with a passkey. */
export const askConfirmation = () =>
  request<PasskeyRequest>("POST", "/api/v1/auth/confirm/options");

/** confirm proves with a password or a passkey who the user is. It counts for five minutes. */
export const confirm = (body: Confirmation) =>
  request<void>("POST", "/api/v1/auth/confirm", body);

export const getSecondFactor = () =>
  request<SecondFactorSettings>("GET", "/api/v1/auth/second-factor");

/**
 * addSecondFactor turns it on. It asks for no confirmation: only the login that has got the
 * key can do this, and installing an app can take longer than a confirmation lasts.
 */
export const addSecondFactor = (body: FactorProof) =>
  request<RecoveryCodes>("POST", "/api/v1/auth/second-factor", body);

/** removeSecondFactor turns it off. Status 403 asks for a confirmation, see confirm. */
export const removeSecondFactor = () =>
  request<void>("DELETE", "/api/v1/auth/second-factor");

/** askSecondFactor begins to turn it on. Status 403 asks for a confirmation, see confirm. */
export const askSecondFactor = () =>
  request<NewFactor>("POST", "/api/v1/auth/second-factor/options");

/**
 * newRecoveryCodes replaces the recovery codes. Status 403 asks for a confirmation,
 * see confirm.
 */
export const newRecoveryCodes = () =>
  request<RecoveryCodes>("POST", "/api/v1/auth/second-factor/codes");

export const listPasskeys = () =>
  request<PasskeySettings>("GET", "/api/v1/auth/passkeys");

/** askNewPasskey begins to add a passkey. Status 403 asks for a confirmation, see confirm. */
export const askNewPasskey = () =>
  request<NewPasskeyRequest>("POST", "/api/v1/auth/passkeys/options");

/** addPasskey stores a passkey. Status 403 asks for a confirmation, see confirm. */
export const addPasskey = (body: NewPasskey) =>
  request<void>("POST", "/api/v1/auth/passkeys", body);

export const renamePasskey = (id: number, body: PasskeyName) =>
  request<void>("PATCH", `/api/v1/auth/passkeys/${id}`, body);

/** deletePasskey removes a passkey. Status 403 asks for a confirmation, see confirm. */
export const deletePasskey = (id: number) =>
  request<void>("DELETE", `/api/v1/auth/passkeys/${id}`);

/** changePassword is for users themselves. It ends all their other logins. */
export const changePassword = (body: PasswordChange) =>
  request<void>("POST", "/api/v1/password", body);

/**
 * setUp creates the first user and logs them in. Without a session, every other route says
 * whether that is still to be done.
 */
export const setUp = (body: FirstUser) =>
  request<User>("POST", "/api/v1/setup", body);

/**
 * acceptUserInvitation sets the password and logs in. Someone with a second factor needs a
 * code, too.
 */
export const acceptUserInvitation = (body: ChosenPassword) =>
  request<LoginAnswer>("POST", "/api/v1/invite", body);

/**
 * readUserInvitation returns the name for the page on which a password is chosen. The
 * invitation stays as it is.
 */
export const readUserInvitation = (body: InvitationToken) =>
  request<InvitedUser>("POST", "/api/v1/invite/name", body);

export const listUsers = () =>
  request<UserList>("GET", "/api/v1/admin/users");

/**
 * createUser adds a user. For an administrator, status 403 can ask for a confirmation,
 * see confirm.
 */
export const createUser = (body: NewUser) =>
  request<CreatedUser>("POST", "/api/v1/admin/users", body);

/**
 * deleteUser removes everything that Scrinium has of a user. Status 403 can ask for a
 * confirmation, see confirm.
 */
export const deleteUser = (id: number) =>
  request<DeletedUser>("DELETE", `/api/v1/admin/users/${id}`);

/**
 * inviteUser makes a new invitation, for someone who has lost theirs. It ends no session
 * before it is used. Whoever has the link can log in as the user, so status 403 can ask for
 * a confirmation, see confirm.
 */
export const inviteUser = (id: number) =>
  request<UserInvitation>("POST", `/api/v1/admin/users/${id}/invitation`);

/**
 * resetPassword also logs the user out everywhere. Status 403 can ask for a confirmation,
 * see confirm.
 */
export const resetPassword = (id: number, body: PasswordReset) =>
  request<PasswordResetDone>("POST", `/api/v1/admin/users/${id}/password`, body);

/** lockUser ends all logins of a user and allows no new ones, or takes that back. */
export const lockUser = (id: number, body: UserLock) =>
  request<void>("PUT", `/api/v1/admin/users/${id}/locked`, body);

/**
 * setAdmin makes someone an administrator, or takes it back. For the first, status 403 can
 * ask for a confirmation, see confirm.
 */
export const setAdmin = (id: number, body: UserRole) =>
  request<void>("PUT", `/api/v1/admin/users/${id}/admin`, body);

/**
 * getBackups says when the last backup was made. The backups themselves are not for the
 * browser: an open session would be enough to take everything of everybody.
 */
export const getBackups = () =>
  request<BackupState>("GET", "/api/v1/admin/backups");

/** listOthers returns the names of the other users, for choosing whom to share with. */
export const listOthers = () =>
  request<OtherUser[]>("GET", "/api/v1/users");

export const getShares = (kind: ShareKind, id: number) =>
  request<Sharing>("GET", `/api/v1/shares/${encodeURIComponent(kind)}/${id}`);

/** putShare shares something with someone, or changes what they may do. */
export const putShare = (kind: ShareKind, id: number, user: number, body: ShareChange) =>
  request<void>("PUT", `/api/v1/shares/${encodeURIComponent(kind)}/${id}/${user}`, body);

export const endShare = (kind: ShareKind, id: number, user: number) =>
  request<void>("DELETE", `/api/v1/shares/${encodeURIComponent(kind)}/${id}/${user}`);

/** listEnded returns shares that have ended without the user, see shares.Ended. */
export const listEnded = () =>
  request<EndedShare[]>("GET", "/api/v1/shares/ended");

export const forgetEnded = (id: number) =>
  request<void>("DELETE", `/api/v1/shares/ended/${id}`);

/** listReceived returns what others share with the user. */
export const listReceived = () =>
  request<ReceivedShare[]>("GET", "/api/v1/shared");

export const changeReceived = (id: number, body: Partial<ReceivedShareChoice>) =>
  request<void>("PATCH", `/api/v1/shared/${id}`, body);

export const getPreferences = () =>
  request<Preferences>("GET", "/api/v1/preferences");

/** updatePreferences changes the fields that are given. */
export const updatePreferences = (body: Partial<Preferences>) =>
  request<Preferences>("PATCH", "/api/v1/preferences", body);

export const getNotifications = () =>
  request<NotificationSettings>("GET", "/api/v1/notifications");

/** registerDevice turns notifications on for the browser that asks. */
export const registerDevice = (body: NewDevice) =>
  request<void>("PUT", "/api/v1/notifications/device", body);

/** testDevice sends a notification to the browser that asks. */
export const testDevice = () =>
  request<void>("POST", "/api/v1/notifications/test");

/**
 * actOnNotification archives messages or marks them as read. It may be long ago that the
 * notification was shown. What has gone somewhere else since then stays there, and nothing
 * is wrong with that.
 */
export const actOnNotification = (body: NotificationAction) =>
  request<UnreadNumber>("POST", "/api/v1/notifications/messages", body);

/** remindAgain shows a reminder of the user once more in ten minutes. */
export const remindAgain = (body: ReminderMark) =>
  request<void>("POST", "/api/v1/notifications/again", body);

export const removeDevice = (id: number) =>
  request<void>("DELETE", `/api/v1/notifications/devices/${id}`);

export const setAccountNotify = (id: number, body: AccountNotify) =>
  request<void>("PUT", `/api/v1/notifications/accounts/${id}`, body);

export const listAccounts = () =>
  request<Account[]>("GET", "/api/v1/accounts");

/**
 * createAccount logs in to the calendar server first, and stores nothing if that fails.
 * Mail is only tried if the user wants that, see testAccount.
 */
export const createAccount = (body: NewAccount) =>
  request<Account>("POST", "/api/v1/accounts", body);

/** testAccount tries to log in without saving anything. */
export const testAccount = (body: AccountTest) =>
  request<AccountTestResult>("POST", "/api/v1/accounts/test", body);

/**
 * findCalendarServer asks the domain, without any password, before the user decides to trust
 * what it says.
 */
export const findCalendarServer = (body: CalendarServerOf) =>
  request<FoundCalendarServer>("POST", "/api/v1/accounts/calendar-server", body);

/**
 * findMailServer asks the name server whose mail server a domain has, for the form of an
 * account. It has no password. Without a result, the user enters the servers.
 */
export const findMailServer = (body: MailServerOf) =>
  request<FoundMailServer>("POST", "/api/v1/accounts/mail-server", body);

/** refreshAccounts looks for changes in all accounts now, and does not wait for it. */
export const refreshAccounts = () =>
  request<void>("POST", "/api/v1/accounts/refresh");

/**
 * updateAccount changes the fields that are given and keeps the rest. Null takes mail,
 * or calendars and contacts, out of the account.
 */
export const updateAccount = (id: number, body: Partial<AccountChange>) =>
  request<Account>("PATCH", `/api/v1/accounts/${id}`, body);

/** getAccountPicture is also for those who share the whole account: they see its button, too. */
export const getAccountPictureUrl = (id: number) => `/api/v1/accounts/${id}/picture`;

export const deleteAccount = (id: number) =>
  request<void>("DELETE", `/api/v1/accounts/${id}`);

/** sortAccounts puts the accounts of the user into an order. What others share has none. */
export const sortAccounts = (body: AccountOrder) =>
  request<void>("PUT", "/api/v1/accounts/order", body);

/**
 * setPace says how often to look at an account. Unlike other changes of an account, it needs
 * no new connection.
 */
export const setPace = (id: number, body: AccountPace) =>
  request<void>("PUT", `/api/v1/accounts/${id}/pace`, body);

/** accountStatus says how the sync of an account is going. */
export const accountStatus = (id: number) =>
  request<AccountStatus>("GET", `/api/v1/accounts/${id}/status`);

/**
 * getAuthServer finds out from the newest messages how the mail server of an account signs
 * its checks of senders.
 */
export const getAuthServer = (id: number) =>
  request<AuthServer>("GET", `/api/v1/accounts/${id}/auth-server`);

/**
 * setAuthServer only takes the name that was found: a wrong one would let anyone pretend to
 * be someone else.
 */
export const setAuthServer = (id: number, body: ConfirmedServer) =>
  request<void>("PUT", `/api/v1/accounts/${id}/auth-server`, body);

/**
 * getRules asks the mail server for the rules of an account. Looking is only for those who
 * may change them, because rules say a lot about their owner.
 */
export const getRules = (id: number) =>
  request<RulesPage>("GET", `/api/v1/accounts/${id}/rules`);

/** putRules replaces the rules of an account and its holiday reply. */
export const putRules = (id: number, body: RulesChange) =>
  request<RulesPage>("PUT", `/api/v1/accounts/${id}/rules`, body);

export const addSender = (id: number, body: NewSender) =>
  request<Sender>("POST", `/api/v1/accounts/${id}/senders`, body);

/** updateSender changes the fields that are given. */
export const updateSender = (id: number, sender: number, body: SenderChange) =>
  request<Sender>("PATCH", `/api/v1/accounts/${id}/senders/${sender}`, body);

export const deleteSender = (id: number, sender: number) =>
  request<void>("DELETE", `/api/v1/accounts/${id}/senders/${sender}`);

/** listImageSenders returns the addresses whose images are loaded without asking. */
export const listImageSenders = () =>
  request<string[]>("GET", "/api/v1/image-senders");

export const addImageSender = (body: ImageSender) =>
  request<void>("POST", "/api/v1/image-senders", body);

export const deleteImageSender = (body: ImageSender) =>
  request<void>("DELETE", "/api/v1/image-senders", body);

/** oauthProviders are those that this installation is registered with. */
export const oauthProviders = () =>
  request<Provider[]>("GET", "/api/v1/oauth/providers");

/**
 * startSignIn returns the page of the provider where the user agrees. The browser has to go
 * there. Or it returns a code that the user has to enter there.
 */
export const startSignIn = (provider: string, body: SignInRequest) =>
  request<SignInResponse>("POST", `/api/v1/oauth/${encodeURIComponent(provider)}/start`, body);

/** signInResult tells how the last sign-in of this session ended, once. Then it is null. */
export const signInResult = () =>
  request<SignInResult | null>("GET", "/api/v1/oauth/result");

/**
 * signInByCode tells whether the user has entered the code, and adds the account then.
 * The page that shows the code asks this again and again.
 */
export const signInByCode = () =>
  request<SignInResult>("POST", "/api/v1/oauth/code");

/**
 * finishSignIn is where the provider sends the browser. It always redirects, so that the
 * code does not stay in the address bar and the history.
 */
export const finishSignInUrl = (query: { state?: string; code?: string; error?: string; error_description?: string } = {}) => withQuery("/api/v1/oauth/callback", query);

export const listMailboxes = () =>
  request<Mailbox[]>("GET", "/api/v1/mailboxes");

export const createFolder = (id: number, body: FolderPlace) =>
  request<CreatedFolder>("POST", `/api/v1/accounts/${id}/mailboxes`, body);

/** renameFolder gives a folder another name or another place. */
export const renameFolder = (id: number, body: FolderPlace) =>
  request<RenamedFolder>("PATCH", `/api/v1/mailboxes/${id}`, body);

export const deleteFolder = (id: number, query: { withMessages?: boolean } = {}) =>
  request<FolderProgress>("DELETE", withQuery(`/api/v1/mailboxes/${id}`, query));

export const getFolderContents = (id: number) =>
  request<FolderContents>("GET", `/api/v1/mailboxes/${id}/contents`);

export const emptyFolder = (id: number, body: FolderToEmpty) =>
  request<FolderProgress>("POST", `/api/v1/mailboxes/${id}/empty`, body);

/**
 * markFolder marks everything in a folder as read. Who may only read it does that for
 * themselves, and the mail server hears nothing of it.
 */
export const markFolder = (id: number, body: FolderLimit) =>
  request<FolderMarked>("POST", `/api/v1/mailboxes/${id}/seen`, body);

/** unmarkFolder takes back a part of markFolder. */
export const unmarkFolder = (id: number, body: FolderUnmark) =>
  request<void>("POST", `/api/v1/mailboxes/${id}/unseen`, body);

/**
 * listMessages returns a page of a folder, the newest messages first. Grouped lists have one
 * message of each conversation.
 */
export const listMessages = (query: { mailbox: number; before?: string; until?: string; limit?: number; places?: number; grouped?: boolean }) =>
  request<MessagePage>("GET", withQuery("/api/v1/messages", query));

/**
 * listViews counts what is unread in each view across accounts. Those that no account has
 * are missing.
 */
export const listViews = () =>
  request<ViewSummary[]>("GET", "/api/v1/views");

/** viewMessages is listMessages for a view across accounts, such as all inboxes. */
export const viewMessages = (view: View, query: { account: number; before?: string; until?: string; limit?: number; places?: number; grouped?: boolean }) =>
  request<MessagePage>("GET", withQuery(`/api/v1/views/${encodeURIComponent(view)}`, query));

/**
 * findMessage looks for a message of the user by its Message-ID, for a task that was made of
 * it.
 */
export const findMessage = (query: { ref: string }) =>
  request<MessagePlace>("GET", withQuery("/api/v1/messages/find", query));

export const getMessage = (id: number) =>
  request<MessageDetail>("GET", `/api/v1/messages/${id}`);

/**
 * messageOpened marks a message as read, unless the user has switched that off. If they may
 * only read it, that is only remembered here. Reading it does not do that, because a GET
 * request must not change anything: a link on any website can send one.
 */
export const messageOpened = (id: number) =>
  request<void>("POST", `/api/v1/messages/${id}/opened`);

/** getConversation lists the messages that belong together with one. */
export const getConversation = (id: number) =>
  request<ConversationMessage[]>("GET", `/api/v1/messages/${id}/conversation`);

/** getSource returns the original of a message as plain text, whatever is in it. */
export const getSourceUrl = (id: number, query: { download?: boolean } = {}) => withQuery(`/api/v1/messages/${id}/source`, query);

/** getPart sends an attachment, or an image inside of a message. */
export const getPartUrl = (id: number, part: string) => `/api/v1/messages/${id}/parts/${encodeURIComponent(part)}`;

/**
 * getImage loads a remote image. Only images of the user's own messages can be named,
 * so this cannot be used to fetch anything else.
 */
export const getImageUrl = (id: number, n: string) => `/api/v1/messages/${id}/images/${encodeURIComponent(n)}`;

/**
 * unsubscribe ends a newsletter in the way that the user has chosen. Where to is only in the
 * message, never in the request. For a page, it only notes that the user has opened it.
 */
export const unsubscribe = (id: number, body: UnsubscribeRequest) =>
  request<UnsubscribeAnswer>("POST", `/api/v1/messages/${id}/unsubscribe`, body);

/** messageActions changes messages. Each has its own result. */
export const messageActions = (body: ActionRequest) =>
  request<ActionResults>("POST", "/api/v1/messages/actions", body);

/** listLater has what the user has put away, and their messages that wait for an answer. */
export const listLater = () =>
  request<LaterList>("GET", "/api/v1/later");

/**
 * putAway moves messages to the folder for later. Each has its own result, and is taken back
 * by moving it to where it was. That is only for the user's own accounts.
 */
export const putAway = (body: LaterRequest) =>
  request<ActionResults>("POST", "/api/v1/later", body);

/** awaitAnswer reminds the user of a message that they have sent, unless someone answers it. */
export const awaitAnswer = (id: number, body: AwaitRequest) =>
  request<void>("PUT", `/api/v1/messages/${id}/await`, body);

/** endAwait stops waiting for an answer. */
export const endAwait = (id: number) =>
  request<void>("DELETE", `/api/v1/messages/${id}/await`);

/** setArchive picks the folder for archived messages. */
export const setArchive = (id: number, body: ArchiveFolder) =>
  request<void>("PUT", `/api/v1/accounts/${id}/archive`, body);

/**
 * search finds messages in the cache. Status 400 means that the query is wrong, and says
 * why.
 */
export const search = (body: SearchRequest, signal?: AbortSignal) =>
  request<MessagePage>("POST", "/api/v1/search", body, signal);

/**
 * searchTexts lets the mail servers search message texts, and streams what they find as one
 * JSON object per line. Closing the request ends the search.
 */
export const searchTextsUrl = () => "/api/v1/search/texts";

/** searchContacts finds up to 200 contacts, without those that are hidden. */
export const searchContacts = (body: SearchElsewhereRequest, signal?: AbortSignal) =>
  request<FoundContacts>("POST", "/api/v1/search/contacts", body, signal);

/** searchTasks finds up to 200 tasks, without those that are hidden. */
export const searchTasks = (body: SearchElsewhereRequest, signal?: AbortSignal) =>
  request<FoundTasks>("POST", "/api/v1/search/tasks", body, signal);

/** searchCalendar finds up to 200 events, without those that are hidden. */
export const searchCalendar = (body: SearchElsewhereRequest, signal?: AbortSignal) =>
  request<FoundEvents>("POST", "/api/v1/search/calendar", body, signal);

export const listDrafts = () =>
  request<DraftSummary[]>("GET", "/api/v1/drafts");

/** createDraft starts a message: a new one, or one that answers or forwards another. */
export const createDraft = (body: DraftRequest) =>
  request<Draft>("POST", "/api/v1/drafts", body);

export const getDraft = (id: number) =>
  request<Draft>("GET", `/api/v1/drafts/${id}`);

export const updateDraft = (id: number, body: DraftContent, signal?: AbortSignal) =>
  request<void>("PUT", `/api/v1/drafts/${id}`, body, signal);

export const deleteDraft = (id: number) =>
  request<void>("DELETE", `/api/v1/drafts/${id}`);

/**
 * closeDraft says that the user has stopped writing, so that the copy on the mail server can
 * follow at once.
 */
export const closeDraft = (id: number) =>
  request<void>("POST", `/api/v1/drafts/${id}/closed`);

/**
 * convertText changes between plain and formatted text, or reads HTML that was pasted.
 * It stores nothing.
 */
export const convertText = (body: Partial<ConvertRequest>) =>
  request<ConvertedText>("POST", "/api/v1/drafts/convert", body);

/**
 * upload attaches a file to a draft. The form has the field "draftId", and then the file as
 * "file", or as "image" if it belongs into the text. The answer is an Upload.
 */
export const uploadUrl = () => "/api/v1/uploads";

export const listKeys = () =>
  request<KeyList>("GET", "/api/v1/keys");

export const createKey = (body: NewKey) =>
  request<KeyList>("POST", "/api/v1/keys", body);

export const importKey = (body: KeyFile) =>
  request<KeyList>("POST", "/api/v1/keys/import", body);

/** unlockKeys opens the user's keys for this login, until it ends. */
export const unlockKeys = (body: KeyPassphrase) =>
  request<void>("POST", "/api/v1/keys/unlock", body);

/** lockKeys forgets them again. */
export const lockKeys = () =>
  request<void>("POST", "/api/v1/keys/lock");

/**
 * backupKey needs a confirmation, see confirm: whoever has the file can try passphrases for
 * as long as they want.
 */
export const backupKey = (id: number) =>
  request<KeyBackup>("GET", `/api/v1/keys/${id}/backup`);

/**
 * deleteKey needs a confirmation, too: what was encrypted to the key is lost without a
 * backup.
 */
export const deleteKey = (id: number) =>
  request<void>("DELETE", `/api/v1/keys/${id}`);

export const addOtherKeys = (body: NewOtherKeys) =>
  request<KeyList>("POST", "/api/v1/keys/others", body);

/** searchOtherKey asks the domain of an address for its key. */
export const searchOtherKey = (body: KeyAddress) =>
  request<KeyList>("POST", "/api/v1/keys/others/search", body);

/** verifyOtherKey notes that the user has compared the fingerprint. */
export const verifyOtherKey = (id: number, body: KeyVerified) =>
  request<void>("PATCH", `/api/v1/keys/others/${id}`, body);

export const deleteOtherKey = (id: number) =>
  request<void>("DELETE", `/api/v1/keys/others/${id}`);

export const listTags = () =>
  request<TagList>("GET", "/api/v1/tags");

export const createTag = (body: NewTag) =>
  request<Tag>("POST", "/api/v1/tags", body);

export const sortTags = (body: TagOrder) =>
  request<void>("PUT", "/api/v1/tags/order", body);

export const updateTag = (id: number, body: TagLook) =>
  request<void>("PUT", `/api/v1/tags/${id}`, body);

/**
 * deleteTag removes a tag, and with messages its keyword, too. If that does not work
 * everywhere, for example because an account is not reachable, the tag stays, so that the
 * user can try again.
 */
export const deleteTag = (id: number, query: { messages?: boolean } = {}) =>
  request<RemovedTag>("DELETE", withQuery(`/api/v1/tags/${id}`, query));

/** taggedMessages is listMessages for a tag, in all accounts. */
export const taggedMessages = (id: number, query: { before?: string; until?: string; limit?: number; places?: number; grouped?: boolean } = {}) =>
  request<MessagePage>("GET", withQuery(`/api/v1/tags/${id}/messages`, query));

export const listTemplates = () =>
  request<Template[]>("GET", "/api/v1/templates");

export const createTemplate = (body: NewTemplate) =>
  request<Template>("POST", "/api/v1/templates", body);

export const updateTemplate = (id: number, body: TemplateContent) =>
  request<void>("PUT", `/api/v1/templates/${id}`, body);

export const deleteTemplate = (id: number) =>
  request<void>("DELETE", `/api/v1/templates/${id}`);

/** getUpload returns a file of a draft, which the editor needs for the images in the text. */
export const getUploadUrl = (id: number) => `/api/v1/uploads/${id}`;

export const deleteUpload = (id: number) =>
  request<void>("DELETE", `/api/v1/uploads/${id}`);

/**
 * sendMessage puts a draft into the outbox. It is sent in the background. Status 403 can ask
 * for the passphrase of the user's key, see unlockKeys.
 */
export const sendMessage = (body: SendRequest) =>
  request<SendResponse>("POST", "/api/v1/messages/send", body);

export const listOutbox = () =>
  request<OutboxItem[]>("GET", "/api/v1/outbox");

/** retryOutbox sends a message now. */
export const retryOutbox = (id: number) =>
  request<void>("POST", `/api/v1/outbox/${id}/retry`);

export const rescheduleOutbox = (id: number, body: NewTime) =>
  request<void>("PUT", `/api/v1/outbox/${id}/time`, body);

/** editOutbox takes a message back and returns the id of its draft. */
export const editOutbox = (id: number) =>
  request<EditResponse>("POST", `/api/v1/outbox/${id}/edit`);

export const discardOutbox = (id: number) =>
  request<void>("DELETE", `/api/v1/outbox/${id}`);

/** suggestAddresses finds contacts and people known from mail. */
export const suggestAddresses = (query: { q: string }) =>
  request<Suggestion[]>("GET", withQuery("/api/v1/addresses", query));

/**
 * listCalendars returns the calendars as they were loaded last, with those that others
 * share. Someone without an account can have some of these.
 */
export const listCalendars = () =>
  request<Calendars>("GET", "/api/v1/calendars");

export const createCalendar = (body: NewCalendar) =>
  request<void>("POST", "/api/v1/calendars", body);

/** refreshCalendars starts a sync and does not wait for it. */
export const refreshCalendars = () =>
  request<void>("POST", "/api/v1/calendars/refresh");

export const updateBirthdays = (body: Partial<BirthdaysChange>) =>
  request<void>("PATCH", "/api/v1/calendars/birthdays", body);

export const subscribe = (body: NewSubscription) =>
  request<void>("POST", "/api/v1/calendars/subscriptions", body);

/** lookAtAddress says what is at an address, before the user subscribes to it. */
export const lookAtAddress = (body: CalendarAddress) =>
  request<CalendarPreview>("POST", "/api/v1/calendars/subscriptions/look", body);

/** updateSubscription changes what only Scrinium knows of the calendar. */
export const updateSubscription = (id: number, body: Partial<SubscriptionChange>) =>
  request<void>("PATCH", `/api/v1/calendars/subscriptions/${id}`, body);

export const endSubscription = (id: number) =>
  request<void>("DELETE", `/api/v1/calendars/subscriptions/${id}`);

/**
 * updateCalendar hides a calendar or shows it again and makes it read-only or not, which
 * only concerns Scrinium, and changes its name or colour on the server.
 */
export const updateCalendar = (id: number, body: Partial<CalendarChange>) =>
  request<void>("PATCH", `/api/v1/calendars/${id}`, body);

export const deleteCalendar = (id: number, body: CalendarRemoval) =>
  request<void>("DELETE", `/api/v1/calendars/${id}`, body);

export const listEvents = (query: { from: string; to: string; timeZone: string }) =>
  request<CalendarPeriod>("GET", withQuery("/api/v1/calendar/events", query));

/** createEvent stores an event. Status 409 can ask whether to tell the participants. */
export const createEvent = (body: Partial<NewEvent>, query: { timeZone: string; language?: string }) =>
  request<SavedEvent>("POST", withQuery("/api/v1/calendar/events", query), body);

export const undoDeleteEvent = (body: RemovedEvent, query: { timeZone: string }) =>
  request<SavedEvent>("POST", withQuery("/api/v1/calendar/events/undo", query), body);

/**
 * getEvent returns one occurrence of an event, or with following the series that would begin
 * with it.
 */
export const getEvent = (id: number, query: { key?: string; timeZone: string; following?: boolean }) =>
  request<CalendarEventDetails>("GET", withQuery(`/api/v1/calendar/events/${id}`, query));

/**
 * updateEvent changes the fields that are given. Status 409 asks the user to decide,
 * see EventRefusal.
 */
export const updateEvent = (id: number, body: Partial<EventChange>, query: { timeZone: string; language?: string }) =>
  request<SavedEvent>("PUT", withQuery(`/api/v1/calendar/events/${id}`, query), body);

export const deleteEvent = (id: number, body: EventRemoval, query: { timeZone: string; language?: string }) =>
  request<RemovedEvent>("DELETE", withQuery(`/api/v1/calendar/events/${id}`, query), body);

/** answerEvent changes an earlier answer from the calendar. */
export const answerEvent = (id: number, body: EventAnswer, query: { timeZone: string }) =>
  request<AnsweredInvitation>("POST", withQuery(`/api/v1/calendar/events/${id}/answer`, query), body);

/** inviteAgain tells the participants about an event as it is. */
export const inviteAgain = (id: number, body: EventInvite, query: { timeZone: string; language?: string }) =>
  request<AnsweredInvitation>("POST", withQuery(`/api/v1/calendar/events/${id}/invite`, query), body);

export const listTaskLists = () =>
  request<TaskLists>("GET", "/api/v1/tasks/lists");

export const createTaskList = (body: NewCalendar) =>
  request<void>("POST", "/api/v1/tasks/lists", body);

/**
 * listTasks returns all tasks that are not done, the most urgent first, or the last 200 that
 * are.
 */
export const listTasks = (query: { done?: boolean; timeZone: string }) =>
  request<Tasks>("GET", withQuery("/api/v1/tasks", query));

export const createTask = (body: Partial<NewTask>, query: { timeZone: string }) =>
  request<SavedTask>("POST", withQuery("/api/v1/tasks", query), body);

/** undoTask takes back the last change of a task, or brings back one that was deleted. */
export const undoTask = (body: RemovedTask, query: { timeZone: string }) =>
  request<SavedTask>("POST", withQuery("/api/v1/tasks/undo", query), body);

export const getTask = (id: number, query: { timeZone: string }) =>
  request<TaskDetails>("GET", withQuery(`/api/v1/tasks/${id}`, query));

/**
 * updateTask changes the fields that are given. Status 409 means that someone else was
 * faster.
 */
export const updateTask = (id: number, body: Partial<TaskChange>, query: { timeZone: string }) =>
  request<SavedTask>("PUT", withQuery(`/api/v1/tasks/${id}`, query), body);

/** deleteTask removes a task. Those that belong to it stay. */
export const deleteTask = (id: number, body: TaskRemoval, query: { timeZone: string }) =>
  request<RemovedTask>("DELETE", withQuery(`/api/v1/tasks/${id}`, query), body);

/**
 * getInvitation compares the invitation in a message with the calendar. Like every GET
 * request, it changes nothing. One in the mail of someone else is only shown.
 */
export const getInvitation = (id: number, query: { timeZone: string }) =>
  request<Invitation>("GET", withQuery(`/api/v1/messages/${id}/invitation`, query));

/**
 * answerInvitation changes the calendar first, then it sends the answer. If the first fails,
 * nobody is told something that is not true.
 */
export const answerInvitation = (id: number, body: InvitationAnswer, query: { timeZone: string }) =>
  request<AnsweredInvitation>("POST", withQuery(`/api/v1/messages/${id}/invitation`, query), body);

/**
 * listAddressBooks returns the address books as they were loaded last, with those that
 * others share.
 */
export const listAddressBooks = () =>
  request<AddressBooks>("GET", "/api/v1/address-books");

export const createAddressBook = (body: NewAddressBook) =>
  request<void>("POST", "/api/v1/address-books", body);

/** refreshAddressBooks starts a sync and does not wait for it. */
export const refreshAddressBooks = () =>
  request<void>("POST", "/api/v1/address-books/refresh");

/**
 * updateAddressBook hides an address book or shows it again and makes it read-only or not,
 * which only concerns Scrinium, and changes its name on the server.
 */
export const updateAddressBook = (id: number, body: Partial<AddressBookChange>) =>
  request<void>("PATCH", `/api/v1/address-books/${id}`, body);

export const deleteAddressBook = (id: number, body: AddressBookRemoval) =>
  request<void>("DELETE", `/api/v1/address-books/${id}`, body);

/**
 * listContacts returns all contacts of all address books, also of hidden ones, and those
 * that others share.
 */
export const listContacts = () =>
  request<Contact[]>("GET", "/api/v1/contacts");

export const createContact = (body: Partial<NewContact>) =>
  request<SavedContact>("POST", "/api/v1/contacts", body);

export const undoDeleteContact = (body: RemovedContact) =>
  request<SavedContact>("POST", "/api/v1/contacts/undo", body);

export const getContact = (id: number) =>
  request<ContactDetails>("GET", `/api/v1/contacts/${id}`);

/**
 * updateContact changes the fields that are given. Status 409 asks the user to decide,
 * see ContactRefusal.
 */
export const updateContact = (id: number, body: Partial<ContactChange>) =>
  request<SavedContact>("PUT", `/api/v1/contacts/${id}`, body);

export const deleteContact = (id: number, body: ContactRemoval) =>
  request<RemovedContact>("DELETE", `/api/v1/contacts/${id}`, body);

export const setContactCategory = (id: number, body: ContactCategory) =>
  request<void>("PUT", `/api/v1/contacts/${id}/category`, body);

export const listDuplicates = () =>
  request<DuplicateContacts[]>("GET", "/api/v1/contacts/duplicates");

export const notDuplicates = (body: ContactPair) =>
  request<void>("POST", "/api/v1/contacts/duplicates/ignore", body);

export const mergeContacts = (body: ContactMerger) =>
  request<MergedContact>("POST", "/api/v1/contacts/merge", body);

/** previewMerge says what one contact would be made of two, without changing anything. */
export const previewMerge = (body: ContactMerger) =>
  request<MergePreview>("POST", "/api/v1/contacts/merge/preview", body);

export const undoMerge = (body: RemovedContact) =>
  request<UndoneMerge>("POST", "/api/v1/contacts/merge/undo", body);

/**
 * listContactGroups returns all groups, also those of hidden address books, and those that
 * others share.
 */
export const listContactGroups = () =>
  request<ContactGroup[]>("GET", "/api/v1/contact-groups");

export const createContactGroup = (body: NewContactGroup) =>
  request<CreatedContactGroup>("POST", "/api/v1/contact-groups", body);

export const undoDeleteContactGroup = (body: RemovedContact) =>
  request<void>("POST", "/api/v1/contact-groups/undo", body);

/** updateContactGroup changes the name or the members. There is no conflict, see GroupChange. */
export const updateContactGroup = (id: number, body: ContactGroupChange) =>
  request<void>("PUT", `/api/v1/contact-groups/${id}`, body);

export const deleteContactGroup = (id: number) =>
  request<RemovedContact>("DELETE", `/api/v1/contact-groups/${id}`);

/**
 * listContactMessages returns the latest messages from a contact and to them. The contact
 * may be someone else's one day, but the mail is always that of the user.
 */
export const listContactMessages = (id: number) =>
  request<ContactMessage[]>("GET", `/api/v1/contacts/${id}/messages`);

export const getContactPhotoUrl = (id: number) => `/api/v1/contacts/${id}/photo`;

/** exportEverything sends all calendars and address books in one file. */
export const exportEverythingUrl = () => "/api/v1/export";

/** exportCalendar sends a calendar as a file. */
export const exportCalendarUrl = (id: number) => `/api/v1/calendars/${id}/export`;

/** exportAddressBook sends an address book as a file. */
export const exportAddressBookUrl = (id: number) => `/api/v1/address-books/${id}/export`;

export const getImport = () =>
  request<CurrentImport>("GET", "/api/v1/import");

/**
 * readImport takes files, each as "file" of a form, and stores nothing yet. The answer is an
 * Import.
 */
export const readImportUrl = () => "/api/v1/import";

/** previewImport says what an import would do. */
export const previewImport = (id: string, body: ImportPreviewRequest) =>
  request<ImportPreview[]>("POST", `/api/v1/import/${encodeURIComponent(id)}/preview`, body);

export const startImport = (id: string, body: ImportStart) =>
  request<Import>("POST", `/api/v1/import/${encodeURIComponent(id)}/start`, body);

export const undoImport = (id: string) =>
  request<Import>("POST", `/api/v1/import/${encodeURIComponent(id)}/undo`);

/** stopImport ends an import, or forgets one that does not run. */
export const stopImport = (id: string) =>
  request<void>("DELETE", `/api/v1/import/${encodeURIComponent(id)}`);

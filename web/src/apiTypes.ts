// Generated from the Go code by `make types`. Do not edit.

/** Sentence is one of the phrases in this package, with its details filled in. */
export type Sentence = {
  /** code names the phrase. It is empty for texts that are not translated. */
  code?: string;
  /** for the {placeholders} */
  values?: Record<string, string>;
  /** in English */
  text: string;
};

/** ServerText is what to tell the user: one or more sentences, or nil for nothing. */
export type ServerText = Sentence[];

/** ErrorResponse is the answer to a request that failed. */
export type ErrorResponse = {
  error: ServerText;
  /** retryAfterSeconds is how long to wait after too many attempts. */
  retryAfterSeconds?: number;
};

/** Status is about this installation. */
export type Status = {
  version: string;
  schemaVersion: number;
  /** of the logged-in user */
  accounts: number;
  /** hasSecretKey is false if mail passwords cannot be stored or read. */
  hasSecretKey: boolean;
  /**
   * calendarServer is the address of the built-in server for calendars and contacts, or empty
   * if the administrator has set none.
   */
  calendarServer: string;
  /** maxUploadBytes limits all attachments of a message together. */
  maxUploadBytes: number;
  /** minSyncMinutes is the shortest time between two looks at a server that can be chosen. */
  minSyncMinutes: number;
};

export type LoginRequest = {
  name: string;
  password: string;
};

/**
 * LoginAnswer has one of both: the user, who is logged in now, or a ticket for the second
 * step.
 */
export type LoginAnswer = {
  user?: User;
  /** ticket goes back with a code. It works for five minutes. */
  ticket?: string;
};

/** LoginWithCode is the second step of a login. The code is from an app, or a recovery code. */
export type LoginWithCode = {
  ticket: string;
  code: string;
};

/** CodeLogin is the answer to a login with a code. */
export type CodeLogin = {
  user: User;
  /** codesLeft is how many recovery codes are left, if it was one. */
  codesLeft?: number;
};

/** SecondFactor is what users see of theirs. */
export type SecondFactor = {
  on: boolean;
  /** empty if it is off */
  since: string;
  /** codesLeft is how many recovery codes were not used yet. */
  codesLeft: number;
};

/** SecondFactorSettings is that of a user, and why it cannot be turned on. */
export type SecondFactorSettings = SecondFactor & {
  problem?: ServerText;
};

/** NewFactor is what an app needs. */
export type NewFactor = {
  /** for turning it on */
  setup: string;
  /** base32, as apps want it */
  key: string;
};

/** FactorProof is the first code of an app. */
export type FactorProof = {
  setup: string;
  code: string;
};

/** RecoveryCodes are shown once: Scrinium does not know them afterwards. */
export type RecoveryCodes = {
  codes: string[];
};

/** User is a person who can log in. */
export type User = {
  id: number;
  name: string;
  /** admin means that they manage the users. */
  admin: boolean;
};

/** KeyList is everything for encrypted mail. */
export type KeyList = {
  own: OwnKey[];
  others: OtherKey[];
  /** problem says why there cannot be keys of one's own. */
  problem?: ServerText;
};

/** OwnKey is a key of the user. */
export type OwnKey = {
  id: number;
  fingerprint: string;
  addresses: string[];
  /** when it came here */
  createdAt: string;
  /** expires is empty if it never does. */
  expires: string;
  /** unlocked means that this login can use it. */
  unlocked: boolean;
  /** public is the half for others, as text. */
  public: string;
};

/** OtherKey is the key of someone else. */
export type OtherKey = {
  id: number;
  address: string;
  fingerprint: string;
  source: KeySource;
  /** verified means that the user has compared the fingerprint. */
  verified: boolean;
  addedAt: string;
  /** usable is false if it has expired, for example. */
  usable: boolean;
};

/** NewKey is a key to be made. */
export type NewKey = {
  /** addresses are of the user, one key can have several. */
  addresses: string[];
  passphrase: string;
};

/** KeyFile is a private key from another program. */
export type KeyFile = {
  key: string;
  passphrase: string;
};

export type KeyPassphrase = {
  passphrase: string;
};

/** KeyBackup is a private key that only its passphrase opens. */
export type KeyBackup = {
  key: string;
};

/**
 * NewOtherKeys has keys as text, or names the attachment of a message with the key of its
 * sender.
 */
export type NewOtherKeys = {
  key?: string;
  messageId?: number;
  part?: string;
  /**
   * replace the key that an address has. Without it, status 409 with the code keyChanged asks
   * for that.
   */
  replace: boolean;
};

/** KeyAddress is whose key to look for. */
export type KeyAddress = {
  address: string;
  /** see newOtherKeys */
  replace: boolean;
};

export type KeyVerified = {
  verified: boolean;
};

/** Protection is what is known about an encrypted or signed message. */
export type Protection = {
  state: ProtectionState;
  signature: SignatureState;
  /**
   * verified means that the user has compared the key of the signature, or that it is their
   * own.
   */
  verified: boolean;
};

/** KeyOffer is a key that came with a message. */
export type KeyOffer = {
  /** part is the attachment. */
  part: string;
  fingerprint: string;
  /** another means that the user has another key for the sender. */
  another: boolean;
};

/** KeySource is where the key of someone else came from. */
export type KeySource =
  | "file"
  | "mail"
  | "domain";

/** ProtectionState says how far an encrypted message can be read. */
export type ProtectionState =
  | ""
  | "open"
  | "locked" // the passphrase is needed
  | "noKey" // it is for a key that is not here
  | "broken"
  | "smime"; // which Scrinium does not know

/** SignatureState says what is known about a signature. */
export type SignatureState =
  | ""
  | "valid"
  | "unknown"
  | "outdated"
  | "wrong"
  | "otherSender";

/**
 * UserEntry is a user as administrators see them. It says nothing about what they have in
 * Scrinium.
 */
export type UserEntry = {
  id: number;
  name: string;
  admin: boolean;
  locked: boolean;
  /** lastSeenAt is empty if they are logged in nowhere. To the hour. */
  lastSeenAt: string;
  /** invitedUntil is when their invitation ends. It is empty without an open one. */
  invitedUntil: string;
  /**
   * lastAdmin means that they have to stay an administrator who can log in, because there is
   * no other one.
   */
  lastAdmin: boolean;
  /** secondFactor means that they need a code after the password. */
  secondFactor: boolean;
};

/** UserList is every user, and why nobody can be invited. */
export type UserList = {
  users: UserEntry[];
  /** noInvitations is missing if there can be invitations. */
  noInvitations?: ServerText;
};

/** UserInvitation is shown once: Scrinium does not know the link afterwards. */
export type UserInvitation = {
  link: string;
  expiresAt: string;
};

/** BackupState is what administrators see of the backups. */
export type BackupState = {
  /** enabled is whether Scrinium makes backups by itself. */
  enabled: boolean;
  /** lastAt is empty if there is none. */
  lastAt?: string;
  /** of the last one, in bytes */
  size: number;
  /** error is why the last try has failed. It is missing if it has not. */
  error?: ServerText;
};

/** NewUser is someone who gets access. Without a password, they get an invitation. */
export type NewUser = {
  name: string;
  admin: boolean;
  password?: string;
};

/** CreatedUser has the invitation if there was no password. */
export type CreatedUser = {
  id: number;
  invitation?: UserInvitation;
};

/** PasswordReset replaces a password. Without a new one, the user gets an invitation. */
export type PasswordReset = {
  password?: string;
  /** removePasskeys is for a lost device. Otherwise they keep working. */
  removePasskeys: boolean;
  /** removeSecondFactor is for a lost phone, too, if there are no recovery codes any more. */
  removeSecondFactor: boolean;
};

/** PasswordResetDone has the invitation if there was no password. */
export type PasswordResetDone = {
  invitation?: UserInvitation;
};

export type UserLock = {
  locked: boolean;
};

export type UserRole = {
  admin: boolean;
};

/** DeletedUser says what is left elsewhere. */
export type DeletedUser = {
  notice: ServerText;
};

export type PasswordChange = {
  old: string;
  new: string;
};

export type InvitationToken = {
  token: string;
};

/** InvitedUser is who an invitation is for. */
export type InvitedUser = {
  name: string;
};

/** ChosenPassword is what someone answers to an invitation to Scrinium. */
export type ChosenPassword = {
  token: string;
  password: string;
};

/** FirstUser is who begins with a new installation. */
export type FirstUser = {
  /** the one in the log */
  code: string;
  name: string;
  password: string;
};

/** LoginMethod is how someone has logged in. */
export type LoginMethod =
  | "password"
  | "passkey";

/** LoginEntry is a session as shown to its user. */
export type LoginEntry = {
  id: number;
  userAgent: string;
  createdAt: string;
  /** to the hour */
  lastSeenAt: string;
  method: LoginMethod;
  /** current is the login of the browser that asks. */
  current: boolean;
  /**
   * deviceId is set if the browser gets notifications, and deviceName is what it has called
   * itself then.
   */
  deviceId?: number;
  deviceName?: string;
};

/** Passkey is one as shown to its user. */
export type Passkey = {
  id: number;
  name: string;
  createdAt: string;
  /** empty if never */
  lastUsedAt: string;
  /** elsewhere means that it belongs to another address of Scrinium, and does not work here. */
  elsewhere: boolean;
  /** copied means that its counter once went backwards. There may be a copy. */
  copied: boolean;
};

/** PasskeySettings are the passkeys of a user, and why there cannot be any. */
export type PasskeySettings = {
  passkeys: Passkey[];
  problem?: ServerText;
};

/** PasskeyRequest is what a browser needs to use a passkey. */
export type PasskeyRequest = {
  challenge: string;
  rpId: string;
  /** allowed are the ids of those that count. Without any, it is every one for this address. */
  allowed: string[];
};

/** NewPasskeyRequest is what a browser needs to make a passkey. */
export type NewPasskeyRequest = {
  challenge: string;
  rpId: string;
  userHandle: string;
  userName: string;
  algorithms: number[];
  /** existing are the ids of those that the user has. A device needs only one. */
  existing: string[];
};

/** PasskeyAssertion is what a browser says when a passkey is used. */
export type PasskeyAssertion = {
  id: string;
  clientData: string;
  authenticatorData: string;
  signature: string;
  /** userHandle says whose passkey it is. */
  userHandle: string;
};

/** PasskeyRegistration is what a browser says about a new passkey. */
export type PasskeyRegistration = {
  id: string;
  clientData: string;
  authenticatorData: string;
  /** publicKey is a DER SubjectpublicKeyInfo. */
  publicKey: string;
  algorithm: number;
};

/** PasskeyLogin is the answer to a login with a passkey. */
export type PasskeyLogin = {
  user: User;
  /** copied means that there may be a copy of the passkey. */
  copied: boolean;
};

export type PasskeyName = {
  name: string;
};

/** NewPasskey is a passkey that the browser has made. */
export type NewPasskey = {
  name: string;
  passkey: PasskeyRegistration;
};

/** Confirmation has a password or a passkey. */
export type Confirmation = {
  password?: string;
  /** code belongs to the password, for users with a second factor. */
  code?: string;
  passkey?: PasskeyAssertion;
};

/** Locale is a language that users can choose. */
export type Locale = {
  code: string;
  /** in the language itself */
  name: string;
};

/** ContactOrder is the name that counts when contacts are sorted. */
export type ContactOrder =
  | "last"
  | "first";

/** NotifyDetail is how much a notification says. Others may see the screen. */
export type NotifyDetail =
  | "subject" // sender and subject
  | "sender" // only the sender
  | "none"; // only that there is something new

/** ColorMode says whether the interface is light or dark. */
export type ColorMode =
  | "system" // as the device
  | "light"
  | "dark";

/** Preferences are what users can choose for themselves. */
export type Preferences = {
  markSeenOnOpen: boolean;
  /** language is the code of one, or empty for that of the browser. */
  language: string;
  contactOrder: ContactOrder;
  notifyDetail: NotifyDetail;
  /** formatting is on in new messages. */
  formatting: boolean;
  /** conversations are one entry in the lists of messages. */
  conversations: boolean;
  /** reminders of events are shown as notifications. */
  reminders: boolean;
  /** unreadBadge shows the number of unread messages on the app's icon. */
  unreadBadge: boolean;
  /** undoSeconds is how long a message can be taken back after sending: 0, 5, 10, 20 or 30. */
  undoSeconds: number;
  /**
   * theme is the id of one, or empty for the default. The browser knows which there are,
   * and takes the default for others.
   */
  theme: string;
  colorMode: ColorMode;
  /** tasksInCalendar shows tasks in the calendar on the day they are due. */
  tasksInCalendar: boolean;
  /**
   * syncFoldersMinutes is how often Scrinium looks into the folders of the mail, but the
   * inbox, and syncDavMinutes the same for calendars, contacts and tasks. Both are one of
   * pace.Choices, and each account can have its own.
   */
  syncFoldersMinutes: number;
  syncDavMinutes: number;
  /**
   * syncFeedsMinutes is for calendars from an address: 60, 360 or 1440, or 0 for as often as
   * their file says.
   */
  syncFeedsMinutes: number;
};

/**
 * NotificationSettings is everything about notifications, except how much they say, which is
 * one of the preferences.
 */
export type NotificationSettings = {
  /**
   * publicKey is what a browser needs to turn them on. It is empty if Scrinium has no secret
   * key.
   */
  publicKey: string;
  devices: NotificationDevice[];
  /** silent has the ids of the accounts that do not notify. */
  silent: number[];
};

/** NotificationDevice is a browser that gets notifications. */
export type NotificationDevice = {
  id: number;
  name: string;
  createdAt: string;
  /** current is the browser that asks. */
  current: boolean;
};

/** PushSubscriptionKeys is what a browser gives out for sending to it. */
export type PushSubscriptionKeys = {
  /** at the push service */
  endpoint: string;
  /** the browser's key */
  p256dh: string;
  /** a secret for the encryption */
  auth: string;
};

/** NewDevice registers the browser that sends it. */
export type NewDevice = {
  subscription: PushSubscriptionKeys;
  name: string;
  /** language is the one the interface has there. */
  language: string;
  /** timeZone is where the browser is, such as Europe/Berlin. */
  timeZone: string;
};

/** AccountNotify is whether an account notifies of new mail. */
export type AccountNotify = {
  notify: boolean;
};

/** PageVisibility tells whether the user can see a window. While they do, notifications wait. */
export type PageVisibility = {
  /** page is the name the window has given itself when it opened the stream of events. */
  page: string;
  visible: boolean;
};

/**
 * NotificationAction is a button in a notification about messages. The service worker sends
 * it, see web/public/sw.js.
 */
export type NotificationAction = {
  messages: number[];
  /** mailbox is where they were when the notification was made. */
  mailbox: number;
  /** action is "archive" or "seen". */
  action: Action;
};

/** UnreadNumber is for the icon. It is missing if the user wants none there. */
export type UnreadNumber = {
  unread?: number;
};

/** ReminderMark names a reminder that was shown. */
export type ReminderMark = {
  mark: string;
};

/** Security says how a connection is encrypted. */
export type Security =
  | "tls" // from the first byte
  | "starttls" // upgraded after connecting; required, never skipped
  | "none"; // for test servers and servers on this machine

/** AuthMethod is how an account logs in to its servers. */
export type AuthMethod =
  | "password"
  | "xoauth2"; // with tokens of an OAuth provider

/**
 * AccountIcon is what the round button of an account shows in place of its letter. The
 * database knows the same names, and the browser has the drawings.
 */
export type AccountIcon =
  | "" // the letter
  | "home"
  | "work"
  | "people"
  | "family"
  | "school"
  | "shop"
  | "travel"
  | "money"
  | "health"
  | "sport"
  | "music"
  | "star"
  | "globe"
  | "letter"
  | "tool"
  | "leaf"
  | "gmail"
  | "outlook"
  | "posteo"
  | "mailboxorg"
  | "fastmail"
  | "gmx"
  | "webde";

/** AccountOrder has the ids of accounts, the first one first. */
export type AccountOrder = {
  ids: number[];
};

/**
 * AccountPace is how often Scrinium looks at one account, in minutes. 0 is as for all
 * accounts of the user.
 */
export type AccountPace = {
  /** the folders of the mail, but the inbox */
  syncFoldersMinutes: number;
  /** calendars, contacts and tasks */
  syncDavMinutes: number;
};

/**
 * AccountSettings is everything about an account that the user can edit, except the
 * passwords. It has mail, calendars and contacts, or both.
 */
export type AccountSettings = {
  name: string;
  /** #rrggbb */
  color: string;
  /** empty for the letter */
  icon: AccountIcon;
  /** false pauses syncing */
  enabled: boolean;
  /**
   * readOnly changes nothing on the servers and sends nothing. The SMTP server can be missing
   * then; one from before stays as it is.
   */
  readOnly: boolean;
  /** null if it has none */
  mail: MailSettings | null;
  /** the same for calendars, contacts and tasks */
  dav: DAVSettings | null;
};

/** MailSettings are those of an account that has mail. */
export type MailSettings = {
  email: string;
  imapHost: string;
  imapPort: number;
  imapSecurity: Security;
  smtpHost: string;
  smtpPort: number;
  smtpSecurity: Security;
  username: string;
  /**
   * saveSent stores a copy of sent mail in the Sent folder. Off if the provider does that
   * itself.
   */
  saveSent: boolean;
  /** saveDrafts keeps copies of drafts in the Drafts folder. */
  saveDrafts: boolean;
  /** The server for rules (ManageSieve). What is empty is that of IMAP, or usual. */
  sieveHost?: string;
  sievePort?: number;
  sieveSecurity?: Security;
};

/** DAVSettings are those of an account that has calendars, contacts and tasks. */
export type DAVSettings = {
  /** builtin is the server that the administrator has set. Its address cannot be changed. */
  builtin: boolean;
  address: string;
  /** contactsAddress is only for providers that have the contacts on another server. */
  contactsAddress?: string;
  /** mailLogin uses the login of the mail. Then the user name is that one. */
  mailLogin: boolean;
  username: string;
  /**
   * alsoTo are other servers that the login may go to, because the one of the address has said
   * that the data is there. See dav.Origin.
   */
  alsoTo?: string[];
};

/**
 * Passwords are those that the user has entered. Nil keeps the stored one, which is only
 * allowed while it goes to the same places: otherwise someone with access to an open session
 * could send it to a server of their own.
 */
export type Passwords = {
  /** of the mail */
  password?: string;
  /** davPassword is for a login of its own, not for that of the mail. */
  davPassword?: string;
};

/**
 * PictureChange is a picture that comes with an account. The browser makes a PNG of any
 * file, also of an SVG: that could have scripts, so it never gets here.
 */
export type PictureChange = {
  /**
   * newPicture is a PNG of 160 x 160 pixels in base64. Without it, the picture stays, and if
   * it is empty, it goes.
   */
  newPicture?: string;
};

/** NewAccount is an account, its passwords and its picture. */
export type NewAccount = AccountSettings & Passwords & PictureChange;

/** AccountChange keeps the stored passwords and the picture if there are none in it. */
export type AccountChange = AccountSettings & Passwords & PictureChange;

/**
 * Sender is an address that an account can send from. Whether the server accepts it shows
 * only when sending.
 */
export type Sender = {
  id: number;
  address: string;
  name: string;
  /** signature is plain text, without the line that separates it. */
  signature: string;
  /** the address of the account, which cannot be removed */
  main: boolean;
  /** for new messages */
  default: boolean;
  /** needsName means that the user has not decided about the name yet. */
  needsName: boolean;
};

/** NewSender is an address to add. */
export type NewSender = {
  address: string;
  name: string;
  signature: string;
};

/** SenderChange has the fields to change. Nil stays as it is. */
export type SenderChange = {
  name?: string;
  signature?: string;
  /** only true: another one has to take over */
  default?: boolean;
};

/**
 * Account is a stored account. The passwords are never part of it. Its first fields are
 * those of Settings, so that a change can be laid over them.
 */
export type Account = AccountPace & {
  id: number;
  name: string;
  color: string;
  /** empty for its letter */
  icon: AccountIcon;
  enabled: boolean;
  readOnly: boolean;
  /**
   * picture goes before the icon. It is empty without one, and otherwise another text for each
   * picture.
   */
  picture?: string;
  /** null if it has none */
  mail: AccountMail | null;
  /** the same for calendars, contacts and tasks */
  dav: AccountDAV | null;
};

/** AccountMail is what an account has of mail. */
export type AccountMail = MailSettings & {
  /** hasPassword is false if there is no password, or none that the current key can decrypt. */
  hasPassword: boolean;
  authMethod: AuthMethod;
  /** only with XOAuth2 */
  provider?: string;
  /**
   * needsSignIn means that the permission of the provider has ended, or cannot be read with
   * the current key.
   */
  needsSignIn: boolean;
  /** senders are the addresses to send from, the account's own first. */
  senders: Sender[];
  /**
   * authServer is the confirmed name with which the mail server signs its checks of senders.
   * It is empty without one, and "-" for a server without a name.
   */
  authServer: string;
  /** hasRules means that Scrinium has stored rules on the server. */
  hasRules: boolean;
  /** autoReply is missing while no reply is switched on. It is what Scrinium has seen last. */
  autoReply?: AutoReply;
};

/** AccountDAV is what an account has of calendars, contacts and tasks. */
export type AccountDAV = DAVSettings & {
  /** hasPassword is about the login that it uses, which can be that of the mail. */
  hasPassword: boolean;
};

/**
 * AccountTest is what to try. Without a password, the stored one of the account is used,
 * if it was entered for the same servers.
 */
export type AccountTest = AccountSettings & Passwords & {
  accountId?: number;
};

export type ConnectionResult = {
  ok: boolean;
  error?: ServerText;
};

/** AccountTestResult is null for what the account does not have. */
export type AccountTestResult = {
  imap: ConnectionResult | null;
  /** a read-only account has no login for sending */
  smtp: ConnectionResult | null;
  dav: ConnectionResult | null;
};

/** CalendarServerOf is whose server to look for: an address of mail, or a domain. */
export type CalendarServerOf = {
  of: string;
};

export type FoundCalendarServer = {
  address: string;
  /** contactsAddress is only there if the contacts are somewhere else. */
  contactsAddress?: string;
};

/** MailServerOf is an address of mail, or a domain. */
export type MailServerOf = {
  of: string;
};

/** MailServer is where to log in. */
export type MailServer = {
  host: string;
  port: number;
  security: Security;
};

/** FoundMailServer is what a name server says about the mail of a domain. */
export type FoundMailServer = {
  /**
   * exchangers are the hosts that receive its mail. They tell who runs it, such as Google for
   * the domain of a company. The browser knows whose they are, see web/src/presets.ts.
   */
  exchangers: string[];
  /** imap and SMTP are missing if the domain does not name them (RFC 6186, RFC 8314). */
  imap?: MailServer;
  smtp?: MailServer;
};

/** AccountState is what a worker is doing. */
export type AccountState =
  | "syncing" // connecting, or loading older messages
  | "idle" // up to date, waiting for changes
  | "retrying" // failed, will try again
  | "stopped" // failed, waits for the user to edit the account
  | "paused"; // switched off by the user

/** AccountStatus is shown to the user. */
export type AccountStatus = {
  accountId: number;
  state: AccountState;
  /** RFC 3339, empty if never */
  lastSuccess: string;
  /** lastError is missing while everything works. */
  lastError?: ServerText;
};

/** ArchiveFolder is where archived messages go. Without a mailbox, a new one is created. */
export type ArchiveFolder = {
  mailboxId?: number;
};

/** Provider is everything that is special about a mail provider. */
export type Provider = {
  id: string;
  name: string;
};

/** SignInRequest is for a new account, or for one that signs in again. */
export type SignInRequest = PictureChange & {
  email?: string;
  name?: string;
  color?: string;
  icon?: AccountIcon;
  /** only for a new one */
  readOnly?: boolean;
  accountId?: number;
};

/** SignInCode is what the user has to enter, and where. */
export type SignInCode = {
  code: string;
  page: string;
  expires: string;
};

/** SignInResponse has one of them. */
export type SignInResponse = {
  /** where the browser has to go */
  url?: string;
  /** or what the user has to enter, see signInByCode */
  code?: SignInCode;
};

/** SignInResult is how a sign-in ended. */
export type SignInResult = {
  accountId?: number;
  /** why it failed */
  error?: ServerText;
  /** waiting means that the user has not entered the code yet, so there is no result. */
  waiting?: boolean;
};

/** Role is what a folder is for. */
export type Role =
  | "" // any other
  | "inbox"
  | "sent"
  | "drafts"
  | "trash"
  | "junk"
  | "archive"
  | "later"; // for messages that were put away, see package later

/** Mailbox is a folder as shown in the sidebar. */
export type Mailbox = {
  id: number;
  accountId: number;
  /** with all parent folders */
  name: string;
  /** separates parent folders in Name */
  delimiter: string;
  role: Role;
  unread: number;
  /** shared means that it belongs to someone else. ReceivedShare says to whom. */
  shared?: boolean;
  /** onlyRead is only set for shared ones. The user's own accounts say it themselves. */
  onlyRead?: boolean;
};

/**
 * View is a list of messages across all accounts: those in the folders with a role, or the
 * starred ones of all folders.
 */
export type View =
  | "inbox"
  | "starred" // not those in the trash and junk
  | "sent"
  | "drafts"
  | "archive"
  | "junk"
  | "trash";

/** ViewSummary is a view as shown in the menu. */
export type ViewSummary = {
  view: View;
  unread: number;
  /** accounts are those that have something to show there. */
  accounts: ViewAccount[];
  /** shared are the inboxes of others that the user wants among their own. */
  shared?: ViewFolder[];
};

/** ViewAccount is the part that an account has in a view. */
export type ViewAccount = {
  accountId: number;
  unread: number;
};

/** ViewFolder is one folder in a view. */
export type ViewFolder = {
  mailboxId: number;
  unread: number;
};

/**
 * CollectionOwner says whose a collection is that is shared with the user, and by which
 * share.
 */
export type CollectionOwner = {
  name: string;
  shareId: number;
  /** stopped means that they have to connect it again. Until then, nothing new arrives. */
  stopped?: boolean;
};

/** Message is one line in a message list. */
export type Message = {
  id: number;
  mailboxId: number;
  accountId: number;
  subject: string;
  fromName: string;
  fromAddr: string;
  receivedAt: string;
  /**
   * returnedAt is set after the message was put away. Then it stands in the lists where that
   * puts it.
   */
  returnedAt?: string;
  /** seen means that the server or this user says so, see MarkHere. */
  seen: boolean;
  /**
   * seenOnServer is what the server says. In a read-only account, only the others can be
   * marked as unread.
   */
  seenOnServer?: boolean;
  flagged: boolean;
  /** keywords are what tags are on the server. There can be some that the user has no tag for. */
  keywords?: string[];
  hasAttachments: boolean;
  /** snippet is the start of the text. The sync fills it in later than the rest. */
  snippet: string;
  /** conversation is missing in lists of single messages. */
  conversation?: Conversation;
};

/**
 * MessagePage is a part of a message list, newest first. nextCursor is empty on the last
 * page.
 */
export type MessagePage = {
  messages: Message[];
  nextCursor: string;
  /** places is only there if Part.Places asks for it. */
  places?: MessagePlaces;
};

/**
 * MessagePlaces says how long a list is, and how to begin in the middle of it. So the
 * browser can draw a list at its full length and load only what is on the screen.
 */
export type MessagePlaces = {
  total: number;
  /** so many rows are between two marks */
  every: number;
  marks: MessageMark[];
};

/**
 * MessageMark is a place in a list. A page with its cursor begins right below it, also after
 * other messages have come or gone.
 */
export type MessageMark = {
  before: string;
  /** the time of the message there */
  at: string;
};

/** Conversation is what a list shows of a conversation. */
export type Conversation = {
  id: number;
  /** count has all messages, also those in other folders. Copies count once. */
  count: number;
  /** oldest first */
  people: ConversationPerson[];
  /**
   * members are the messages in the folder of the list, which actions concern, newest first.
   * A search has none.
   */
  members: ConversationMember[];
};

/** ConversationPerson has written something in a conversation. */
export type ConversationPerson = {
  /** or the address */
  name: string;
  me: boolean;
};

/** ConversationMember is a message of a conversation. */
export type ConversationMember = {
  id: number;
  seen: boolean;
  /** see Message */
  seenOnServer?: boolean;
  flagged: boolean;
  /** see Message */
  keywords?: string[];
};

/** ConversationMessage is a message below others. */
export type ConversationMessage = Message & {
  /** the user has written it */
  me: boolean;
};

/**
 * SearchRequest is a search in the cache. Searching texts only needs the query, the folder
 * and the time zone.
 */
export type SearchRequest = {
  query: string;
  /** mailboxId 0 searches everywhere except in the trash and junk. */
  mailboxId?: number;
  /** view searches what a view across accounts shows instead, and accountId one account in it. */
  view?: View;
  accountId?: number;
  /** like Europe/Berlin */
  timeZone: string;
  before: string;
  /** where another page begins that is there already */
  until?: string;
  limit: number;
  /** up to 2000 that are in the results even if they do not match */
  keep: number[];
};

/** SearchElsewhereRequest is a search for contacts or events. */
export type SearchElsewhereRequest = {
  query: string;
  /** like Europe/Berlin */
  timeZone: string;
};

/** FoundContacts are the contacts that a search has found, the best first. */
export type FoundContacts = {
  contacts: Contact[];
  /** there are too many to return all */
  more: boolean;
  /** skipped means that the query has filters that only make sense for messages. */
  skipped: boolean;
};

/** FoundEvents are the events that a search has found: from today on, and then what is over. */
export type FoundEvents = {
  events: CalendarEvent[];
  /** there are too many to return all */
  more: boolean;
  /** see foundContacts */
  skipped: boolean;
};

export type TextSearchStopped =
  | "replaced" // by a newer search
  | "limit"; // too many results

/**
 * TextSearchLine is a line in the answer of searchTexts. Only the fields that say something
 * are sent, and lines without any only keep the connection open.
 */
export type TextSearchLine = {
  /** first line: where it searches */
  accounts?: number[];
  accountId?: number;
  /** found, to be passed to search as keep */
  ids?: number[];
  /** the account is finished */
  done?: boolean;
  error?: ServerText;
  /** incomplete means that the server found messages that are not loaded yet. */
  incomplete?: boolean;
  /** last line, if the search ended early */
  stopped?: TextSearchStopped;
};

/** Address is a name and an email address. */
export type Address = {
  name: string;
  addr: string;
};

export type Attachment = {
  id: string;
  name: string;
  /** as claimed by the sender */
  type: string;
  /** bytes */
  size: number;
};

/** SenderCheck says whether a message really comes from its sender. */
export type SenderCheck =
  | "real"
  | "noServer" // the user has not confirmed a server
  | "noResult" // the server has said nothing about it
  | "failed"
  | "unclear"; // no address, or more than one

/** MessageOrigin is what is known about where a message comes from. */
export type MessageOrigin = {
  returnPath: string;
  /**
   * server is the user's own mail server, whose results these are. Without it, they are empty:
   * anyone can write them into a message.
   */
  server: string;
  spf: string;
  dkim: string;
  dmarc: string;
};

/** MessageDetail is an opened message. */
export type MessageDetail = {
  id: number;
  mailboxId: number;
  /** ref is its Message-ID, which stays the same wherever it is moved. It can be empty. */
  ref: string;
  accountId: number;
  subject: string;
  from: Address[];
  to: Address[];
  cc: Address[];
  /** RFC 3339 */
  date: string;
  text: string;
  /** earlierText are earlier messages that were below the text. */
  earlierText: string;
  /**
   * html is sanitized, and empty if there is none. Images have the address "part:ID",
   * "remote:N" or "missing:image", to be replaced with what the endpoints for parts and images
   * return. Only show it in a sandboxed frame. Earlier messages begin with "<details><summary
   * data-earlier></summary>".
   */
  html: string;
  /** how many there are */
  remoteImages: number;
  attachments: Attachment[];
  /** damaged, or cut off at a limit */
  incomplete: boolean;
  /**
   * draft means that it is in a folder for drafts, to go on with it. It is false if the
   * message cannot be replaced.
   */
  draft: boolean;
  /** invitation means that there is more to load, see invitationView. */
  invitation: boolean;
  /** senderCheck says whether the message is really from its sender. */
  senderCheck: SenderCheck;
  /**
   * senderListed means that images of this address are loaded without asking, if the check
   * says that it is real.
   */
  senderListed: boolean;
  origin: MessageOrigin;
  /** listId is of the mailing list or newsletter, for making a rule of it. */
  listId?: string;
  /** unsubscribe is missing if the message is no newsletter, or if there is no way to end it. */
  unsubscribe?: Newsletter;
  /** protection is missing if the message is neither encrypted nor signed. */
  protection?: Protection;
  /**
   * senderKey is missing unless the message has a key of its sender that the user does not
   * have yet.
   */
  senderKey?: KeyOffer;
};

/** AuthServer is how the mail server of an account signs its checks of senders. */
export type AuthServer = {
  /**
   * server is the name, see mime.AuthResults. It is empty if there is none, or if it is not
   * clear.
   */
  server: string;
  /** that were looked at */
  messages: number;
  /** with this name on top */
  named: number;
};

/** ConfirmedServer is a name that the user trusts, or empty to end that. */
export type ConfirmedServer = {
  server: string;
};

/** ImageSender is an address. It is never part of a path, which may be logged. */
export type ImageSender = {
  address: string;
};

/** Action is something to do with messages. */
export type Action =
  | "seen"
  | "unseen"
  | "flag"
  | "unflag"
  | "tag" // with Keyword
  | "untag"
  | "move"
  | "archive"
  | "junk"
  | "notJunk" // from the junk folder to the inbox
  | "trash"
  | "delete"; // for good, only in the trash

/** UnsubscribeWay is how a newsletter was ended. */
export type UnsubscribeWay =
  | "oneClick"
  | "mail"
  | "page";

/** Unsubscribed says when and how a user has ended a newsletter. */
export type Unsubscribed = {
  way: UnsubscribeWay;
  /** RFC 3339 */
  at: string;
};

export type OneClickObstacle =
  | "notReal"
  | "notSigned";

/** Newsletter says how one can be ended. The user reads that before anything happens. */
export type Newsletter = {
  /** oneClick means that Scrinium can tell the server Host, without a page. */
  oneClick: boolean;
  /** obstacle says why there is no one click, although the message offers it. */
  obstacle?: OneClickObstacle;
  /**
   * host is the server of the page and of one click. ASCII is the same if it has letters that
   * can look like others.
   */
  host: string;
  ascii?: string;
  /** page is for a person, in a tab of its own. */
  page: string;
  /** mail is the address for a message. */
  mail: string;
  /** done is what the user has done about it before. */
  done?: Unsubscribed;
};

export type UnsubscribeRequest = {
  way: UnsubscribeWay;
};

export type UnsubscribeAnswer = {
  /** draftId is the message to send, if that is the way. */
  draftId?: number;
};

/** FolderPlace is the name of a folder, and what it is inside of. */
export type FolderPlace = {
  name: string;
  /**
   * parentId is another folder of the account, or 0 for the top. Without it, a folder stays
   * where it is.
   */
  parentId?: number;
};

export type CreatedFolder = {
  id: number;
  /** role is what the folder is for, if its name says so. */
  role: Role;
};

/** FolderContents is what the user has to know before a folder is deleted or emptied. */
export type FolderContents = {
  /** messages are those in the folder and in the folders inside. */
  messages: number;
  /** inside are the names of the folders inside. */
  inside: string[];
  /** sharedWith are the names of those who lose the folder, or one inside. */
  sharedWith: string[];
  /** keepsMessages means that the server has them elsewhere, too, as Gmail does. */
  keepsMessages: boolean;
  /** uidValidity and uidNext go back with the request to empty it. */
  uidValidity: number;
  uidNext: number;
};

/** RenamedFolder says what did not follow. */
export type RenamedFolder = {
  warning?: ServerText;
};

/** RulesPage is what the user sees of an account. */
export type RulesPage = RulesContent & {
  /** problem says why there is nothing: the server has no rules, or cannot be reached. */
  problem?: ServerText;
  /** version goes back with a change. It is empty if there is no script of Scrinium yet. */
  version: string;
  features: RuleFeatures;
  /** active means that the rules count. Another program can have chosen another script. */
  active: boolean;
  /** other is the script of another program that counts at the moment. */
  other?: string;
  /**
   * byHand is the script of Scrinium if someone has changed it elsewhere. The rules are those
   * from before.
   */
  byHand?: string;
  /** missing are folders that rules use and that do not exist. */
  missing: string[];
};

/** RulesChange is what the user wants to have. */
export type RulesChange = RulesContent & {
  version: string;
  /** replaceByHand agrees to lose what was changed elsewhere. */
  replaceByHand?: boolean;
  /**
   * replaceOther agrees that the script of another program does not count any more. It stays
   * on the server.
   */
  replaceOther?: boolean;
};

/** RulesContent is everything that a user can set. */
export type RulesContent = {
  /** rules are carried out from the first to the last. */
  rules: Rule[];
  reply: HolidayReply;
  /**
   * include is the script of another program that goes on after the rules. It is empty without
   * one.
   */
  include: string;
};

/** Rule is what to do with a message, and when. */
export type Rule = {
  off: boolean;
  /** any means that one of the conditions is enough. Otherwise, all have to be true. */
  any: boolean;
  if: RuleCondition[];
  then: RuleActions;
};

/** RuleCondition is one of a rule. */
export type RuleCondition = {
  field: RuleField;
  /** match and Text are for the fields that have a text. */
  match?: RuleMatch;
  text?: string;
  /** size is in kilobytes, for larger. */
  size?: number;
};

/** RuleField is what a condition looks at. */
export type RuleField =
  | "sender"
  | "recipient"
  | "subject"
  | "list" // the List-Id of a mailing list or newsletter
  | "larger"
  | "attachment";

/** RuleMatch is how a condition compares texts. Upper and lower case are the same. */
export type RuleMatch =
  | "contains"
  | "is"
  | "begins";

/** RuleActions is what happens to a message. */
export type RuleActions = {
  /**
   * folder is where it goes, by the name that the server uses. If the folder is gone, nothing
   * of the rule happens.
   */
  folder?: string;
  /** trash moves it to the trash instead. */
  trash: boolean;
  read: boolean;
  star: boolean;
  /** tag is the keyword of a tag, or empty. */
  tag?: string;
  /** stop means that the rules after this one do not count for it. */
  stop: boolean;
};

/**
 * RuleFeatures are what a server can do. Nothing else goes into a script, because it would
 * refuse that.
 */
export type RuleFeatures = {
  move: boolean;
  flags: boolean;
  attachments: boolean;
  reply: boolean;
  /** period means that a reply can begin and end by itself. */
  period: boolean;
  /** include means that the script of another program can go on after ours. */
  include: boolean;
};

/** HolidayReply is what everyone gets who writes while the user is away. */
export type HolidayReply = {
  on: boolean;
  /** from and Until are moments (RFC 3339). Without one, it is open at that end. */
  from?: string;
  until?: string;
  subject: string;
  text: string;
  /** days have to pass until the same sender gets it again. */
  days: number;
};

/** AutoReply is when everyone who writes gets a reply. An empty time is an open end. */
export type AutoReply = {
  from?: string;
  until?: string;
};

/**
 * FolderProgress says how many messages are left. The browser asks again until there are
 * none.
 */
export type FolderProgress = {
  left: number;
};

/**
 * FolderToEmpty says which messages the user has agreed to delete: those from before the
 * question.
 */
export type FolderToEmpty = {
  uidValidity: number;
  uidNext: number;
  /** allowExpunge confirms the code othersDeleted. */
  allowExpunge?: boolean;
};

/**
 * FolderLimit says which messages of a folder are meant: those from before the user asked.
 * The first request goes without it, and the next ones say what the answer said.
 */
export type FolderLimit = {
  uidValidity: number;
  uidNext: number;
};

/**
 * FolderMarked is a part of the messages that were marked as read. The browser asks again
 * until none is left.
 */
export type FolderMarked = {
  uidValidity: number;
  uidNext: number;
  /** uids are those that were unread. They go back to take it back. */
  uids: number[];
  left: number;
};

/** FolderUnmark takes back one part. */
export type FolderUnmark = {
  uidValidity: number;
  uids: number[];
};

/** ActionRequest changes up to 1000 messages. */
export type ActionRequest = {
  ids: number[];
  action: Action;
  /** only for move */
  mailboxId?: number;
  /** only for tag and untag */
  tagId?: number;
  /** allowExpunge confirms the code othersDeleted. */
  allowExpunge?: boolean;
};

export type ActionCode =
  | "noArchive" // the user has to pick a folder
  | "othersDeleted"; // allowing it deletes others, too

export type ActionResult = {
  id: number;
  ok: boolean;
  error?: ServerText;
  /** code names errors the user can do something about. */
  code?: ActionCode;
  /**
   * movedFrom is the folder to move the message to for undoing this. It is missing if nothing
   * was moved, or if that cannot be undone.
   */
  movedFrom?: number;
};

export type ActionResults = {
  results: ActionResult[];
};

export type DraftMode =
  | "new"
  | "reply"
  | "replyAll"
  | "forward"
  | "continue";

/** DraftRequest is how a message starts. */
export type DraftRequest = {
  mode: DraftMode;
  /**
   * accountId is for a new message, which comes from its default address. If the account is
   * read-only, that of another one is proposed.
   */
  accountId?: number;
  /**
   * senderId starts a new message from one of the user's addresses instead. One that was
   * removed meanwhile does not count.
   */
  senderId?: number;
  /** to answer, forward or go on with */
  messageId?: number;
  /** language is for the line above the quoted message, English by default. */
  language?: string;
};

/** RichText is a formatted text. */
export type RichText = RichBlock[];

/** RichBlock is a line or a paragraph. */
export type RichBlock = {
  kind: RichKind;
  /** quote is how deep it is quoted, 0 for what the user has written. */
  quote?: number;
  /** level is how deep the list is inside of others, only for items. */
  level?: number;
  spans: RichSpan[];
  /** image is only there for an image, which has no text. */
  image?: RichImage;
};

/** TagLook is what the user chooses for a tag. */
export type TagLook = {
  name: string;
  color: string;
};

/** NewTag is a tag to add. */
export type NewTag = TagLook & {
  /** keyword is for one that is on the messages already. Otherwise, it follows from the name. */
  keyword?: string;
};

/** Tag is a mark for messages. A message has it if it has the keyword. */
export type Tag = TagLook & {
  id: number;
  /** keyword stays the same when the name changes. */
  keyword: string;
};

/** TagSummary is a tag, and how many unread messages have it. */
export type TagSummary = Tag & {
  unread: number;
};

export type TagList = {
  tags: TagSummary[];
  /**
   * found are keywords of messages without a tag: other mail programs have set them. Those
   * that the user has deleted before are not among them, if they belong to every mail program.
   */
  found: string[];
};

/** TagOrder has the ids of tags, the first one first. */
export type TagOrder = {
  ids: number[];
};

/**
 * RemovedTag says how many messages still have the keyword, although it should be gone.
 * Then the tag is still there.
 */
export type RemovedTag = {
  left: number;
};

/** TemplateContent is what the user writes. */
export type TemplateContent = {
  name: string;
  subject: string;
  text: string;
  /**
   * rich is the formatted text, or null. Then the plain text is made from it. It has no
   * images.
   */
  rich: RichText | null;
};

/** Template is a text to insert into a message. */
export type Template = TemplateContent & {
  id: number;
};

/** NewTemplate is what the user has written in the settings, or in a message. */
export type NewTemplate = TemplateContent & {
  /** fromMessage leaves out the signature and what is quoted. */
  fromMessage?: boolean;
};

/** RichImage is a picture between two lines. */
export type RichImage = {
  /**
   * upload is a file of the same draft. Whoever stores or sends a text has to see to that,
   * see KeepImages.
   */
  upload: number;
  /** alt says what can be seen, for whoever cannot see it. It can be empty. */
  alt?: string;
  size: RichSize;
};

/** RichSize is how wide an image is shown. */
export type RichSize =
  | "small"
  | "medium"
  | "full"; // as wide as the text

/** RichKind is what a block is. */
export type RichKind =
  | "text"
  | "heading"
  | "code" // a line in a fixed font
  | "bullet" // an item of a list
  | "number" // an item of a numbered list
  | "image";

/**
 * RichSpan is text that looks the same everywhere. A line feed in it is a new line in the
 * same block.
 */
export type RichSpan = {
  text: string;
  bold?: boolean;
  italic?: boolean;
  strike?: boolean;
  code?: boolean;
  /** link is a web or mail address, or empty. */
  link?: string;
};

/** ConvertRequest has a text in one form, for getting it in the other. */
export type ConvertRequest = {
  /** text is plain, and HTML what the user pastes. One of them is given. */
  text: string | null;
  html: string | null;
  /** rich is what to make plain text of. */
  rich: RichText | null;
};

/** ConvertedText has the text in both forms. */
export type ConvertedText = {
  text: string;
  rich: RichText;
  /** plain means that nothing is lost in plain text. */
  plain: boolean;
};

/** Remind says when to remind the user of a message that nobody has answered. */
export type Remind = {
  /** afterSeconds counts from when the message is really sent. */
  afterSeconds?: number;
  /** at is a time instead (RFC 3339). */
  at?: string;
};

/** DraftContent is what the user edits. Addresses are kept as typed. */
export type DraftContent = {
  /** 0 if the account was deleted; otherwise that of the sender */
  accountId: number;
  /** 0 if the address was removed */
  senderId: number;
  to: string;
  cc: string;
  bcc: string;
  subject: string;
  text: string;
  /** rich is the formatted text, or null. Then the plain text is made from it. */
  rich: RichText | null;
  /** remind is missing if the user does not wait for an answer. */
  remind?: Remind;
  /**
   * encrypt and Sign are what happens to it when it is sent. The copy on the mail server is
   * encrypted, too.
   */
  encrypt: boolean;
  sign: boolean;
};

/** Upload is a file attached to a draft. */
export type Upload = {
  id: number;
  name: string;
  type: string;
  size: number;
};

/** LaterList is what a user has put off. */
export type LaterList = {
  /** away has what comes back first at the top, and at the end what has no time. */
  away: AwayMessage[];
  waiting: WaitingMessage[];
};

/** AwayMessage is a message that was put away. */
export type AwayMessage = Message & {
  /** dueAt is when it comes back (RFC 3339). It is missing if another program has put it there. */
  dueAt?: string;
  /** homeId is the folder that it comes back to. Without one, that is the inbox. */
  homeId?: number;
  /**
   * conversationId is the same for messages that belong together. They are put away together,
   * too.
   */
  conversationId: number;
};

/** WaitingMessage is a message that the user has sent and that nobody has answered yet. */
export type WaitingMessage = Message & {
  dueAt: string;
  /** reminded means that the user was told, and that it goes on until they end it. */
  reminded: boolean;
};

/**
 * LaterRequest puts up to 1000 messages away until a time (RFC 3339), or gives those that
 * are away another one.
 */
export type LaterRequest = {
  ids: number[];
  at: string;
};

/** AwaitRequest says when to remind the user if nobody has answered (RFC 3339). */
export type AwaitRequest = {
  at: string;
};

/** Draft is an unfinished message. */
export type Draft = DraftContent & {
  id: number;
  attachments: Upload[];
  /** images are for the text, also those that were removed from it. */
  images: Upload[];
  updatedAt: string;
  notice: DraftNotice;
  /** quotesSecret means that it quotes something that was encrypted. */
  quotesSecret: boolean;
};

/** DraftSummary is a draft in a list. */
export type DraftSummary = {
  id: number;
  accountId: number;
  to: string;
  subject: string;
  updatedAt: string;
  /**
   * messageId is the message in the Drafts folder of the mail server, if it was written by
   * another program. Then there is no ID.
   */
  messageId?: number;
  notice: DraftNotice;
  /** replaces is the draft that this one is a newer version of. */
  replaces?: number;
};

/** DraftNotice is something that the user has to know about a draft. */
export type DraftNotice =
  | ""
  | "changedElsewhere" // this is the version of another program
  | "changedTwice" // here and in another program, both are kept
  | "notOnServer" // someone has deleted or sent the copy
  | "copyRefused" // the server does not want the copy, or it cannot be encrypted any more
  | "copyUnknown"; // the server does not tell where the copy is

export type SendRequest = {
  draftId: number;
  /** at is when to send it (RFC 3339). Without it, that is now. */
  at?: string;
};

export type SendResponse = {
  outboxId: number;
  /** undoSeconds is how long the message waits in the outbox, to be taken back. */
  undoSeconds: number;
};

/** OutboxState of a message in the outbox, see migration 0005. */
export type OutboxState =
  | "queued"
  | "sending"
  | "unclear" // the connection broke while handing over, so it may have been sent
  | "failed"
  | "sent"; // only the copy in the Sent folder is missing

/** OutboxItem is a message in the outbox as shown to the user. */
export type OutboxItem = {
  id: number;
  accountId: number;
  /** all recipients, with blind copies */
  to: string;
  subject: string;
  state: OutboxState;
  /** of the last attempt */
  error?: ServerText;
  nextAttemptAt: string;
  createdAt: string;
  /**
   * editable is false for messages that Scrinium has written, such as the answer to an
   * invitation. They can only be sent or discarded.
   */
  editable: boolean;
  /** scheduledAt is the time that the user has chosen, or empty. */
  scheduledAt: string;
  /** senderId is the address of the draft, 0 if there is none. */
  senderId: number;
  /**
   * blocked is why a scheduled message will not go out as things are now, or any that waits in
   * a read-only account.
   */
  blocked?: ServerText;
};

/** EditResponse names the draft that a message became again. */
export type EditResponse = {
  draftId: number;
};

/** NewTime is when to send a message (RFC 3339). */
export type NewTime = {
  at: string;
};

/** ImportState says what is going on with an import. */
export type ImportState =
  | "ready" // read, waits for the user
  | "running" // storing
  | "stopped" // ended before it was complete, can go on
  | "done"
  | "undoing"
  | "undone";

/** ImportSourceKind says what a file has. */
export type ImportSourceKind =
  | "events"
  | "contacts"
  | "tasks";

/** ImportSource is what goes into one calendar or address book. */
export type ImportSource = {
  /** may be empty */
  name: string;
  color: string;
  kind: ImportSourceKind;
  entries: number;
  problems: number;
  /** tasks and the like, which are left out */
  others: number;
  /** columns of a table that Scrinium does not know, and leaves out. */
  columns: string[];
};

/** ImportProblem is what cannot be taken over from a file. */
export type ImportProblem = {
  /** empty if it has none */
  title: string;
  /** where it begins, from 1 */
  line: number;
  reason: ServerText;
};

/** Import is what the user sees of one. */
export type Import = {
  id: string;
  state: ImportState;
  sources: ImportSource[];
  /** problems are the first ones of all files, problemCount is how many there are. */
  problems: ImportProblem[];
  problemCount: number;
  /** to store, or to undo */
  total: number;
  finished: number;
  added: number;
  replaced: number;
  /** refused are the first entries that could not be stored. */
  refused: ImportProblem[];
  refusedCount: number;
  /** kept could not be undone, because they have changed since. */
  kept: number;
  /** error is why it ended early. It is missing if the user has stopped it. */
  error?: ServerText;
  canUndo: boolean;
};

/**
 * ImportTarget is where the entries of one source go: into a collection, into a new one with
 * a name, or nowhere.
 */
export type ImportTarget = {
  collectionId: number;
  newName: string;
  /** of the new one */
  accountId: number;
  /** #rrggbb, for a new calendar */
  color: string;
};

/** ImportPreview says what would happen to the entries of one source. */
export type ImportPreview = {
  new: number;
  /** there already, and the same */
  same: number;
  /** different are there already, but not the same. */
  different: number;
  /** elsewhere are in another calendar or address book of the same account. */
  elsewhere: number;
  /** twice are more than once in the files. */
  twice: number;
  /** examples are titles of those that differ. */
  examples: string[];
};

export type ImportPreviewRequest = {
  /** in the order of the sources */
  targets: ImportTarget[];
};

/** ImportStart is what to import. */
export type ImportStart = {
  /** in the order of the sources */
  targets: ImportTarget[];
  /** replace is for those that are different from what is there. */
  replace: boolean;
};

/** CurrentImport has nothing if the user has not chosen a file, or an hour ago. */
export type CurrentImport = {
  import: Import | null;
};

/** AddressBook is an address book on the server. */
export type AddressBook = {
  id: number;
  /** null for what others share */
  accountId: number | null;
  name: string;
  readOnly: boolean;
  /**
   * serverReadOnly means that the server allows nothing else. Without it, the user has chosen
   * that, for this address book or for its whole account, or has paused the account.
   */
  serverReadOnly: boolean;
  /** hidden address books are left out by the browser, not by the API. */
  hidden: boolean;
  contacts: number;
  /** unreadable counts contacts that Scrinium cannot read and does not show. */
  unreadable: number;
  /**
   * owner is only set for one that someone else shares. Hidden is then the choice for the
   * share, and readOnly is about what the user may do.
   */
  owner?: CollectionOwner;
};

/** addressBooks has the address books as they were loaded last. */
export type AddressBooks = {
  addressBooks: AddressBook[];
  /**
   * statuses are those of the accounts that have contacts, also while they have no address
   * books yet.
   */
  statuses: DAVAccountStatus[];
};

/** NewAddressBook is an address book to create. */
export type NewAddressBook = {
  accountId: number;
  name: string;
};

/** AddressBookChange leaves out what stays. */
export type AddressBookChange = {
  hidden: boolean | null;
  readOnly: boolean | null;
  name: string | null;
};

/** AddressBookRemoval repeats the name, because this cannot be undone. */
export type AddressBookRemoval = {
  name: string;
};

/** Suggestion is someone to write to. */
export type Suggestion = {
  name: string;
  addr: string;
};

/** Contact is what the list of all contacts shows, and what its filter looks at. */
export type Contact = {
  id: number;
  addressBookId: number;
  name: string;
  firstName: string;
  lastName: string;
  nickname: string;
  organization: string;
  /** the preferred one first */
  emails: string[];
  phones: string[];
  hasPhoto: boolean;
};

/** ContactMessage is a message from or to someone. */
export type ContactMessage = {
  id: number;
  mailboxId: number;
  accountId: number;
  subject: string;
  receivedAt: string;
  /** sent means that the user has written it. */
  sent: boolean;
};

/** ContactKind is one of the usual names. */
export type ContactKind =
  | "" // or a name of its own
  | "home"
  | "work"
  | "mobile"
  | "fax"
  | "pager"
  | "main"
  | "other";

/** ContactLabel says what an entry is for. */
export type ContactLabel = {
  kind: ContactKind;
  /** label is a name that the user has chosen instead of a kind. */
  label: string;
  preferred: boolean;
};

/** ContactEntry is an email address, a phone number or a website. */
export type ContactEntry = ContactLabel & {
  /**
   * id finds the entry again in the text it was read from. It stays the same until its line
   * changes.
   */
  id: string;
  value: string;
};

/** PostalAddress is a postal address. */
export type PostalAddress = ContactLabel & {
  /** see Entry */
  id: string;
  /** can have several lines */
  street: string;
  city: string;
  region: string;
  code: string;
  country: string;
};

/**
 * ContactFields is a contact. Every text is valid UTF-8 without control characters, and only
 * the note and the streets have more than one line.
 */
export type ContactFields = {
  /** name is what to show. It is only empty if there is nothing to take one from. */
  name: string;
  firstName: string;
  lastName: string;
  /** all other first names */
  middleName: string;
  /** such as Dr. */
  prefix: string;
  suffix: string;
  nickname: string;
  /** organization is the first part, Department everything behind it. */
  organization: string;
  department: string;
  title: string;
  /**
   * emails and the other lists begin with the preferred one. The others are in the order of
   * the text.
   */
  emails: ContactEntry[];
  phones: ContactEntry[];
  websites: ContactEntry[];
  addresses: PostalAddress[];
  /** birthday is a day like 1990-12-10, or --12-10 without a year. */
  birthday: string;
  note: string;
};

/** ContactDetails is everything about one contact that Scrinium understands. */
export type ContactDetails = ContactFields & {
  id: number;
  addressBookId: number;
  /** for changing it, may be empty */
  etag: string;
  hasPhoto: boolean;
};

/**
 * ContactLabelChange is what an entry is for from now on: one of the usual kinds, or if that
 * is empty, a name of its own.
 */
export type ContactLabelChange = {
  kind: ContactKind;
  label: string;
};

/** ContactEntryChange changes, adds or removes one entry. */
export type ContactEntryChange = ContactLabelChange & {
  /**
   * id is the one of the entry, empty for a new one. If it does not exist any more, a changed
   * entry is added.
   */
  id: string;
  remove: boolean;
  value: string;
};

/** PostalAddressChange is an EntryChange for a postal address. */
export type PostalAddressChange = ContactLabelChange & {
  id: string;
  remove: boolean;
  street: string;
  city: string;
  region: string;
  code: string;
  country: string;
};

/**
 * ContactFieldsChange is what the user wants to be different. Nil fields stay as they are,
 * and so do entries that are not in the lists.
 */
export type ContactFieldsChange = {
  firstName: string | null;
  lastName: string | null;
  middleName: string | null;
  prefix: string | null;
  suffix: string | null;
  nickname: string | null;
  organization: string | null;
  department: string | null;
  title: string | null;
  /** 1990-12-10, --12-10 without a year, or empty */
  birthday: string | null;
  note: string | null;
  emails: ContactEntryChange[];
  phones: ContactEntryChange[];
  websites: ContactEntryChange[];
  addresses: PostalAddressChange[];
  /**
   * photo is a JPEG, PNG or GIF in base64, or empty to remove the photo. Whoever calls this
   * has looked at it.
   */
  photo: string | null;
};

/** NewContact is a contact to create. */
export type NewContact = ContactFieldsChange & {
  addressBookId: number;
};

/** ContactChange is what the user changed in the form. */
export type ContactChange = ContactFieldsChange & {
  /** etag is the one of the contact when the form was opened. */
  etag: string;
  /** addressBookId moves the contact to another address book, 0 leaves it. */
  addressBookId: number;
};

/** ContactRemoval says which version of a contact to delete. */
export type ContactRemoval = {
  etag: string;
};

/** RemovedContact has the key that brings a contact back for a short time. */
export type RemovedContact = {
  undo: string;
};

/** SavedContact is a contact after a change. */
export type SavedContact = {
  contact: ContactDetails;
  /** warning is missing if everything worked. */
  warning?: ServerText;
};

/** ContactRefusal is the answer with status 409 if the user has to decide. */
export type ContactRefusal = {
  error: ServerText;
  reason: EventRefusalReason;
  /** current is what the contact looks like now, if it was changed. */
  current: ContactDetails | null;
};

/** ContactGroup is a list of contacts. */
export type ContactGroup = {
  /**
   * id is 0 for a group that is only a name in each of its contacts. There is one of each
   * name.
   */
  id: number;
  /** 0 like the id */
  addressBookId: number;
  name: string;
  /** members are contacts that the user sees. */
  members: number[];
  /** addresses are members that are no contacts. */
  addresses: string[];
  /** unknown counts members that are not there, or that others do not share. */
  unknown: number;
};

/** NewContactGroup is a group to create. */
export type NewContactGroup = {
  addressBookId: number;
  name: string;
  members: number[];
};

/**
 * ContactGroupChange is what should be different. Others may have changed the group
 * meanwhile: only this changes, so that nobody has to decide.
 */
export type ContactGroupChange = {
  /** empty leaves it */
  name?: string;
  add?: number[];
  remove?: number[];
  /** forgetUnknown removes the members that the account has no contact for. */
  forgetUnknown?: boolean;
};

/** CreatedContactGroup is a group that was just created. */
export type CreatedContactGroup = {
  id: number;
};

/** ContactCategory says whether a contact is in a group that is only a name. */
export type ContactCategory = {
  name: string;
  member: boolean;
};

/** SameInContacts is where two contacts are the same. */
export type SameInContacts =
  | "email"
  | "phone"
  | "name";

/** DuplicateContacts is two contacts that may be the same. */
export type DuplicateContacts = {
  contact: number;
  other: number;
  /** same is what they have in common. */
  same: SameInContacts[];
};

/** ContactPair is two contacts that are not the same. */
export type ContactPair = {
  contact: number;
  other: number;
};

/**
 * MergeTake says what of the contact that goes is better than what the one that stays has.
 * What only one of them has is always kept.
 */
export type MergeTake = {
  name: boolean;
  nickname: boolean;
  /** with the department */
  organization: boolean;
  title: boolean;
  birthday: boolean;
  photo: boolean;
};

/** ContactMerger is two contacts that should become one. */
export type ContactMerger = {
  /**
   * keep stays, in its address book. Remove goes into it. Both have the version that the user
   * saw.
   */
  keep: number;
  keepEtag: string;
  remove: number;
  removeEtag: string;
  take: MergeTake;
};

/** MergePreview is what one contact would be made of two. */
export type MergePreview = {
  contact: ContactDetails;
  /** dropped are lines that have no place in it. */
  dropped: string[];
};

/** MergedContact is one contact that was made of two. */
export type MergedContact = SavedContact & {
  /** undo is for UndoMerge. It is empty if the other one is still there. */
  undo?: string;
};

/** UndoneMerge says if something is not as before. */
export type UndoneMerge = {
  warning?: ServerText;
};

/** Calendar is a calendar on the server. */
export type Calendar = {
  id: number;
  /**
   * accountId is null for a calendar that is from an address, for birthdays, and for what
   * others share.
   */
  accountId: number | null;
  name: string;
  /** #rrggbb or #rrggbbaa, empty if the server has none */
  color: string;
  readOnly: boolean;
  /**
   * serverReadOnly means that the server allows nothing else. Without it, the user has chosen
   * that, for this calendar or for its whole account, or has paused the account.
   */
  serverReadOnly: boolean;
  /** hidden calendars are left out by the browser, not by the API. */
  hidden: boolean;
  /** unreadable counts events that Scrinium cannot read and does not show. */
  unreadable: number;
  /**
   * invitations is set for the calendar that the last answer to an invitation was stored in,
   * and where the next one goes. Making it read-only ends that.
   */
  invitations: boolean;
  /**
   * birthdays is set for the calendar that is made of the contacts. It has no name, and 0 as
   * its id.
   */
  birthdays?: boolean;
  /** subscription is set for a calendar that is loaded from an address. */
  subscription?: CalendarSubscription;
  /**
   * owner is only set for a calendar that someone else shares. Hidden is then the choice for
   * the share, and readOnly is about what the user may do.
   */
  owner?: CollectionOwner;
};

/** CalendarSubscription is where a calendar comes from, and whether that works. */
export type CalendarSubscription = {
  host: string;
  /** remind is whether its events remind. That is up to the user, and not to the file. */
  remind: boolean;
  /** RFC 3339, empty if never */
  lastSuccess: string;
  /** lastError is missing while everything works. */
  lastError?: ServerText;
};

/** CalendarAddress is what the user has entered. */
export type CalendarAddress = {
  address: string;
};

/** CalendarPreview is what is at an address. */
export type CalendarPreview = {
  /** from the file, or else the host */
  name: string;
  /** #rrggbb, or empty */
  color: string;
  host: string;
  events: number;
  /** leftOut counts events that are damaged. */
  leftOut: number;
};

/** NewSubscription is a calendar to subscribe to. */
export type NewSubscription = {
  address: string;
  name: string;
  /** #rrggbb */
  color: string;
};

/** SubscriptionChange leaves out what stays. */
export type SubscriptionChange = {
  name: string | null;
  /** #rrggbb */
  color: string | null;
  remind: boolean | null;
};

/** BirthdayReminder is when to remind of a birthday, always at nine o'clock. */
export type BirthdayReminder =
  | ""
  | "day"
  | "dayBefore";

/** BirthdaySettings is whether the user wants to see birthdays. */
export type BirthdaySettings = {
  shown: boolean;
  /** hidden is like that of other calendars. */
  hidden: boolean;
  remind: BirthdayReminder;
};

/** BirthdaysChange leaves out what stays. */
export type BirthdaysChange = {
  shown: boolean | null;
  hidden: boolean | null;
  remind: BirthdayReminder | null;
};

/** Birthday is what differs in an occurrence that is one. Its title is only the name. */
export type Birthday = {
  contactId: number;
  /** age is 0 if nobody knows it, and on the day of the birth. */
  age: number;
};

/** NewCalendar is a calendar to create. */
export type NewCalendar = {
  accountId: number;
  name: string;
  /** #rrggbb */
  color: string;
};

/** CalendarChange leaves out what stays. */
export type CalendarChange = {
  hidden: boolean | null;
  readOnly: boolean | null;
  name: string | null;
  /** #rrggbb */
  color: string | null;
};

/** CalendarRemoval repeats the name, because this cannot be undone. */
export type CalendarRemoval = {
  name: string;
};

/** DAVState is what the sync of an account is doing. */
export type DAVState =
  | "syncing" // the first time, or after a new login
  | "idle" // up to date
  | "retrying" // failed, will try again
  | "stopped" // failed, waits for a new login
  | "paused"; // the user does not want it for now

/** DAVStatus is shown to the user. */
export type DAVStatus = {
  state: DAVState;
  /** RFC 3339, empty if never */
  lastSuccess: string;
  /** lastError is missing while everything works. */
  lastError?: ServerText;
};

/** DAVAccountStatus is the state of one of several accounts. */
export type DAVAccountStatus = DAVStatus & {
  accountId: number;
};

/** Calendars has the calendars as they were loaded last. */
export type Calendars = {
  calendars: Calendar[];
  /** statuses are those of the accounts that have calendars, also while they have none yet. */
  statuses: DAVAccountStatus[];
  /** birthdays are the settings for that calendar, which is only in the list if it is shown. */
  birthdays: BirthdaySettings;
};

/** CalendarEvent is one time an event takes place, as lists show it. */
export type CalendarEvent = {
  eventId: number;
  calendarId: number;
  /** key names the occurrence of a series: its original start. */
  key: string;
  /**
   * start and end are RFC 3339 times in UTC, or days like 2026-01-31 if allDay is set. The end
   * is not included.
   */
  start: string;
  end: string;
  allDay: boolean;
  title: string;
  location: string;
  repeats: boolean;
  cancelled: boolean;
  /** declined means that the user does not come. */
  declined: boolean;
  /** incomplete means that Scrinium does not calculate the other occurrences. */
  incomplete: boolean;
  /** busy is a private event of someone else. Only its time is there, and it cannot be opened. */
  busy?: boolean;
  /**
   * fixed means that the user cannot move it, although they may write in the calendar:
   * someone else has organized it, or it is shared and has participants. Only lists say so.
   */
  fixed?: boolean;
  /**
   * birthday is set for those that are made of the contacts. They cannot be opened, but the
   * contact can.
   */
  birthday?: Birthday;
};

/** CalendarPeriod is the answer to what takes place in a period. */
export type CalendarPeriod = {
  /** by start */
  events: CalendarEvent[];
  /** truncated means that there are too many events to return all. */
  truncated: boolean;
};

/** Attendee is the organizer or a participant. */
export type Attendee = {
  name: string;
  /** email address, or empty */
  addr: string;
  /** status is the answer: accepted, declined, tentative or needs-action. */
  status: string;
  /** optional participants need not come. */
  optional: boolean;
  /** comment is what they have said with their answer. */
  comment: string;
  /** told says whether they know the event as it is. */
  told: Told;
};

/** Reminder is either relative to the start or at a fixed time. */
export type Reminder = {
  /** secondsBefore the start; negative after it. */
  secondsBefore: number;
  /** RFC 3339 */
  at?: string;
};

/**
 * EventText is what an event says about itself. All texts are plain text, and come from
 * whoever sent the event.
 */
export type EventText = {
  description: string;
  /** url is empty unless it is a web address. */
  url: string;
  /**
   * timeZone is the zone of the event: an IANA name, or empty for whole days, for local times
   * and for zones without a name.
   */
  timeZone: string;
  /** recurrence is the RRULE of the series, or empty. */
  recurrence: string;
  /** null without one */
  organizer: Attendee | null;
  attendees: Attendee[];
  reminders: Reminder[];
  /** times are the ones of this occurrence, as the event states them. */
  times: EventTimes;
};

/** EventTimes say when an event takes place, in its own time zone. */
export type EventTimes = {
  allDay: boolean;
  /**
   * start and end look like 2026-01-31T10:00, or like 2026-01-31 for whole days. The end is
   * not included.
   */
  start: string;
  end: string;
  /** timeZone is an IANA name, empty for times that count wherever one is, or OwnZone. */
  timeZone: string;
};

/** CalendarEventDetails is everything about one occurrence. */
export type CalendarEventDetails = CalendarEvent & EventText & {
  /** etag names the version, see EventChange. */
  etag: string;
  /** mine is the answer of the user, or null if there is nobody to answer to. */
  mine: MyAnswer | null;
  /** senderId is the address of the user as the organizer, 0 if they are not. */
  senderId: number;
  /** canFollow means that "this and all following" can be changed. */
  canFollow: boolean;
  /** unsent counts participants who do not know the event as it is. */
  unsent: number;
};

/** RepeatUnit is how often an event repeats. */
export type RepeatUnit =
  | ""
  | "day"
  | "week"
  | "month"
  | "year";

/** MonthlyRepeat is the way an event repeats every month. */
export type MonthlyRepeat =
  | "date" // on the 27th
  | "weekday" // on the fourth Friday
  | "lastWeekday"; // on the last Friday

/** EventRepeat is a repetition that the form can show. */
export type EventRepeat = {
  unit: RepeatUnit;
  /** 2 means every second one */
  interval: number;
  /** weekdays are for weeks, from Monday (0) to Sunday (6). */
  weekdays: number[];
  /** monthly says what stays the same from month to month. */
  monthly: MonthlyRepeat;
  /** 0 if it does not end after a number of times */
  count: number;
  /** the last day like 2026-01-31, or empty */
  until: string;
};

/** EventReminder sets the only reminder, or removes it. */
export type EventReminder = {
  /** null for no reminder */
  secondsBefore: number | null;
};

/** EventFields is what the user wants to be different. Nil fields stay as they are. */
export type EventFields = {
  title: string | null;
  location: string | null;
  description: string | null;
  times: EventTimes | null;
  repeat: EventRepeat | null;
  reminder: EventReminder | null;
  /** attendees are all participants but the organizer. They belong to the whole series. */
  attendees: Participant[] | null;
};

/** NewEvent is an event to create. */
export type NewEvent = EventFields & {
  calendarId: number;
  /** senderId is the address to invite participants from. */
  senderId: number;
  notify: Notify;
};

/** EventChange is what the user changed in the form. */
export type EventChange = EventFields & {
  /** etag is the one of the event when the form was opened. */
  etag: string;
  key: string;
  /** only changes the occurrence with this key, not the whole series. */
  only: boolean;
  /** following changes this occurrence and all after it. */
  following: boolean;
  /** calendarId moves the event to another calendar, 0 leaves it. */
  calendarId: number;
  /**
   * dropMisfits allows to remove occurrences that were changed on their own and do not fit
   * into the changed series.
   */
  dropMisfits: boolean;
  /**
   * senderId is the address to invite from. It cannot change any more once someone was
   * invited.
   */
  senderId: number;
  notify: Notify;
};

/** EventRemoval says which event or occurrence to delete, see EventChange. */
export type EventRemoval = {
  etag: string;
  key: string;
  only: boolean;
  /** following deletes this occurrence and all after it. */
  following: boolean;
  notify: Notify;
};

export type RemovedEvent = {
  /** undo brings the event back for a short time. It is empty if that is not possible. */
  undo: string;
  /** warning is there if participants could not be told. */
  warning?: ServerText;
};

/** SavedEvent is an event after a change. */
export type SavedEvent = {
  event: CalendarEventDetails;
  /** warning is missing if everything worked. */
  warning?: ServerText;
};

/** MyAnswer is what the user has answered to someone else's invitation. */
export type MyAnswer = {
  /** address is the one that was invited. */
  address: string;
  /**
   * senderId is where the answer comes from. It is 0 if nothing can be sent from that address,
   * because its account is read-only. The user then has to choose.
   */
  senderId: number;
  /** see ics.Person */
  status: string;
};

/** Notify says what to do if participants should hear of a change. */
export type Notify =
  | "" // changes nothing, see NotifyRequired
  | "send"
  | "silent";

/** NoticeKind is what a participant is told. */
export type NoticeKind =
  | "invite"
  | "update"
  | "cancel";

/** Notice is a message that a participant should get. */
export type Notice = {
  name: string;
  addr: string;
  kind: NoticeKind;
};

/** Participant is someone to invite, as the form has them. */
export type Participant = {
  name: string;
  addr: string;
  optional: boolean;
};

/** Told is what a participant knows about an event of the user. */
export type Told =
  | "" // another program has invited them
  | "current" // the event as it is
  | "old" // an earlier version
  | "nothing"; // they were not invited yet

/** Answerer is who has answered an invitation of the user. */
export type Answerer = Attendee & {
  /**
   * participant is the address of the participant that the answer counts for. It is empty if
   * nobody with this address was invited.
   */
  participant: string;
};

/** EventInvite asks to tell the participants about an event as it is. */
export type EventInvite = {
  etag: string;
  /** all also includes who knows it already. */
  all: boolean;
};

/** InvitationKind is what a message wants. */
export type InvitationKind =
  | "request" // an invitation or a change
  | "cancel"
  | "reply"
  | "counter" // a participant proposes another time
  | "other"; // nothing that Scrinium can do something with

/** InvitationState says what the user can do. */
export type InvitationState =
  | "new" // answer
  | "same" // answer again
  | "newer" // answer or store, or for a cancellation remove
  | "outdated" // the calendar has a newer version
  | "over"
  | "own" // the user is the organizer
  | "gone" // cancelled, and not in the calendar
  | "others" // cancelled for others only
  | "nothing" // only to look at
  | "shared"; // the same, in the mail of someone else

/** InvitationDoubt is a reason not to believe a message. */
export type InvitationDoubt =
  | ""
  | "sender"
  | "organizer";

/** ChangedField is something that a message changes. */
export type ChangedField =
  | "time"
  | "repeat"
  | "title"
  | "location"
  | "description";

/** Invitation is a message about an event, compared with the calendar. */
export type Invitation = {
  kind: InvitationKind;
  state: InvitationState;
  /** event is as in the message. It is null if that cannot be read. */
  event: CalendarEventDetails | null;
  /** noTime means that neither the message nor the calendar says when it is. */
  noTime: boolean;
  /** count is how many occurrences of a series the message is about, or 0 for all of it. */
  count: number;
  /** stored is the event in the calendar, or null. */
  stored: CalendarEventDetails | null;
  changes: ChangedField[];
  /** rescheduled means that an earlier answer does not count any more. */
  rescheduled: boolean;
  /** dropped counts occurrences that were changed on their own and are lost. */
  dropped: number;
  doubt: InvitationDoubt;
  /** who has sent the message */
  from: string;
  /** mine is null if the user was not invited. They can still answer. */
  mine: MyAnswer | null;
  /** canAnswer is false if the organizer has no usable address. */
  canAnswer: boolean;
  /** proposed if Mine has none */
  senderId: number;
  /** in an answer */
  comment: string;
  /** calendarId is the one proposed for a new event, 0 if there is none. */
  calendarId: number;
  /** readOnly means that the event is in a calendar that cannot be changed. */
  readOnly: boolean;
  /** meanwhile is what else takes place at that time. */
  meanwhile: CalendarEvent[];
  /** version names the state that the user sees, for the answer. */
  version: string;
  /** answerer is who has answered, for an answer to an invitation of the user. */
  answerer: Answerer | null;
};

/** InvitationDecision is what the user does with an invitation. */
export type InvitationDecision =
  | "accepted"
  | "tentative"
  | "declined"
  | "update" // without an answer
  | "remove"
  | "enter"; // that of a participant

/** InvitationChoice is what to do with an invitation. */
export type InvitationChoice = {
  decision: InvitationDecision;
  /** see Invitation */
  version: string;
  /** calendarId is for an event that is not in a calendar yet. */
  calendarId: number;
  /** keep stores the event also if the user declines. */
  keep: boolean;
  /** for the organizer */
  comment: string;
  /**
   * senderId is only used if the user was not invited, or if nothing can be sent from the
   * address that was, see MyAnswer.
   */
  senderId: number;
  /** despite confirms that the user has seen a doubt about the organizer. */
  despite: boolean;
  /**
   * participant is who an answer counts for, see Answerer. Without one, who has answered is
   * added to the event.
   */
  participant: string;
};

/** InvitationAnswer is a decision, and the language of the mail. */
export type InvitationAnswer = InvitationChoice & {
  /** English by default */
  language?: string;
};

/** EventChoice changes an earlier answer from the event in the calendar. */
export type EventChoice = {
  decision: InvitationDecision;
  etag: string;
  key: string;
  /** this one of a series */
  only: boolean;
  keep: boolean;
  comment: string;
  /**
   * senderId is only used if nothing can be sent from the address that was invited, see
   * MyAnswer.
   */
  senderId: number;
};

/** EventAnswer is the same from the event in the calendar. */
export type EventAnswer = EventChoice & {
  language?: string;
};

/** AnsweredInvitation says what has happened. */
export type AnsweredInvitation = {
  /** undo brings a removed event back for a short time. */
  undo: string;
  /** warning is there if the calendar was changed, but no answer can be sent. */
  warning?: ServerText;
};

export type EventRefusalReason =
  | "changed" // somewhere else
  | "deleted" // somewhere else
  | "misfits" // see EventChange.DropMisfits
  | "notify"; // see EventChange.Notify

/** EventRefusal is the answer with status 409 if the user has to decide. */
export type EventRefusal = {
  error: ServerText;
  reason: EventRefusalReason;
  /** current is what the event looks like now, if it was changed. */
  current: CalendarEventDetails | null;
  /** notices are the messages that participants would get. */
  notices?: Notice[];
  /**
   * onlySilent means that nothing can be sent to them, because the account of the organizer's
   * address is read-only.
   */
  onlySilent?: boolean;
};

/** MessagePlace is where a message is now. */
export type MessagePlace = {
  id: number;
  mailboxId: number;
};

/** TaskList is a calendar that can hold tasks. Most hold nothing else. */
export type TaskList = {
  id: number;
  /** null for what others share */
  accountId: number | null;
  name: string;
  /** like that of a calendar */
  color: string;
  /** open is how many tasks there are to do. */
  open: number;
  readOnly: boolean;
  serverReadOnly: boolean;
  hidden: boolean;
  unreadable: number;
  /**
   * noRepeats means that the server does not store repeating tasks: it has refused one,
   * or left out the repetition.
   */
  noRepeats: boolean;
  /** owner is only set for a list that someone else shares, see Calendar. */
  owner?: CollectionOwner;
};

/** TaskLists has the lists as they were loaded last. */
export type TaskLists = {
  lists: TaskList[];
  /** statuses are those of the accounts that have calendars, because the lists are among them. */
  statuses: DAVAccountStatus[];
};

/** TaskPriority is what programs show. The numbers of iCalendar go from 1 to 9. */
export type TaskPriority =
  | ""
  | "high"
  | "medium"
  | "low";

/** Task is a task as lists show it. */
export type Task = {
  id: number;
  listId: number;
  /** parentId is the task in the same list that it belongs to, or 0. */
  parentId: number;
  /** etag names the version, see TaskChange. */
  etag: string;
  title: string;
  /**
   * due is an RFC 3339 time in UTC, or a day like 2026-01-31 if allDay is set. It is empty
   * without a due date.
   */
  due: string;
  allDay: boolean;
  priority: TaskPriority;
  /** repeats means that it moves to its next date when it is done. */
  repeats: boolean;
  done: boolean;
  /** doneAt is an RFC 3339 time, or empty if nobody knows. */
  doneAt?: string;
  /** hasNotes is whether there is more to read. */
  hasNotes: boolean;
  /** busy is a private task of someone else. Nothing else is there, and it cannot be opened. */
  busy?: boolean;
};

export type Tasks = {
  tasks: Task[];
};

/** TaskDue is when a task has to be done, in its own time zone. */
export type TaskDue = {
  /** at looks like 2026-01-31T10:00, or like 2026-01-31 for a day. It is empty without a date. */
  at: string;
  allDay: boolean;
  /** timeZone is like that of Times. */
  timeZone: string;
};

/** TaskText is what lists do not show. */
export type TaskText = {
  notes: string;
  /** url is empty unless it is a web address. */
  url: string;
  /** when is the due date as the task states it. */
  when: TaskDue;
  /** recurrence is the RRULE of the series, or empty. */
  recurrence: string;
  /** reminders count from the due date. */
  reminders: Reminder[];
};

/** TaskDetails is everything about a task. */
export type TaskDetails = Task & TaskText;

/** TaskFields is what the user wants to be different. Nil fields stay as they are. */
export type TaskFields = {
  title: string | null;
  notes: string | null;
  due: TaskDue | null;
  priority: TaskPriority | null;
  /** url is a web address, such as that of the message that the task is about. */
  url: string | null;
  /** repeat needs a due date. */
  repeat: EventRepeat | null;
  /** reminder counts from the due date. */
  reminder: EventReminder | null;
  /** done of a repeating task means the date that is due. The task then moves to its next one. */
  done: boolean | null;
};

/** NewTask is a task to create. */
export type NewTask = TaskFields & {
  listId: number;
  /** parentId is a task in the same list that it belongs to, or 0. */
  parentId?: number;
};

/** TaskChange is what the user changed. */
export type TaskChange = TaskFields & {
  /** etag is the one of the task when the user saw it. */
  etag: string;
  /** listId moves the task to another list, with those that belong to it. 0 leaves it. */
  listId?: number;
  /** parentId is a task in the same list that it belongs to, or 0 for none. Nil leaves it. */
  parentId: number | null;
};

/** SavedTask is a task after a change. */
export type SavedTask = {
  task: TaskDetails;
  /**
   * undo brings back what was there before, for a short time. It is empty if that is not
   * possible.
   */
  undo: string;
  /** warning is missing if everything worked. The server may not store all of a task. */
  warning?: ServerText;
};

export type TaskRemoval = {
  etag: string;
};

export type RemovedTask = {
  /** undo brings the task back for a short time. */
  undo: string;
};

/** FoundTasks are the tasks that a search has found: first those to do. */
export type FoundTasks = {
  tasks: Task[];
  /** there are too many to return all */
  more: boolean;
  /** see foundContacts */
  skipped: boolean;
};

/** TaskRefusal is the answer with status 409 if a task is no longer as the user saw it. */
export type TaskRefusal = {
  error: ServerText;
  reason: EventRefusalReason;
  /** current is what the task looks like now, if it was changed. */
  current: TaskDetails | null;
};

/** LiveEvent says what changed. */
export type LiveEvent =
  | "hello" // the first one, without data: whether anything was missed, see Hub.State
  | "mailbox.changed" // with MailboxChanged
  | "mailbox.previews" // the starts of texts in a list, with MailboxChanged
  | "accounts.changed" // settings, senders or the order, without data
  | "account.status" // with the Status of package mailsync
  | "outbox.changed" // without data
  | "rules.changed" // whether an account has rules or a holiday reply, without data
  | "later.changed" // what was put away, or waits for an answer, without data
  | "drafts.changed" // by another program or window, without data
  | "calendar.changed" // calendars or events, without data
  | "calendar.status" // the state of the sync, without data
  | "contacts.changed" // address books or contacts, without data
  | "contacts.status" // the state of the sync, without data
  | "import.changed" // the progress of an import, without data
  | "logins.changed" // logins, passkeys or devices for notifications, without data
  | "preferences.changed" // in another window, without data
  | "templates.changed" // without data
  | "tags.changed" // names, colours or the order, without data
  | "keys.changed" // for encrypted mail, or whether they are unlocked, without data
  | "shares.changed" // of the owner or the grantee, without data
  | "shares.logged" // someone has changed something of the user, without data
  | "session.ended"; // the last one: nobody is logged in here any more

/** ShareKind is what is shared. */
export type ShareKind =
  | "account" // with all folders, also later ones
  | "mailbox"
  | "calendar"
  | "addressbook";

/** SharePermission is what someone else may do. */
export type SharePermission =
  | "read"
  | "write";

/** ShareAction is what someone has done with things of someone else. */
export type ShareAction =
  | "create"
  | "change"
  | "delete"
  | "restore" // what was just deleted
  | "seen"
  | "unseen"
  | "flag"
  | "unflag"
  | "tag"
  | "untag"
  | "move"
  | "archive"
  | "junk"
  | "notJunk"
  | "trash";

/** OtherUser is another user of this Scrinium. */
export type OtherUser = {
  id: number;
  name: string;
};

/** Share is what its owner sees of one. */
export type Share = OtherUser & {
  permission: SharePermission;
  /** locked users keep their shares, but reach nothing. */
  locked: boolean;
};

/**
 * ShareLogEntry is one line of the log. It never says what a message, an event or a contact
 * is about.
 */
export type ShareLogEntry = {
  at: string;
  who: string;
  action: ShareAction;
  count: number;
  /** name is what the target was called at that time, or the folder in a whole account. */
  name: string;
};

/** Sharing is what the owner sees in the dialog. */
export type Sharing = {
  shares: Share[];
  /**
   * onlyRead means that the connection is only for reading. Shares to write are kept, but only
   * allow reading until that changes.
   */
  onlyRead: boolean;
  log: ShareLogEntry[];
};

export type ShareChange = {
  permission: SharePermission;
};

/**
 * EndedShare is a share of a folder that has ended without its owner: another program has
 * deleted the folder, or put another one in its place.
 */
export type EndedShare = {
  id: number;
  accountId: number;
  folder: string;
  with: string;
  since: string;
  at: string;
};

/** ReceivedShare is what someone sees of a share that they have got. */
export type ReceivedShare = ReceivedShareChoice & {
  id: number;
  kind: ShareKind;
  owner: string;
  name: string;
  /** account is where a folder is. */
  account?: string;
  /** permission is what is possible now: never more than the owner's connection allows. */
  permission: SharePermission;
  /**
   * accountId is the account that is shared, or that the folder is in. mailboxId is the
   * folder, if only that is shared.
   */
  accountId?: number;
  mailboxId?: number;
  /** collectionId is a calendar or an address book. */
  collectionId?: number;
  color: string;
  /** icon is that of a shared account, if its owner has chosen one. */
  icon?: AccountIcon;
  /** picture is the version of its picture, which goes before the icon. */
  picture?: string;
  /** hasInbox means that InInbox and Notify are about something. */
  hasInbox: boolean;
  state?: ReceivedShareState;
};

/**
 * ReceivedShareState is what keeps a shared account from being current. The reason is not
 * for others.
 */
export type ReceivedShareState =
  | ""
  | "paused" // by the owner
  | "stopped"; // the owner has to connect it again

/** ReceivedShareChoice is what the grantee can choose for a share. */
export type ReceivedShareChoice = {
  hidden: boolean;
  /** inInbox adds the inbox to all inboxes, and Notify tells about new mail in it. */
  inInbox: boolean;
  notify: boolean;
  /** remind is about the events of a calendar. */
  remind: boolean;
};

/**
 * MailboxChanged means messages, flags or unread counts of a mailbox changed, or that the
 * mailbox appeared or disappeared.
 */
export type MailboxChanged = {
  accountId: number;
  mailboxId: number;
};

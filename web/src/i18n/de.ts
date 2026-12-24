// Everything the interface says, in German. See en.ts.

import type { Rule } from "../calendar/words.ts";
import type { Texts } from "./en.ts";

const count = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;
const messages = (n: number) => (n === 1 ? "Nachricht" : `${n} Nachrichten`);
const list = (words: string[]) =>
  words.length < 2 ? words.join("") : `${words.slice(0, -1).join(", ")} und ${words.at(-1)}`;

export const de: Texts = {
  search: "Suchen",
  close: "Schließen",
  cancel: "Abbrechen",
  keep: "Behalten",
  edit: "Bearbeiten",
  delete: "Löschen",
  discard: "Verwerfen",
  reallyDiscard: "Wirklich verwerfen",
  move: "Verschieben",
  archive: "Archivieren",
  loading: "Wird geladen …",
  save: "Speichern",
  saving: "Wird gespeichert …",
  menu: "Menü",
  userName: "Benutzername",
  password: "Passwort",
  openSettings: "Einstellungen öffnen",
  noSubject: "(kein Betreff)",
  noServer: "Der Scrinium-Server ist nicht erreichbar.",
  badAnswer: (path, status) => `${path} hat mit ${status} geantwortet`,
  notSaved: (reason) => `Nicht gespeichert: ${reason}`,
  thatFailed: (reason) => `Das hat nicht geklappt: ${reason}`,
  removalFailed: (reason) => `Fehlgeschlagen: ${reason}`,
  passwordUnreadable: "Das gespeicherte Passwort lässt sich mit dem aktuellen Schlüssel nicht lesen.",

  login: {
    logIn: "Anmelden",
    loggingIn: "Wird angemeldet …",
    logOut: "Abmelden",
    logOutFailed: "Fehlgeschlagen, noch mal abmelden",
    wrong: "Benutzername oder Passwort ist falsch.",
    wait: (seconds) => `Zu viele Fehlversuche. Versuche es in ${count(seconds, "Sekunde", "Sekunden")} noch einmal.`,
    failed: (reason) => `Anmeldung fehlgeschlagen: ${reason}`,
  },

  // The search knows these names, too: see folderNames in internal/mail/cache/search.go.
  folders: {
    inbox: "Posteingang",
    drafts: "Entwürfe",
    sent: "Gesendet",
    archive: "Archiv",
    junk: "Spam",
    trash: "Papierkorb",
  },

  pages: {
    unified: "Alle Posteingänge",
    drafts: "Entwürfe",
    outbox: "Postausgang",
    calendar: "Kalender",
    contacts: "Kontakte",
    settings: "Einstellungen",
    newMessage: "Neue Nachricht",
    newMessageFailed: "Fehlgeschlagen, noch einmal",
    noAccounts: "Keine Konten verbunden",
    syncing: "wird abgeglichen …",
    paused: "pausiert",
    unread: (n) => `${n} ungelesen`,
    draftCount: (n) => count(n, "Entwurf", "Entwürfe"),
    waiting: (n) => count(n, "Nachricht wartet", "Nachrichten warten"),
    stuck: (n) => `${count(n, "Nachricht", "Nachrichten")}, hier musst du etwas entscheiden`,
  },

  list: {
    addAccount: "Füge ein Mailkonto hinzu, um hier deine Nachrichten zu sehen.",
    empty: "Keine Nachrichten.",
    emptyFolder: "Keine Nachrichten in diesem Ordner.",
    noFolder: "Ordner nicht gefunden",
    noFolderText: "Diesen Ordner gibt es nicht mehr. Vielleicht wurde er umbenannt oder gelöscht.",
    failed: (reason) => `Die Nachrichten lassen sich nicht laden: ${reason}`,
    olderFailed: "Ältere Nachrichten lassen sich nicht laden.",
    retry: "Noch einmal",
    messages: "Nachrichten",
    pickOne: "Wähle eine Nachricht aus oder öffne mit j die erste.",
    markUnread: "Als ungelesen markieren",
    markRead: "Als gelesen markieren",
    flag: "Markieren",
    unflag: "Markierung entfernen",
    select: (subject) => `Auswählen: ${subject}`,
    unread: "Ungelesen: ",
    noSender: "(kein Absender)",
    flagged: "Markiert",
    hasAttachments: "Mit Anhängen",
    selected: (n) => `${n} ausgewählt`,
    selectAll: "Alle auswählen",
    selectLoaded: "Alle geladenen auswählen",
    selectedMessages: "Ausgewählte Nachrichten",
    markAsRead: "Als gelesen markieren",
    markAsUnread: "Als ungelesen markieren",
    moveOneAccount: "Verschieben (nur innerhalb eines Kontos)",
  },

  message: {
    label: "Nachricht",
    back: "Zurück zur Liste",
    tryAgain: "Noch einmal versuchen",
    from: "Von",
    to: "An",
    cc: "Cc",
    attachments: "Anhänge",
    formatted: "Formatierte Nachricht anzeigen",
    plain: "Nur Text anzeigen",
    incomplete: "Diese Nachricht ist beschädigt oder ungewöhnlich groß. Vielleicht fehlt ein Teil.",
    remoteImages:
      "Diese Nachricht enthält Bilder aus dem Internet. Wenn du sie lädst, kann der Absender erfahren, " +
      "dass du sie geöffnet hast.",
    loadThem: "Bilder laden",
    loadingImages: "Bilder werden geladen …",
    imagesFailed: (n) => (n === 1 ? "Ein Bild konnte nicht geladen werden." : `${n} Bilder konnten nicht geladen werden.`),
    text: "Text der Nachricht",
    noText: "(Diese Nachricht hat keinen Text.)",
    reply: "Antworten",
    replyAll: "Allen antworten",
    forward: "Weiterleiten",
  },

  compose: {
    back: "Zurück",
    newMessage: "Neue Nachricht",
    saved: "Gespeichert",
    notSaved: "Nicht gespeichert, neuer Versuch …",
    send: "Senden",
    sending: "Wird gesendet …",
    from: "Von",
    to: "An",
    cc: "Cc",
    bcc: "Bcc",
    copies: "Cc, Bcc",
    subject: "Betreff",
    text: "Text",
    chooseSender: "Adresse auswählen",
    attach: "Dateien anhängen",
    remove: (name) => `${name} entfernen`,
    uploading: "Wird hochgeladen …",
    tooLarge: (limit, total) =>
      `Die Anhänge einer Nachricht dürfen zusammen höchstens ${limit} groß sein, diese haben ${total}.`,
  },

  outbox: {
    draftsFailed: (reason) => `Deine Entwürfe lassen sich nicht laden: ${reason}`,
    noDrafts: "Keine Entwürfe.",
    draftsStored: "Diese Entwürfe liegen nur in Scrinium. Andere Mailprogramme sehen sie nicht.",
    noRecipient: "(kein Empfänger)",
    failed: (reason) => `Der Postausgang lässt sich nicht laden: ${reason}`,
    empty: "Es wartet nichts darauf, gesendet zu werden.",
    to: (recipients) => `An ${recipients}`,
    sending: "Wird gesendet …",
    notSent: "Nicht gesendet.",
    unclear:
      "Diese Nachricht wurde vielleicht schon gesendet. Frag beim Empfänger nach, bevor du sie noch einmal sendest, " +
      "sonst kommt sie womöglich doppelt an.",
    noCopy: "Gesendet, aber die Kopie konnte noch nicht im Ordner für gesendete Nachrichten abgelegt werden.",
    nextTry: (time) => `Noch nicht gesendet. Nächster Versuch: ${time}.`,
    waiting: "Wartet auf den Versand.",
    sendAgain: "Noch einmal senden",
    retry: "Jetzt versuchen",
    reallyNoCopy: "Wirklich auf die Kopie verzichten",
  },

  actions: {
    archived: (n) => `${messages(n)} archiviert`,
    trashed: (n) => `${messages(n)} in den Papierkorb verschoben`,
    deleted: (n) => `${messages(n)} gelöscht`,
    moved: (n, folder) => `${messages(n)} ${folder ? `nach „${folder}“` : "in einen anderen Ordner"} verschoben`,
    movedBack: (n) => `${messages(n)} zurückverschoben`,
    notChanged: (n, reason) => `${messages(n)} nicht geändert. ${reason}`,
    notMovedBack: (n, reason) => `${messages(n)} nicht zurückverschoben. ${reason}`,
    undo: "Rückgängig",
    removeOthers: "Auch andere Nachrichten entfernen?",
    removeOthersText: (reason) =>
      `${reason} Wenn du fortfährst, werden diese endgültig gelöscht. ` +
      "Ein anderes Mailprogramm hat sie markiert, meistens weil du sie dort gelöscht hast.",
    goOn: "Fortfahren",
    deleteForGood: (n) => (n === 1 ? "Diese Nachricht endgültig löschen?" : `${n} Nachrichten endgültig löschen?`),
    noUndo: "Das lässt sich nicht rückgängig machen.",
    moveTo: (n) => (n === 1 ? "Nachricht verschieben nach" : `${n} Nachrichten verschieben nach`),
    findFolder: "Ordner suchen",
    noOtherFolder: "Kein anderer Ordner.",
    whereArchive: "Wohin mit archivierten Nachrichten?",
    noArchive: (account) => `${account ?? "Dieses Konto"} hat keinen Archivordner. Scrinium merkt sich deine Auswahl.`,
    createArchive: "„Archive“ anlegen",
  },

  shortcuts: {
    title: "Tastenkürzel",
    note:
      "Sind Nachrichten ausgewählt, gelten e, #, u und s für alle davon. Hast du in eine formatierte Nachricht " +
      "geklickt, klicke zuerst wieder daneben.",
    inCalendar: "Im Kalender",
    inContacts: "In den Kontakten",
    keys: {
      search: "Suchen",
      step: "Nächste oder vorige Nachricht öffnen",
      escape: "Auswahl aufheben, Nachricht schließen oder Suche verlassen",
      select: "Geöffnete Nachricht auswählen",
      archive: "Archivieren",
      delete: "Löschen",
      seen: "Als ungelesen oder gelesen markieren",
      flag: "Markieren oder Markierung entfernen",
      reply: "Antworten",
      replyAll: "Allen antworten",
      forward: "Weiterleiten",
      write: "Neue Nachricht schreiben",
      help: "Diese Übersicht anzeigen",
      today: "Zum heutigen Tag",
      period: "Nächster oder voriger Zeitraum",
      views: "Monat, Woche, Tag oder Liste",
      closeEvent: "Termin schließen",
      newEvent: "Neuer Termin zur nächsten vollen Stunde",
      filterContacts: "Kontakte filtern",
      stepContact: "Nächsten oder vorigen Kontakt öffnen",
      closeContact: "Kontakt schließen",
      newContact: "Neuer Kontakt",
    },
  },

  searching: {
    messages: "Nachrichten",
    showAll: (n, more) => (more ? `Mehr als ${n}` : `Alle ${n}`),
    failed: (reason) => `Hier ließ sich nicht suchen: ${reason}`,
    noLogin: "Du bist an keinem Server für Kalender und Kontakte angemeldet.",
    onlyMessages: "Ein Filter in dieser Suche gilt nur für Nachrichten, oder es fehlt ein Wort zum Suchen.",
    nothingFound: "Nichts gefunden.",
    repeats: "wiederholt sich",
    back: "Zurück zu den Ergebnissen",
    everywhereFor: (text) => `Überall nach „${text}“ suchen`,
    label: "Suchen",
    where: "Wo gesucht wird",
    everywhere: "Alles",
    only: (folder) => `Nur ${folder}`,
    nothing: "Keine Nachricht hat das im Betreff oder in den Namen.",
    nothingYet: "Noch nichts gefunden.",
    nothingAtAll:
      "Nichts gefunden. Manche Mailserver finden nur ganze Wörter oder Wortanfänge und unterscheiden Akzente und Umlaute.",
    anAccount: "ein Konto",
    withoutTexts: "Nur Betreffzeilen und Namen.",
    running: (accounts) => `Nachrichtentexte werden durchsucht${accounts.length > 0 ? `: ${accounts.join(", ")}` : ""} …`,
    soFar: (n) => `Bisher ${count(n, "weitere Nachricht", "weitere Nachrichten")}.`,
    cancelled: (n) => `Abgebrochen. ${count(n, "weitere Nachricht", "weitere Nachrichten")} in Texten gefunden.`,
    done: (n) => `${count(n, "weitere Nachricht", "weitere Nachrichten")} in Texten gefunden.`,
    start: "Texte durchsuchen",
    again: "Noch einmal suchen",
    incomplete: "Einige passende Nachrichten werden noch geladen. Suche in einer Weile noch einmal.",
    stopped: {
      limit: "Es gibt noch mehr. Grenze die Suche mit einem weiteren Wort oder Filter ein.",
      replaced: "Beendet, weil du in einem anderen Fenster eine neue Suche gestartet hast.",
      failed: "Die Verbindung zu Scrinium ist abgebrochen, die Suche ist daher unvollständig.",
    },
    help:
      "Findet beim Tippen Kontakte, Termine sowie Betreffzeilen und Personen von Nachrichten. Mit der Eingabetaste " +
      "durchsuchst du auch die Texte. Papierkorb und Spam bleiben außen vor, außer du nennst sie. Filter sind für " +
      "Nachrichten; ein Datum gilt auch für Termine.",
    examples: [
      ["from:anna", "Absender"],
      ["to:anna", "Empfänger, auch in Kopie"],
      ["subject:rechnung", "Betreff"],
      ["in:archiv", "Ordner"],
      ["is:unread", "Ungelesen. Auch is:read (gelesen) und is:flagged (markiert)"],
      ["has:attachment", "Mit Anhängen"],
      ["after:2026-01-31", "An diesem Tag oder später empfangen"],
      ["before:2026-01-31", "Vor diesem Tag empfangen"],
      ['"frohe ostern"', "Genau diese Wörter"],
      ["-newsletter", "Ohne dieses Wort. Geht auch mit Filtern"],
    ],
  },

  settings: {
    accountsFailed: (reason) => `Deine Konten lassen sich nicht laden: ${reason}`,
    accounts: "Mailkonten",
    noKey:
      "Scrinium hat keinen geheimen Schlüssel und kann daher keine Mailpasswörter speichern oder lesen. Erzeuge einen " +
      "mit `scrinium keygen` und setze `SCRINIUM_SECRET_KEY_FILE`; die README erklärt, wie das geht.",
    signInFailed: (reason) => `Die Anmeldung hat nicht geklappt. ${reason}`,
    signedIn: "Du bist angemeldet.",
    noAccounts: "Noch keine Konten.",
    addAccount: "Konto hinzufügen",
    reading: "Lesen",
    markSeen: "Nachrichten beim Öffnen als gelesen markieren",
    language: "Sprache",
    automatic: "Automatisch",
    languageNote: "Automatisch richtet sich nach deinem Browser.",
    pause: "Pausieren",
    resume: "Fortsetzen",
    passwordAgain: "Bearbeite das Konto und gib es noch einmal ein.",
    syncStopped: "Der Abgleich ist angehalten. Bearbeite das Konto, um es noch einmal zu versuchen.",
    signInAgain: "Neu anmelden",
    deleteAccount: "Konto löschen",
    reallyDelete: "Dieses Konto aus Scrinium entfernen? Deine Mails bleiben auf dem Server.",
    permissionStays: [
      "Scrinium vergisst seinen Zugang, aber die Erlaubnis selbst besteht weiter, bis du ",
      "sie beim Anbieter entfernst",
      ".",
    ],
    states: {
      syncing: "Wird abgeglichen",
      idle: "Aktuell",
      retrying: "Neuer Versuch in Kürze",
      stopped: "Angehalten",
      paused: "Pausiert",
    },
    lastSynced: (time) => `zuletzt abgeglichen: ${time}`,
    neverSynced: "noch nie abgeglichen",
  },

  senders: {
    open: "Adressen und Signaturen",
    title: (account) => `Adressen und Signaturen von ${account}`,
    about:
      "Du kannst von jeder dieser Adressen schreiben. Antworten kommen von der, an die die Nachricht ging. " +
      "Ob dein Anbieter eine Adresse erlaubt, zeigt sich erst beim Senden.",
    noName: "Ohne Namen",
    isDefault: "für neue Nachrichten",
    makeDefault: "Für neue Nachrichten verwenden",
    add: "Adresse hinzufügen",
    editOne: (address) => `${address} bearbeiten`,
    remove: "Entfernen",
    removeOne: (address) => `${address} entfernen`,
    reallyRemove: "Diese Adresse mit ihrer Signatur entfernen? Für Entwürfe mit ihr musst du dann eine andere wählen.",
    name: "Name, den andere sehen",
    nameExample: "Zum Beispiel: Ada Lovelace",
    signature: "Signatur",
    nameMissing: "Deine Mails gehen ohne Namen hinaus. Andere sehen nur die Adresse.",
    enterName: "Namen eingeben",
    withoutName: "Ohne Namen senden",
    rules: {
      gmail:
        "Gmail sendet nur von Adressen, die du dort unter „Senden als“ eingerichtet hast. " +
        "Sonst sollen andere stattdessen deine Gmail-Adresse sehen, ohne dass du davon erfährst.",
      microsoft:
        "Microsoft lehnt Adressen ab, die nicht zu deinem Postfach gehören. Bei Microsoft 365 muss ein Administrator das Senden " +
        "von Aliassen erlauben, und Microsoft sagt nicht, ob das auch für Programme wie Scrinium gilt. Probiere es mit einer Nachricht an dich selbst aus.",
    },
  },

  account: {
    edit: (name) => `${name} bearbeiten`,
    add: "Konto hinzufügen",
    provider: "Anbieter",
    otherProvider: "Anderer",
    hints: {
      imapFirst: "Schalte zuerst in den Einstellungen des Webmailers den Zugriff über IMAP ein.",
      google:
        "Du brauchst ein App-Passwort, und dafür die Bestätigung in zwei Schritten. " +
        "Dein normales Passwort funktioniert nicht.",
      microsoft:
        "Microsoft nimmt hier keine Passwörter an, nur die Anmeldung auf der eigenen Seite. " +
        "Dafür ist Scrinium noch nicht eingerichtet: Die Schritte stehen für den Administrator in docs/oauth.md.",
      appPassword: "Du brauchst ein App-Passwort. Dein normales Passwort funktioniert nicht.",
    },
    chooseMicrosoft: (name) => `Outlook.com nimmt hier keine Passwörter an. Wähle „${name}“ als Anbieter.`,
    email: "E-Mail-Adresse",
    name: "Name des Kontos",
    nameExamples: "Privat, Arbeit, ...",
    unchanged: "unverändert",
    passwordAgain:
      "Gib das Passwort noch einmal ein, denn es würde jetzt an einen anderen Server oder für einen anderen " +
      "Benutzernamen gesendet.",
    incoming: "Eingehende Mails (IMAP)",
    outgoing: "Ausgehende Mails (SMTP)",
    server: "Server",
    port: "Port",
    encryption: "Verschlüsselung",
    noEncryption: "Keine",
    saveSent:
      "Gesendete Nachrichten im Ordner für Gesendetes ablegen. Schalte das aus, wenn sie dort doppelt auftauchen.",
    unencrypted:
      "Ohne Verschlüsselung kann jeder im Netzwerk dein Passwort und deine Mails lesen. " +
      "Nutze das nur für Server auf demselben Rechner.",
    test: "Verbindung testen",
    testing: "Wird getestet …",
    loginWorks: (protocol) => `Anmeldung über ${protocol} funktioniert.`,
    signInWith: (provider) => `Mit ${provider} anmelden`,
    signInInstead: (provider) => `Stattdessen mit ${provider} anmelden`,
    passwordInstead: "Stattdessen ein App-Passwort verwenden",
    saveFirst: "Speichere oder verwirf deine Änderungen, bevor du dich anmeldest.",
    color: "Farbe",
    colorNamed: (color) => `Farbe ${color}`,
    otherColor: "Andere Farbe",
  },

  davLogin: {
    title: "Kalender und Kontakte",
    failed: (reason) => `Die Einstellungen für Kalender und Kontakte lassen sich nicht laden: ${reason}`,
    notSetUp:
      "Kalender und Kontakte sind nicht eingerichtet. Der Administrator muss mit `SCRINIUM_DAV_URL` einen Server " +
      "verbinden; die README erklärt, wie das geht.",
    note:
      "Melde dich an deinem Server für Kalender und Kontakte an. Das ist nicht dein Passwort für Scrinium. Manche " +
      "Server, etwa RustiCal, brauchen statt eines Passworts ein App-Token.",
    loggedInAs: "Angemeldet als",
    change: "Anmeldung ändern",
    remove: "Entfernen",
    removeLogin: "Anmeldung entfernen",
    reallyRemove: "Diese Anmeldung aus Scrinium entfernen? Deine Kalender und Kontakte bleiben auf dem Server.",
    passwordAgain: "Ändere die Anmeldung und gib es noch einmal ein.",
    calendarsFailed: (reason) => `Die Kalender lassen sich nicht laden: ${reason}`,
    readOnly: "nur lesen",
    unreadableEvents: (n) => count(n, "unlesbarer Termin", "unlesbare Termine"),
    noCalendars: "Auf dem Server gibt es noch keine Kalender.",
    loadingCalendars: "Kalender werden geladen …",
    addressBooks: "Adressbücher",
    addressBooksFailed: (reason) => `Die Adressbücher lassen sich nicht laden: ${reason}`,
    contacts: (n) => count(n, "Kontakt", "Kontakte"),
    unreadableContacts: (n) => count(n, "unlesbarer Kontakt", "unlesbare Kontakte"),
    noAddressBooks: "Auf dem Server gibt es keine Adressbücher.",
    loadingContacts: "Kontakte werden geladen …",
    changeToContinue: "Ändere die Anmeldung, damit es weitergeht.",
    willRetry: "Scrinium versucht es wieder.",
    lastSynced: (time) => `Zuletzt abgeglichen: ${time}.`,
  },

  calendar: {
    title: "Kalender",
    calendars: "Kalender",
    create: "Neuer Kalender",
    change: "Kalender ändern",
    changeOne: (name) => `Kalender ${name} ändern`,
    name: "Name",
    save: "Speichern",
    remove: "Kalender löschen",
    removeText: (name) =>
      `Das löscht „${name}“ mit allen Terminen vom Kalenderserver und damit auf allen deinen Geräten. ` +
      "Es lässt sich nicht rückgängig machen.",
    typeName: "Gib zur Bestätigung den Namen des Kalenders ein",
    removeForGood: "Endgültig löschen",
    removed: (name) => `Kalender „${name}“ gelöscht`,
    notSetUp:
      "Der Kalender ist nicht eingerichtet. Der Administrator muss mit `SCRINIUM_DAV_URL` einen Kalenderserver " +
      "verbinden; die README erklärt, wie das geht.",
    logIn: "Melde dich an deinem Kalenderserver an, um hier deine Termine zu sehen.",
    failed: (reason) => `Der Kalender lässt sich nicht laden: ${reason}`,
    eventsFailed: (reason) => `Die Termine lassen sich nicht laden: ${reason}`,
    outdated: "Du siehst die Termine so, wie sie zuletzt geladen wurden.",
    truncated: "Es gibt zu viele Termine, um hier alle zu zeigen. In einem kürzeren Zeitraum siehst du mehr.",
    view: "Ansicht",
    views: { month: "Monat", week: "Woche", day: "Tag", list: "Liste" },
    previous: {
      month: "Voriger Monat",
      week: "Vorige Woche",
      threeDays: "Vorige drei Tage",
      day: "Voriger Tag",
      list: "Vorige 30 Tage",
    },
    next: {
      month: "Nächster Monat",
      week: "Nächste Woche",
      threeDays: "Nächste drei Tage",
      day: "Nächster Tag",
      list: "Nächste 30 Tage",
    },
    today: "Heute",
    goTo: "Zu einem Datum",
    week: (n) => `KW ${n}`,
    nothing: "Nichts geplant",
    nothingInDays: (n) => `In diesen ${n} Tagen ist nichts geplant.`,
    allDay: "Ganztägig",
    dayOf: (n, total) => `Tag ${n} von ${total}`,
    until: (time) => `Bis ${time}`,
    more: (n) => `${n} mehr`,
    moreOn: (n, day) => `${n} weitere am ${day}`,
    events: (n) => count(n, "Termin", "Termine"),
    isToday: "heute",
    isAllDay: "ganztags",
    isCancelled: "abgesagt",
    isDeclined: "von dir abgesagt",
  },

  addressBook: {
    addressBooks: "Adressbücher",
    create: "Neues Adressbuch",
    change: "Adressbuch ändern",
    changeOne: (name) => `Adressbuch ${name} ändern`,
    name: "Name",
    save: "Speichern",
    remove: "Adressbuch löschen",
    removeText: (name) =>
      `Das löscht „${name}“ mit allen Kontakten vom Server und damit auf allen deinen Geräten. ` +
      "Es lässt sich nicht rückgängig machen.",
    typeName: "Gib zur Bestätigung den Namen des Adressbuchs ein",
    removeForGood: "Endgültig löschen",
    removed: (name) => `Adressbuch „${name}“ gelöscht`,
  },

  contacts: {
    title: "Kontakte",
    logIn: "Melde dich an deinem Server für Kalender und Kontakte an, um hier deine Kontakte zu sehen.",
    failed: (reason) => `Die Kontakte lassen sich nicht laden: ${reason}`,
    outdated: "Du siehst die Kontakte so, wie sie zuletzt geladen wurden.",
    filter: "Nach Name, Adresse oder Nummer filtern",
    count: (n) => count(n, "Kontakt", "Kontakte"),
    found: (n, total) => `${n} von ${total}`,
    none: "Noch keine Kontakte.",
    noMatch: "Kein Kontakt passt dazu.",
    noAddressBook: "Es gibt kein Adressbuch, in das du schreiben darfst. Erstelle eines mit dem Plus in der Seitenleiste.",
    pickOne: "Wähle einen Kontakt, um ihn hier zu sehen.",
    order: "Sortieren nach",
    orders: { last: "Nachname", first: "Vorname" },
    noName: "(kein Name)",
    label: "Kontakt",
    gone: "Diesen Kontakt gibt es nicht mehr.",
    back: "Zurück zur Liste",
    photoOf: (name) => `Foto von ${name}`,
    writeTo: (address) => `An ${address} schreiben`,
    writeFailed: (reason) => `Die Nachricht lässt sich nicht beginnen: ${reason}`,
    noAccount: "Füge zuerst ein Mailkonto hinzu.",
    show: (address) => `${address} in den Kontakten zeigen oder hinzufügen`,
  },

  contactForm: {
    create: "Neuer Kontakt",
    change: "Kontakt ändern",
    firstName: "Vorname",
    lastName: "Nachname",
    middleName: "Weitere Vornamen",
    prefix: "Titel vor dem Namen",
    suffix: "Zusatz nach dem Namen",
    nickname: "Spitzname",
    organization: "Organisation",
    department: "Abteilung",
    title: "Position",
    emails: "E-Mail-Adressen",
    phones: "Telefonnummern",
    websites: "Webseiten",
    addresses: "Postanschriften",
    email: "E-Mail-Adresse",
    phone: "Telefonnummer",
    website: "Webseite",
    address: "Postanschrift",
    addEmail: "E-Mail-Adresse hinzufügen",
    addPhone: "Telefonnummer hinzufügen",
    addWebsite: "Webseite hinzufügen",
    addAddress: "Postanschrift hinzufügen",
    removeEntry: (what) => `${what} entfernen`,
    kind: "Art",
    kinds: { "": "Ohne Art", home: "Privat", work: "Arbeit", mobile: "Mobil", fax: "Fax", pager: "Pager", main: "Zentrale", other: "Andere" },
    street: "Straße",
    code: "Postleitzahl",
    city: "Ort",
    region: "Region",
    country: "Land",
    birthday: "Geburtstag",
    day: "Tag",
    month: "Monat",
    year: "Jahr (freiwillig)",
    note: "Notiz",
    addressBook: "Adressbuch",
    created: "Kontakt erstellt",
    saved: "Kontakt gespeichert",
    removed: "Kontakt gelöscht",
    restored: "Kontakt wiederhergestellt",
    discardText: "Der Kontakt ist noch nicht gespeichert.",
    discarded: "Kontakt nicht gespeichert",
    goneText: "Deine Eingaben sind noch da. Du kannst den Kontakt daraus neu erstellen, aber ohne Foto und andere Einzelheiten.",
  },

  event: {
    label: "Termin",
    gone: "Diesen Termin gibt es nicht mehr.",
    noTitle: "(kein Titel)",
    cancelled: "Abgesagt",
    when: "Wann",
    repeats: "Wiederholung",
    incomplete: "Scrinium kann diese Wiederholung nicht berechnen und zeigt nur den ersten Termin.",
    calendar: "Kalender",
    place: "Ort",
    link: "Link",
    description: "Beschreibung",
    organizer: "Organisiert von",
    participants: "Teilnehmende",
    answers: {
      accepted: "zugesagt",
      declined: "abgesagt",
      tentative: "vielleicht",
      delegated: "schickt eine Vertretung",
    },
    noAnswer: "noch keine Antwort",
    optional: "optional",
    unknownPerson: "Unbekannt",
    reminders: "Erinnerungen",
    noReminders: "Auf deinem Telefon oder in deinem Kalenderprogramm. Scrinium erinnert dich nicht.",
    rule: (rule) => (rule ? describeRule(rule) : "Wiederholt sich"),
    reminder: (n, unit, before) => {
      if (n === 0) {
        return "Zum Beginn";
      }
      const [one, many] = {
        minute: ["Minute", "Minuten"],
        hour: ["Stunde", "Stunden"],
        day: ["Tag", "Tage"],
        week: ["Woche", "Wochen"],
      }[unit];
      return `${count(n, one, many)} ${before ? "vorher" : "nach dem Beginn"}`;
    },
  },

  invitation: {
    label: "Einladung",
    headings: {
      request: "Einladung",
      change: "Geänderter Termin",
      cancel: "Abgesagter Termin",
      reply: "Antwort auf eine Einladung",
      other: "Nachricht zu einem Termin",
    },
    unreadable: "Diese Nachricht enthält eine Einladung, die Scrinium nicht lesen kann. Du kannst sie als Anhang speichern.",
    unsupported: "Auf diese Art von Nachricht kann Scrinium nicht antworten.",
    decisions: { accepted: "Zusagen", tentative: "Vielleicht", declined: "Absagen" },
    declineWhat: "Du sagst ab. Was soll mit dem Termin geschehen?",
    declineOut: "Nicht in den Kalender eintragen",
    declineRemove: "Aus dem Kalender entfernen",
    declineKeep: "Als abgesagt behalten",
    addComment: "Kommentar hinzufügen",
    comment: "Kommentar für den Organisator",
    commentLabel: "Kommentar",
    goesTo: (to) => `Deine Antwort geht an ${to}.`,
    from: (from) => `Sie kommt von ${from}.`,
    notInvited: "Keine deiner Adressen ist eingeladen. Du kannst trotzdem antworten, aber vielleicht wird das ignoriert.",
    noOrganizer: "Die Einladung enthält keine Adresse, an die du antworten kannst.",
    noCalendar: "Zum Antworten brauchst du einen Kalender, den du ändern kannst. Siehe Einstellungen.",
    readOnly: "Der Termin steht in einem Kalender, den du nicht ändern kannst.",
    yourAnswer: "Deine Antwort",
    answerWhich: "Dieser Termin wiederholt sich. Wofür gilt deine Antwort?",
    update: "Nur den Kalender aktualisieren",
    remove: "Aus dem Kalender entfernen",
    once: "Wiederholt sich nicht",
    before: "vorher:",
    meanwhile: "Zur selben Zeit",
    people: (n) => count(n, "Person", "Personen"),
    newDescription: "Die Beschreibung hat sich geändert.",
    someOnly: (n) => (n === 1 ? "Hier geht es nur um einen Termin einer Serie." : `Hier geht es nur um ${n} Termine einer Serie.`),
    dropped: (n) =>
      n === 1
        ? "Ein Termin der Serie hatte eine eigene Zeit oder einen eigenen Text. Die neue Fassung erwähnt das nicht, daher geht es verloren."
        : `${n} Termine der Serie hatten eine eigene Zeit oder einen eigenen Text. Die neue Fassung erwähnt das nicht, daher geht es verloren.`,
    otherSender: (from) => `Die Nachricht kommt von ${from}, nicht vom Organisator. Bei Kalenderdiensten ist das üblich.`,
    otherOrganizer: (from, before, now) =>
      `Vorsicht: Diese Nachricht kommt von ${from}. Den Termin in deinem Kalender hat ${before} organisiert, diese Nachricht nennt ${now}. So etwas kann jeder senden.`,
    despite: "Ich vertraue dieser Nachricht",
    inCalendar: "Dieser Termin steht in deinem Kalender.",
    rescheduled: "Der Termin wurde verschoben. Deine bisherige Antwort gilt daher nicht mehr.",
    states: {
      outdated: "Dein Kalender hat eine neuere Fassung dieses Termins. Diese Nachricht ändert nichts.",
      over: "Dieser Termin ist vorbei.",
      own: "Du organisierst diesen Termin.",
      gone: "Der Termin steht nicht in deinem Kalender.",
      others: "Andere wurden von diesem Termin ausgeladen. In deinem Kalender bleibt er stehen.",
    },
    done: {
      accepted: "Zugesagt. Die Antwort ist unterwegs.",
      tentative: "Mit „vielleicht“ geantwortet. Die Antwort ist unterwegs.",
      declined: "Abgesagt. Die Antwort ist unterwegs.",
      update: "Kalender aktualisiert.",
      remove: "Aus dem Kalender entfernt.",
    },
  },

  form: {
    create: "Neuer Termin",
    change: "Termin ändern",
    changeOne: "Nur diesen Termin ändern",
    changeAll: "Alle Termine der Serie ändern",
    edit: "Bearbeiten",
    remove: "Löschen",
    editWhich: "Dieser Termin wiederholt sich. Was willst du ändern?",
    removeWhich: "Dieser Termin wiederholt sich. Was willst du löschen?",
    onlyThis: "Nur diesen Termin",
    allEvents: "Alle Termine",
    title: "Titel",
    allDay: "Ganztägig",
    start: "Beginn",
    end: "Ende",
    startTime: "Uhrzeit des Beginns",
    endTime: "Uhrzeit des Endes",
    timeZone: "Zeitzone",
    ownZone: "Die Zeitzone des Termins",
    noZone: "Keine: überall dieselbe Uhrzeit",
    repeat: "Wiederholen",
    units: { "": "Nie", day: "Täglich", week: "Wöchentlich", month: "Monatlich", year: "Jährlich" },
    keepRepeat: (rule) => `Wie bisher: ${rule}`,
    every: "Alle",
    unitsAfter: { day: "Tage", week: "Wochen", month: "Monate", year: "Jahre" },
    onDays: "An diesen Tagen",
    monthly: "Im Monat",
    sameDate: (day) => `Am ${day}.`,
    sameWeekday: (position, weekday) => `Am ${positions[position]} ${weekdays[weekday]}`,
    ends: "Endet",
    endKinds: { never: "Nie", until: "An einem Tag", count: "Nach einer Anzahl" },
    lastDay: "Letzter Tag",
    times: "Anzahl",
    reminder: "Erinnerung",
    noReminder: "Keine",
    keepReminder: "Wie bisher",
    noInvitations: "Scrinium behält die Teilnehmenden, sagt ihnen aber nichts von deinen Änderungen.",
    save: "Speichern",
    saving: "Wird gespeichert…",
    created: "Termin erstellt",
    saved: "Termin gespeichert",
    removed: "Termin gelöscht",
    restored: "Termin wiederhergestellt",
    notRemoved: (reason) => `Nicht gelöscht. ${reason}`,
    notRestored: (reason) => `Nicht wiederhergestellt. ${reason}`,
    discard: "Deine Änderungen verwerfen?",
    discardText: "Der Termin ist noch nicht gespeichert.",
    discardButton: "Verwerfen",
    discarded: "Termin nicht gespeichert",
    keepEditing: "Weiter bearbeiten",
    misfits: "Wenn du speicherst, werden sie entfernt, und die Serie findet dort wie üblich statt.",
    saveAnyway: "Speichern und entfernen",
    conflict:
      "Deine Änderungen sind noch nicht gespeichert. Wenn du die andere Fassung überschreibst, " +
      "kommen nur deine Änderungen hinein.",
    there: "Jetzt dort",
    yours: "Mit deinen Änderungen",
    keepOther: "Andere Fassung behalten",
    overwrite: "Überschreiben",
    goneText:
      "Deine Eingaben sind noch da. Du kannst den Termin daraus neu erstellen, aber ohne Teilnehmende und andere Einzelheiten.",
    createAgain: "Neu erstellen",
    nothing: "–",
  },
};

const weekdays = ["Montag", "Dienstag", "Mittwoch", "Donnerstag", "Freitag", "Samstag", "Sonntag"];
const months = [
  "Januar", "Februar", "März", "April", "Mai", "Juni",
  "Juli", "August", "September", "Oktober", "November", "Dezember",
];
const positions = {
  1: "ersten", 2: "zweiten", 3: "dritten", 4: "vierten", 5: "fünften", [-1]: "letzten", [-2]: "vorletzten",
};
const units = {
  hour: ["Jede Stunde", "Stunden"],
  day: ["Jeden Tag", "Tage"],
  week: ["Jede Woche", "Wochen"],
  month: ["Jeden Monat", "Monate"],
  year: ["Jedes Jahr", "Jahre"],
};

function describeRule({ unit, interval, weekdays: days, dates, months: inMonths, count: times, until }: Rule): string {
  const [every, plural] = units[unit];
  let text = interval === 1 ? every : `Alle ${interval} ${plural}`;
  if (days === "workdays") {
    // Not "Werktag", which includes Saturday.
    text = `${interval === 1 ? "Jede Woche" : text} von Montag bis Freitag`;
  } else if (days?.length === 1 && !days[0].position && interval === 1) {
    text = `Jeden ${weekdays[days[0].day]}`;
  } else if (days?.length === 1 && unit === "week" && interval === 2) {
    text = `Jeden zweiten ${weekdays[days[0].day]}`;
  } else if (days) {
    text += ` am ${list(days.map((d) => (d.position ? `${positions[d.position]} ${weekdays[d.day]}` : weekdays[d.day])))}`;
  }
  if (dates) {
    text += ` am ${list(dates.map((d) => (d === -1 ? "letzten Tag" : `${d}.`)))}`;
  }
  if (inMonths) {
    // "am 24. Dezember", but "am letzten Tag im Februar"
    const direct = dates && dates.at(-1) !== -1 && inMonths.length === 1;
    text += `${direct ? "" : " im"} ${list(inMonths.map((m) => months[m - 1]))}`;
  }
  if (times) {
    text += times === 1 ? ", einmal" : `, ${times}-mal`;
  }
  return until ? `${text} bis ${until}` : text;
}

package server

import (
	"encoding"
	"flag"
	"fmt"
	"go/ast"
	"go/doc/comment"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/backup"
	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/calendar/feeds"
	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/contacts/vcard"
	"github.com/juggle55/scrinium/internal/contentline"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/locale"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/mail/find"
	"github.com/juggle55/scrinium/internal/mail/later"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/mail/pgp"
	"github.com/juggle55/scrinium/internal/mail/rich"
	"github.com/juggle55/scrinium/internal/mail/rules"
	"github.com/juggle55/scrinium/internal/mail/send"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
	"github.com/juggle55/scrinium/internal/mail/tags"
	"github.com/juggle55/scrinium/internal/mail/templates"
	"github.com/juggle55/scrinium/internal/oauth"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/push"
	"github.com/juggle55/scrinium/internal/shares"
	"github.com/juggle55/scrinium/internal/transfer"
	"github.com/juggle55/scrinium/internal/webauthn"
)

var updateTypes = flag.Bool("update-types", false, "write the generated files of the frontend instead of comparing them")

// apiTypes is everything the API sends or reads, with its name in TypeScript.
// Other types that these contain have to be listed too.
var apiTypes = []struct {
	name  string
	value any
}{
	{"Sentence", phrase.Sentence{}},
	{"ServerText", phrase.Text{}},
	{"ErrorResponse", errorResponse{}},
	{"Status", statusResponse{}},
	{"LoginRequest", loginRequest{}},
	{"LoginAnswer", loginAnswer{}},
	{"LoginWithCode", loginWithCode{}},
	{"CodeLogin", codeLogin{}},
	{"SecondFactor", auth.SecondFactor{}},
	{"SecondFactorSettings", secondFactor{}},
	{"NewFactor", auth.NewFactor{}},
	{"FactorProof", factorProof{}},
	{"RecoveryCodes", recoveryCodes{}},
	{"User", auth.User{}},
	{"KeyList", keyList{}},
	{"OwnKey", pgp.Own{}},
	{"OtherKey", pgp.Other{}},
	{"NewKey", newKey{}},
	{"KeyFile", keyFile{}},
	{"KeyPassphrase", keyPassphrase{}},
	{"KeyBackup", keyBackup{}},
	{"NewOtherKeys", newOtherKeys{}},
	{"KeyAddress", keyAddress{}},
	{"KeyVerified", keyVerified{}},
	{"Protection", pgp.Protection{}},
	{"KeyOffer", pgp.Offer{}},
	{"KeySource", pgp.Source("")},
	{"ProtectionState", pgp.State("")},
	{"SignatureState", pgp.Signature("")},
	{"UserEntry", auth.UserEntry{}},
	{"UserList", userList{}},
	{"UserInvitation", userInvitation{}},
	{"BackupState", backup.State{}},
	{"NewUser", newUser{}},
	{"CreatedUser", createdUser{}},
	{"PasswordReset", passwordReset{}},
	{"PasswordResetDone", passwordResetDone{}},
	{"UserLock", userLock{}},
	{"UserRole", userRole{}},
	{"DeletedUser", deletedUser{}},
	{"PasswordChange", passwordChange{}},
	{"InvitationToken", invitationToken{}},
	{"InvitedUser", invitedUser{}},
	{"ChosenPassword", chosenPassword{}},
	{"FirstUser", firstUser{}},
	{"LoginMethod", auth.Method("")},
	{"LoginEntry", auth.Login{}},
	{"Passkey", auth.Passkey{}},
	{"PasskeySettings", passkeySettings{}},
	{"PasskeyRequest", auth.PasskeyRequest{}},
	{"NewPasskeyRequest", auth.NewPasskeyRequest{}},
	{"PasskeyAssertion", webauthn.Assertion{}},
	{"PasskeyRegistration", webauthn.Registration{}},
	{"PasskeyLogin", passkeyLogin{}},
	{"PasskeyName", passkeyName{}},
	{"NewPasskey", newPasskey{}},
	{"Confirmation", confirmation{}},
	{"Locale", locale.Info{}},
	{"ContactOrder", auth.ContactOrder("")},
	{"NotifyDetail", auth.NotifyDetail("")},
	{"ColorMode", auth.ColorMode("")},
	{"Preferences", auth.Preferences{}},

	{"NotificationSettings", notificationSettings{}},
	{"NotificationDevice", push.Device{}},
	{"PushSubscriptionKeys", push.Subscription{}},
	{"NewDevice", push.NewDevice{}},
	{"AccountNotify", accountNotify{}},
	{"PageVisibility", pageVisibility{}},
	{"NotificationAction", notificationAction{}},
	{"UnreadNumber", unreadNumber{}},
	{"ReminderMark", reminderMark{}},

	{"Security", connect.Security("")},
	{"AuthMethod", accounts.AuthMethod("")},
	{"AccountIcon", accounts.Icon("")},
	{"AccountOrder", accountOrder{}},
	{"AccountPace", accounts.Pace{}},
	{"AccountSettings", accounts.Settings{}},
	{"MailSettings", accounts.MailSettings{}},
	{"DAVSettings", accounts.DAVSettings{}},
	{"Passwords", accounts.Passwords{}},
	{"PictureChange", accounts.PictureChange{}},
	{"NewAccount", createRequest{}},
	{"AccountChange", accountChange{}},
	{"Sender", accounts.Sender{}},
	{"NewSender", accounts.NewSender{}},
	{"SenderChange", accounts.SenderChange{}},
	{"Account", accounts.Account{}},
	{"AccountMail", accounts.Mail{}},
	{"AccountDAV", accounts.DAV{}},
	{"AccountTest", accountTest{}},
	{"ConnectionResult", connectionResult{}},
	{"AccountTestResult", accountTestResult{}},
	{"CalendarServerOf", calendarServerOf{}},
	{"FoundCalendarServer", foundCalendarServer{}},
	{"MailServerOf", mailServerOf{}},
	{"MailServer", find.Server{}},
	{"FoundMailServer", find.Found{}},
	{"AccountState", mailsync.State("")},
	{"AccountStatus", mailsync.Status{}},
	{"ArchiveFolder", archiveFolder{}},
	{"Provider", oauth.Provider{}},
	{"SignInRequest", signInRequest{}},
	{"SignInCode", oauth.Code{}},
	{"SignInResponse", signInResponse{}},
	{"SignInResult", oauth.Result{}},

	{"Role", cache.Role("")},
	{"Mailbox", cache.Mailbox{}},
	{"View", cache.View("")},
	{"ViewSummary", cache.ViewSummary{}},
	{"ViewAccount", cache.ViewAccount{}},
	{"ViewFolder", cache.ViewFolder{}},
	{"CollectionOwner", davstore.Owner{}},
	{"Message", cache.Message{}},
	{"MessagePage", cache.Page{}},
	{"MessagePlaces", cache.Places{}},
	{"MessageMark", cache.Mark{}},
	{"Conversation", cache.Conversation{}},
	{"ConversationPerson", cache.Person{}},
	{"ConversationMember", cache.Member{}},
	{"ConversationMessage", cache.ConversationMessage{}},
	{"SearchRequest", searchRequest{}},
	{"SearchElsewhereRequest", elsewhereRequest{}},
	{"FoundContacts", foundContacts{}},
	{"FoundEvents", foundEvents{}},
	{"TextSearchStopped", textStopped("")},
	{"TextSearchLine", textLine{}},
	{"Address", cache.Address{}},
	{"Address", mime.Address{}}, // looks the same
	{"Attachment", attachmentResponse{}},
	{"SenderCheck", mime.SenderCheck("")},
	{"MessageOrigin", messageOrigin{}},
	{"MessageDetail", messageResponse{}},
	{"AuthServer", mailsync.AuthServer{}},
	{"ConfirmedServer", confirmedServer{}},
	{"ImageSender", imageSender{}},
	{"Action", mailsync.Action("")},
	{"UnsubscribeWay", accounts.UnsubscribeWay("")},
	{"Unsubscribed", accounts.Unsubscribed{}},
	{"OneClickObstacle", oneClickObstacle("")},
	{"Newsletter", newsletter{}},
	{"UnsubscribeRequest", unsubscribeRequest{}},
	{"UnsubscribeAnswer", unsubscribeAnswer{}},
	{"FolderPlace", folderPlace{}},
	{"CreatedFolder", createdFolder{}},
	{"FolderContents", folderContents{}},
	{"RenamedFolder", renamedFolder{}},
	{"RulesPage", rules.Page{}},
	{"RulesChange", rules.Change{}},
	{"RulesContent", rules.Content{}},
	{"Rule", rules.Rule{}},
	{"RuleCondition", rules.Condition{}},
	{"RuleField", rules.Field("")},
	{"RuleMatch", rules.Match("")},
	{"RuleActions", rules.Then{}},
	{"RuleFeatures", rules.Features{}},
	{"HolidayReply", rules.Reply{}},
	{"AutoReply", accounts.AutoReply{}},
	{"FolderProgress", folderProgress{}},
	{"FolderToEmpty", folderToEmpty{}},
	{"FolderLimit", folderLimit{}},
	{"FolderMarked", folderMarked{}},
	{"FolderUnmark", folderUnmark{}},
	{"ActionRequest", actionRequest{}},
	{"ActionCode", actionCode("")},
	{"ActionResult", actionResult{}},
	{"ActionResults", actionResults{}},

	{"DraftMode", draftMode("")},
	{"DraftRequest", newDraft{}},
	{"RichText", rich.Doc{}},
	{"RichBlock", rich.Block{}},
	{"TagLook", tags.Look{}},
	{"NewTag", tags.New{}},
	{"Tag", tags.Tag{}},
	{"TagSummary", tagSummary{}},
	{"TagList", tagList{}},
	{"TagOrder", tagOrder{}},
	{"RemovedTag", removedTag{}},
	{"TemplateContent", templates.Content{}},
	{"Template", templates.Template{}},
	{"NewTemplate", newTemplate{}},
	{"RichImage", rich.Image{}},
	{"RichSize", rich.Size("")},
	{"RichKind", rich.Kind("")},
	{"RichSpan", rich.Span{}},
	{"ConvertRequest", convertRequest{}},
	{"ConvertedText", converted{}},
	{"Remind", send.Remind{}},
	{"DraftContent", send.Content{}},
	{"Upload", send.Upload{}},
	{"LaterList", later.List{}},
	{"AwayMessage", later.Away{}},
	{"WaitingMessage", later.Waiting{}},
	{"LaterRequest", laterRequest{}},
	{"AwaitRequest", awaitRequest{}},
	{"Draft", send.Draft{}},
	{"DraftSummary", send.Summary{}},
	{"DraftNotice", send.Notice("")},
	{"SendRequest", sendRequest{}},
	{"SendResponse", sendResponse{}},
	{"OutboxState", send.State("")},
	{"OutboxItem", send.Item{}},
	{"EditResponse", editResponse{}},
	{"NewTime", newTime{}},

	{"ImportState", transfer.State("")},
	{"ImportSourceKind", transfer.SourceKind("")},
	{"ImportSource", transfer.Source{}},
	{"ImportProblem", contentline.Problem{}},
	{"Import", transfer.Import{}},
	{"ImportTarget", transfer.Target{}},
	{"ImportPreview", transfer.Preview{}},
	{"ImportPreviewRequest", importPreviewRequest{}},
	{"ImportStart", transfer.Start{}},
	{"CurrentImport", currentImport{}},
	{"AddressBook", contacts.AddressBook{}},
	{"AddressBooks", addressBooksResponse{}},
	{"NewAddressBook", newAddressBook{}},
	{"AddressBookChange", addressBookChange{}},
	{"AddressBookRemoval", addressBookRemoval{}},
	{"Suggestion", contacts.Suggestion{}},
	{"Contact", contacts.Contact{}},
	{"ContactMessage", cache.Exchanged{}},
	{"ContactKind", vcard.Kind("")},
	{"ContactLabel", vcard.Label{}},
	{"ContactEntry", vcard.Entry{}},
	{"PostalAddress", vcard.Address{}},
	{"ContactFields", vcard.Card{}},
	{"ContactDetails", contacts.Details{}},
	{"ContactLabelChange", vcard.LabelChange{}},
	{"ContactEntryChange", vcard.EntryChange{}},
	{"PostalAddressChange", vcard.AddressChange{}},
	{"ContactFieldsChange", vcard.Change{}},
	{"NewContact", contacts.NewContact{}},
	{"ContactChange", contacts.ContactChange{}},
	{"ContactRemoval", contactRemoval{}},
	{"RemovedContact", removedContact{}},
	{"SavedContact", contacts.Saved{}},
	{"ContactRefusal", contactRefusal{}},
	{"ContactGroup", contacts.Group{}},
	{"NewContactGroup", contacts.NewGroup{}},
	{"ContactGroupChange", contacts.GroupChange{}},
	{"CreatedContactGroup", createdGroup{}},
	{"ContactCategory", contactCategory{}},
	{"SameInContacts", contacts.SameIn("")},
	{"DuplicateContacts", contacts.Duplicate{}},
	{"ContactPair", contactPair{}},
	{"MergeTake", vcard.Take{}},
	{"ContactMerger", contacts.Merger{}},
	{"MergePreview", contacts.MergePreview{}},
	{"MergedContact", contacts.Merged{}},
	{"UndoneMerge", undoneMerge{}},
	{"Calendar", calendar.Calendar{}},
	{"CalendarSubscription", calendar.Subscription{}},
	{"CalendarAddress", feeds.Address{}},
	{"CalendarPreview", feeds.Preview{}},
	{"NewSubscription", feeds.NewSubscription{}},
	{"SubscriptionChange", feeds.Change{}},
	{"BirthdayReminder", calendar.BirthdayReminder("")},
	{"BirthdaySettings", calendar.BirthdaySettings{}},
	{"BirthdaysChange", birthdaysChange{}},
	{"Birthday", calendar.Birthday{}},
	{"NewCalendar", calendar.NewCalendar{}},
	{"CalendarChange", calendarChange{}},
	{"CalendarRemoval", calendarRemoval{}},
	{"DAVState", davstore.State("")},
	{"DAVStatus", davstore.Status{}},
	{"DAVAccountStatus", davstore.AccountStatus{}},
	{"Calendars", calendarsResponse{}},
	{"CalendarEvent", calendar.Occurrence{}},
	{"CalendarPeriod", calendar.Period{}},
	{"Attendee", ics.Person{}},
	{"Reminder", ics.Reminder{}},
	{"EventText", ics.Details{}},
	{"EventTimes", ics.Times{}},
	{"CalendarEventDetails", calendar.EventDetails{}},
	{"RepeatUnit", ics.Unit("")},
	{"MonthlyRepeat", ics.Monthly("")},
	{"EventRepeat", ics.Repeat{}},
	{"EventReminder", ics.ReminderChange{}},
	{"EventFields", ics.Change{}},
	{"NewEvent", calendar.NewEvent{}},
	{"EventChange", calendar.EventChange{}},
	{"EventRemoval", calendar.EventRemoval{}},
	{"RemovedEvent", removedEvent{}},
	{"SavedEvent", calendar.Saved{}},
	{"MyAnswer", calendar.MyAnswer{}},
	{"Notify", calendar.Notify("")},
	{"NoticeKind", ics.NoticeKind("")},
	{"Notice", ics.Notice{}},
	{"Participant", ics.Participant{}},
	{"Told", ics.Told("")},
	{"Answerer", calendar.Answerer{}},
	{"EventInvite", eventInvite{}},
	{"InvitationKind", ics.Method("")},
	{"InvitationState", calendar.InvitationState("")},
	{"InvitationDoubt", calendar.Doubt("")},
	{"ChangedField", calendar.ChangedField("")},
	{"Invitation", calendar.Invitation{}},
	{"InvitationDecision", calendar.Decision("")},
	{"InvitationChoice", calendar.InvitationAnswer{}},
	{"InvitationAnswer", invitationAnswer{}},
	{"EventChoice", calendar.EventAnswer{}},
	{"EventAnswer", eventAnswer{}},
	{"AnsweredInvitation", answeredInvitation{}},
	{"EventRefusalReason", refusalReason("")},
	{"EventRefusal", eventRefusal{}},

	{"MessagePlace", messagePlace{}},
	{"TaskList", calendar.TaskList{}},
	{"TaskLists", taskLists{}},
	{"TaskPriority", ics.Priority("")},
	{"Task", calendar.Task{}},
	{"Tasks", tasksResponse{}},
	{"TaskDue", ics.TaskDue{}},
	{"TaskText", ics.TaskDetails{}},
	{"TaskDetails", calendar.TaskDetails{}},
	{"TaskFields", ics.TaskChange{}},
	{"NewTask", calendar.NewTask{}},
	{"TaskChange", calendar.TaskChange{}},
	{"SavedTask", calendar.SavedTask{}},
	{"TaskRemoval", taskRemoval{}},
	{"RemovedTask", removedTask{}},
	{"FoundTasks", foundTasks{}},
	{"TaskRefusal", taskRefusal{}},

	{"LiveEvent", events.Type("")},

	{"ShareKind", shares.Kind("")},
	{"SharePermission", shares.Permission("")},
	{"ShareAction", shares.Action("")},
	{"OtherUser", shares.Person{}},
	{"Share", shares.Share{}},
	{"ShareLogEntry", shares.Entry{}},
	{"Sharing", sharing{}},
	{"ShareChange", sharePermission{}},
	{"EndedShare", shares.Ended{}},
	{"ReceivedShare", shares.Received{}},
	{"ReceivedShareState", shares.State("")},
	{"ReceivedShareChoice", shares.Choice{}},
	{"MailboxChanged", events.MailboxChanged{}},
}

const generatedNote = "// Generated from the Go code by `make types`. Do not edit.\n"

// TestAPITypes keeps the types of the frontend the same as those here.
func TestAPITypes(t *testing.T) { compareGenerated(t, "apiTypes.ts", typeScript(t)) }

// serverAreas are the parts of a language that only the server reads.
var serverAreas = []string{"server", "notification", "answer", "invite", "quote"}

// TestAPITexts tells the frontend which texts there are, and what each needs, so
// that a wrong key or a missing value does not compile.
func TestAPITexts(t *testing.T) {
	t.Parallel()
	english := locale.Current().BuiltIn()
	out := generatedNote + "\nexport type Texts = {\n"
	var open []string // the objects we are in
	for _, key := range english.Keys() {
		path := strings.Split(key, ".")
		if slices.Contains(serverAreas, path[0]) {
			continue
		}
		area, name := path[:len(path)-1], path[len(path)-1]
		same := 0
		for same < min(len(open), len(area)) && open[same] == area[same] {
			same++
		}
		for i := len(open); i > same; i-- {
			out += strings.Repeat("  ", i) + "};\n"
		}
		for i := same; i < len(area); i++ {
			out += strings.Repeat("  ", i+1) + area[i] + ": {\n"
		}
		open = area
		value := "string"
		if m := english.Message(key); len(m.Order) > 0 {
			var args []string
			for _, arg := range m.Order {
				args = append(args, arg+": "+map[bool]string{true: "number", false: "string"}[m.Args[arg] == locale.PluralArg])
			}
			value = "(args: { " + strings.Join(args, "; ") + " }) => string"
		}
		out += strings.Repeat("  ", len(area)+1) + name + ": " + value + ";\n"
	}
	for i := len(open); i > 0; i-- {
		out += strings.Repeat("  ", i) + "};\n"
	}
	compareGenerated(t, "i18n/keys.ts", out+"};\n")
}

func compareGenerated(t *testing.T, name, want string) {
	t.Helper()
	path := filepath.Join("../../web/src", name)
	if *updateTypes {
		if err := os.WriteFile(path, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("web/src/%s is out of date, run: make types", name)
	}
}

func typeScript(t *testing.T) string {
	t.Helper()
	names := map[reflect.Type]string{}
	for _, a := range apiTypes {
		names[reflect.TypeOf(a.value)] = a.name
	}
	g := generator{names: names, sources: map[string]map[string]source{}}
	out := generatedNote
	written := map[string]string{}
	for _, a := range apiTypes {
		text := g.declare(reflect.TypeOf(a.value))
		if before, again := written[a.name]; !again {
			out += "\n" + text
		} else if stripComments(before) != stripComments(text) {
			g.errorf("two types called %s differ", a.name)
		}
		written[a.name] = text
	}
	for _, e := range g.errors {
		t.Error(e)
	}
	return out
}

// source is what reflection does not know about a type.
type source struct {
	doc    string
	fields map[string]string // comments by name
	values []constant
}

type constant struct{ value, comment string }

type generator struct {
	names   map[reflect.Type]string
	sources map[string]map[string]source // by package and type
	errors  []string
}

func (g *generator) errorf(format string, args ...any) {
	g.errors = append(g.errors, fmt.Sprintf(format, args...))
}

// declare returns the declaration of a type in TypeScript.
func (g *generator) declare(t reflect.Type) string {
	src := g.source(t)
	name := g.names[t]
	doc := regexp.MustCompile(`^`+t.Name()+`\b`).ReplaceAllString(src.doc, name)
	if t.Kind() == reflect.String {
		if len(src.values) == 0 {
			g.errorf("%s has no constants", t)
		}
		out := jsDoc("", doc) + "export type " + name + " ="
		for i, v := range src.values {
			out += "\n  | " + strconv.Quote(v.value)
			if i == len(src.values)-1 {
				out += ";"
			}
			if v.comment != "" {
				out += " // " + v.comment
			}
		}
		return out + "\n"
	}

	if t.Kind() == reflect.Slice {
		return jsDoc("", doc) + "export type " + name + " = " + g.name(t.Elem()) + "[];\n"
	}
	var embedded []string
	fields := ""
	inComments := strings.NewReplacer(jsonNames(t)...)
	for i := range t.NumField() {
		f := t.Field(i)
		if f.Anonymous {
			embedded = append(embedded, g.name(f.Type)+" & ")
			continue
		}
		key, options, _ := strings.Cut(f.Tag.Get("json"), ",")
		if !f.IsExported() || key == "-" {
			continue
		}
		if key == "" {
			g.errorf("%s.%s has no JSON name", t, f.Name)
		}
		kind, optional := f.Type, ""
		if options == "omitempty" {
			optional = "?"
			if kind.Kind() == reflect.Pointer {
				kind = kind.Elem()
			}
		}
		// First the names with capitals: some are part of another.
		text := regexp.MustCompile(`^`+f.Name+`\b`).ReplaceAllString(inComments.Replace(src.fields[f.Name]), key)
		fields += jsDoc("  ", text) + "  " + key + optional + ": " + g.name(kind) + ";\n"
	}
	return jsDoc("", inComments.Replace(doc)) + "export type " + name + " = " + strings.TrimSuffix(strings.Join(embedded, "")+"{\n"+fields+"}", " & {\n}") + ";\n"
}

// jsonNames returns pairs of Go and JSON names, for the ones that cannot be
// ordinary words.
func jsonNames(t reflect.Type) (pairs []string) {
	for i := range t.NumField() {
		f := t.Field(i)
		if key, _, _ := strings.Cut(f.Tag.Get("json"), ","); key != "" && key != "-" && strings.ToLower(key) != key {
			pairs = append(pairs, f.Name, key)
		}
	}
	return pairs
}

// name returns how TypeScript refers to a type.
func (g *generator) name(t reflect.Type) string {
	if name := g.names[t]; name != "" {
		return name
	}
	if t.Implements(reflect.TypeFor[encoding.TextMarshaler]()) {
		return "string"
	}
	switch t.Kind() {
	case reflect.Bool:
		return "boolean"
	case reflect.Int, reflect.Int64:
		return "number"
	case reflect.Slice:
		return g.name(t.Elem()) + "[]"
	case reflect.Map:
		return "Record<" + g.name(t.Key()) + ", " + g.name(t.Elem()) + ">"
	case reflect.Pointer:
		return g.name(t.Elem()) + " | null"
	case reflect.String:
		if t.PkgPath() == "" {
			return "string"
		}
	}
	g.errorf("%s is missing in apiTypes", t)
	return "unknown"
}

// source reads the comments and constants of a type.
func (g *generator) source(t reflect.Type) source {
	if g.sources[t.PkgPath()] == nil {
		found := map[string]source{}
		g.sources[t.PkgPath()] = found
		dir := filepath.Join("../..", strings.TrimPrefix(t.PkgPath(), "github.com/juggle55/scrinium/"))
		paths, _ := filepath.Glob(filepath.Join(dir, "*.go"))
		for _, path := range paths {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
			if err != nil {
				g.errorf("%v", err)
				continue
			}
			for _, d := range file.Decls {
				if d, ok := d.(*ast.GenDecl); ok {
					readDecl(d, found)
				}
			}
		}
	}
	return g.sources[t.PkgPath()][t.Name()]
}

func readDecl(d *ast.GenDecl, found map[string]source) {
	for _, spec := range d.Specs {
		switch spec := spec.(type) {
		case *ast.TypeSpec:
			s := found[spec.Name.Name]
			s.doc = plain(d.Doc)
			if t, ok := spec.Type.(*ast.StructType); ok {
				s.fields = map[string]string{}
				for _, f := range t.Fields.List {
					for _, name := range f.Names {
						s.fields[name.Name] = strings.TrimSpace(plain(f.Doc) + "\n" + plain(f.Comment))
					}
				}
			}
			found[spec.Name.Name] = s
		case *ast.ValueSpec:
			t, ok := spec.Type.(*ast.Ident)
			if d.Tok != token.CONST || !ok || len(spec.Values) != 1 {
				continue
			}
			if v, ok := spec.Values[0].(*ast.BasicLit); ok && v.Kind == token.STRING {
				value, _ := strconv.Unquote(v.Value)
				s := found[t.Name]
				s.values = append(s.values, constant{value, plain(spec.Comment)})
				found[t.Name] = s
			}
		}
	}
}

// plain returns the text of a comment with one line per paragraph.
func plain(c *ast.CommentGroup) string {
	p := comment.Printer{TextWidth: -1}
	return strings.TrimSpace(string(p.Text(new(comment.Parser).Parse(c.Text()))))
}

func jsDoc(indent, text string) string {
	if text == "" {
		return ""
	}
	const width = 90
	if !strings.Contains(text, "\n") && len(text) <= width {
		return indent + "/** " + text + " */\n"
	}
	p := comment.Printer{TextWidth: width}
	out := indent + "/**\n"
	for line := range strings.Lines(string(p.Text(new(comment.Parser).Parse(text)))) {
		out += strings.TrimRight(indent+" * "+line, " \n") + "\n"
	}
	return out + indent + " */\n"
}

func stripComments(text string) string {
	return regexp.MustCompile(`(?s)\s*(/\*\*.*?\*/|//[^\n]*)`).ReplaceAllString(text, "")
}

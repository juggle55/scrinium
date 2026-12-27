package mailsync

import (
	"testing"

	"github.com/emersion/go-imap/v2"
)

func TestAutomatic(t *testing.T) {
	report := &imap.BodyStructureMultiPart{Subtype: "REPORT"}
	for header, want := range map[string]bool{
		"":                                      false,
		"Auto-Submitted: no\r\n":                false,
		"Auto-Submitted: No (by hand)\r\n":      true, // nobody writes that
		"auto-submitted: auto-replied\r\n":      true,
		"Auto-Submitted: auto-generated; x\r\n": true,
		"Precedence: list\r\n":                  false,
		"Precedence: Bulk\r\n":                  true,
		"References: <a@x>\r\n <b@x>\r\nPrecedence: auto_reply\r\n": true,
		"nonsense\r\n": false,
	} {
		if got := automatic(readFields([]byte(header+"\r\n")), &imap.BodyStructureSinglePart{Type: "text", Subtype: "plain"}); got != want {
			t.Errorf("%q: %v", header, got)
		}
	}
	if !automatic(readFields(nil), report) || automatic(readFields(nil), nil) {
		t.Error("report about delivery")
	}
}

package mime

import (
	"net/url"
	"strings"
	"testing"
)

const (
	realSender = "Authentication-Results: mx.example.org; dkim=pass header.d=shop.test; dmarc=pass header.from=shop.test\r\nFrom: Shop <news@shop.test>\r\n"
	signedList = "DKIM-Signature: v=1; a=rsa-sha256; d=Shop.test; s=x;\r\n\th=From:To:List-Unsubscribe :\r\n\t List-Unsubscribe-Post; bh=x; b=x\r\n"
	oneClick   = "List-Unsubscribe-Post: List-Unsubscribe=One-Click\r\n"
	listLink   = "List-Unsubscribe: <https://shop.test/u?id=4711>\r\n"
)

func address(u *url.URL) string {
	if u == nil {
		return ""
	}
	return u.String()
}

func TestWaysToUnsubscribe(t *testing.T) {
	for _, c := range []struct{ name, header, page, mail string }{
		{"one address", listLink, "https://shop.test/u?id=4711", ""},
		{"both", "List-Unsubscribe: <mailto:off@shop.test>, <https://shop.test/u>\r\n", "https://shop.test/u", "off@shop.test"},
		{"folded, with spaces inside", "List-Unsubscribe:\r\n <https://shop.test/a\r\n  /b?c=\r\n\td>,\r\n <mailto:off@shop.test\r\n >\r\n", "https://shop.test/a/b?c=d", "off@shop.test"},
		{"comments", "List-Unsubscribe: (Use this <3) <https://shop.test/u> (Web), (or) <mailto:off@shop.test> (Mail)\r\n", "", "off@shop.test"},
		{"harmless comments", "List-Unsubscribe: (Use this) <https://shop.test/u> (Web)\r\n", "https://shop.test/u", ""},
		{"https before http", "List-Unsubscribe: <http://shop.test/a>, <https://shop.test/b>\r\n", "https://shop.test/b", ""},
		{"only http", "List-Unsubscribe: <http://shop.test/a>\r\n", "http://shop.test/a", ""},
		{"twice", "List-Unsubscribe: <https://shop.test/a>\r\nList-Unsubscribe: <mailto:off@shop.test>\r\n", "https://shop.test/a", "off@shop.test"},
		{"other letters", "List-Unsubscribe: <https://bücher.test/ä>\r\n", "https://xn--bcher-kva.test/%C3%A4", ""},
		{"capitals", "LIST-UNSUBSCRIBE: <HTTPS://Shop.Test/U>\r\n", "https://shop.test/U", ""},
		{"a place on the page", "List-Unsubscribe: <https://shop.test/u#off>\r\n", "https://shop.test/u", ""},

		{"nothing", "", "", ""},
		{"empty", "List-Unsubscribe: <>, <https:>, <https:///x>, <mailto:>\r\n", "", ""},
		{"without brackets", "List-Unsubscribe: https://shop.test/u\r\n", "", ""},
		{"an open bracket", "List-Unsubscribe: <https://shop.test/u\r\n", "", ""},
		{"other schemes", "List-Unsubscribe: <javascript:alert(1)>, <data:text/html,x>, <ftp://shop.test/u>, <file:///etc/passwd>\r\n", "", ""},
		{"a login", "List-Unsubscribe: <https://bank.test@evil.test/>\r\n", "", ""},
		{"no host name", "List-Unsubscribe: <https://a b..ü/>\r\n", "", ""},
		{"too long", "List-Unsubscribe: <https://shop.test/" + strings.Repeat("x", maxListURL) + ">\r\n", "", ""},
		{"no address for mail", "List-Unsubscribe: <mailto:nobody>, <mailto:%zz@shop.test>\r\n", "", ""},
	} {
		ways := Parse([]byte("From: news@shop.test\r\n" + c.header + "\r\nx")).Unsubscribe("mx.example.org")
		mail := ""
		if ways.Mail != nil {
			mail = ways.Mail.To
		}
		if got := address(ways.Page); got != c.page || mail != c.mail || ways.OneClick != nil || ways.NotReal || ways.NotSigned {
			t.Errorf("%s: page %q, mail %q, %+v", c.name, got, mail, ways)
		}
		if ways.None() != (c.page == "" && c.mail == "") {
			t.Errorf("%s: none is %v", c.name, ways.None())
		}
	}
}

func TestOneClick(t *testing.T) {
	const yes, no, notReal, notSigned = "yes", "no", "not real", "not signed"
	unsigned := strings.Replace(signedList, " List-Unsubscribe-Post", " Subject", 1)
	for _, c := range []struct{ name, header, want string }{
		{"everything is right", realSender + signedList + listLink + oneClick, yes},
		{"with mail", realSender + signedList + "List-Unsubscribe: <mailto:off@shop.test>, <https://shop.test/u?id=4711>\r\n" + oneClick, yes},
		{"other letters and spaces", realSender + signedList + listLink + "List-Unsubscribe-Post:   list-unsubscribe=one-click  \r\n", yes},
		{"signed by a service, too", strings.Replace(realSender, "dkim=pass", "dkim=pass header.d=service.test; dkim=pass", 1) + unsigned + strings.Replace(signedList, "Shop.test", "service.test", 1) + listLink + oneClick, yes},

		{"without the second header", realSender + signedList + listLink, no},
		{"another value", realSender + signedList + listLink + "List-Unsubscribe-Post: List-Unsubscribe=One-Click&buy=1\r\n", no},
		{"the second header twice", realSender + signedList + listLink + oneClick + oneClick, no},
		{"the first header twice", realSender + signedList + listLink + listLink + oneClick, no},
		{"two addresses", realSender + signedList + "List-Unsubscribe: <https://shop.test/a>, <https://shop.test/b>\r\n" + oneClick, no},
		{"http and https", realSender + signedList + "List-Unsubscribe: <https://shop.test/a>, <http://shop.test/a>\r\n" + oneClick, no},
		{"only http", realSender + signedList + "List-Unsubscribe: <http://shop.test/a>\r\n" + oneClick, no},
		{"only mail", realSender + signedList + "List-Unsubscribe: <mailto:off@shop.test>\r\n" + oneClick, no},

		{"checked by nobody", "From: news@shop.test\r\n" + signedList + listLink + oneClick, notReal},
		{"another server", strings.Replace(realSender, "mx.example.org", "mx.evil.test", 1) + signedList + listLink + oneClick, notReal},
		{"failed", strings.Replace(realSender, "dmarc=pass", "dmarc=fail", 1) + signedList + listLink + oneClick, notReal},

		{"no signature", realSender + listLink + oneClick, notSigned},
		{"not covered", realSender + unsigned + listLink + oneClick, notSigned},
		{"the wrong one could be valid", realSender + unsigned + signedList + listLink + oneClick, notSigned},
		{"the valid one is of another", realSender + strings.Replace(signedList, "Shop.test", "evil.test", 1) + listLink + oneClick, notSigned},
		{"the signature is not valid", strings.Replace(realSender, "dkim=pass", "dkim=fail", 1) + signedList + listLink + oneClick, notSigned},
	} {
		m := Parse([]byte(c.header + "\r\nx"))
		ways := m.Unsubscribe("mx.example.org")
		got := no
		switch {
		case ways.OneClick != nil:
			got = yes
			if address(ways.OneClick) != "https://shop.test/u?id=4711" {
				t.Errorf("%s: %s", c.name, ways.OneClick)
			}
		case ways.NotReal:
			got = notReal
		case ways.NotSigned:
			got = notSigned
		}
		if got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
		if ways.None() {
			t.Errorf("%s: there is no other way", c.name)
		}
		if m.Unsubscribe("").OneClick != nil {
			t.Errorf("%s: without a confirmed server", c.name)
		}
	}
}

func TestMailto(t *testing.T) {
	for link, want := range map[string]UnsubscribeMail{
		"off@shop.test":                     {To: "off@shop.test"},
		"off@shop.test?subject=unsubscribe": {To: "off@shop.test", Subject: "unsubscribe"},
		"off%2Bme@shop.test?Subject=a%20b+c&BODY=one%0D%0Atwo%0Athree":                                        {To: "off+me@shop.test", Subject: "a b+c", Text: "one\ntwo\nthree"},
		"off@shop.test,other@shop.test?cc=a@x.test&bcc=b@x.test&to=c@x.test&attach=/etc/passwd&from=d@x.test": {To: "off@shop.test"},
		"off@shop.test?subject=a%0D%0ABcc:%20b@x.test&subject&=&&body":                                        {To: "off@shop.test"},
		"off@shop.test?subject=%zz&body=%FF%E2%80%AEx":                                                        {To: "off@shop.test", Text: "x"},
		"off@shop.test?body=" + strings.Repeat("ä", 3000):                                                     {To: "off@shop.test", Text: strings.Repeat("ä", maxMailText)},
	} {
		if m := readMailto(link); m == nil || *m != want {
			t.Errorf("%.80s: %+v", link, m)
		}
	}
	if m := readMailto("off@shop.test?subject=a%0D%0ABcc:%20b@x.test"); m.Subject != "a  Bcc: b@x.test" {
		t.Errorf("a line break in the subject: %q", m.Subject)
	}
}

func TestListIsKnownAgain(t *testing.T) {
	for header, want := range map[string]string{
		"List-Id: Our \"best\" news <News.shop.test>\r\nFrom: a@shop.test\r\n": "list:news.shop.test",
		"List-Id: news.shop.test\r\nFrom: a@shop.test\r\n":                     "list:news.shop.test",
		"From: Shop <A@Shop.test>\r\n":                                         "from:a@shop.test",
		"List-Id: <a>\r\nList-Id: <b>\r\nFrom: a@shop.test\r\n":                "from:a@shop.test",
		"List-Id: <" + strings.Repeat("x", 400) + ">\r\nFrom: a@shop.test\r\n": "from:a@shop.test",
		"From: a@shop.test, b@shop.test\r\n":                                   "",
		"Subject: x\r\n":                                                       "",
	} {
		if got := Parse([]byte(header + "\r\nx")).List(); got != want {
			t.Errorf("%.60q: %q, want %q", header, got, want)
		}
	}
}

func TestHostNames(t *testing.T) {
	for address, want := range map[string][2]string{
		"https://shop.test/x":            {"shop.test", ""},
		"https://xn--bcher-kva.test:8/x": {"bücher.test", "xn--bcher-kva.test"},
		"https://192.0.2.1/":             {"192.0.2.1", ""},
	} {
		u, _ := url.Parse(address)
		if host, ascii := HostNames(u); host != want[0] || ascii != want[1] {
			t.Errorf("%s: %q %q", address, host, ascii)
		}
	}
}

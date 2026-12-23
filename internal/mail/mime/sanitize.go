package mime

import (
	"bufio"
	"bytes"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/microcosm-cc/bluemonday"
)

const maxRemoteImages = 500

// sanitizer cleans the HTML of one message.
type sanitizer struct {
	msg *Message
}

var (
	// Everything is allowed by name. Not on the list, on purpose: attributes
	// that load something (srcset, background, poster), <style> blocks, forms,
	// frames, SVG and anything that can run code.
	elements = strings.Fields(`a abbr acronym address article aside b bdi bdo big blockquote body br caption center
		cite code col colgroup dd del details dfn div dl dt em figcaption figure font footer h1 h2 h3 h4 h5 h6 header
		hr i img ins kbd li main mark nav ol p pre q s samp section small span strike strong sub summary sup table
		tbody td tfoot th thead time tr tt u ul var wbr`)
	attributes = strings.Fields(`align alt bgcolor border cellpadding cellspacing clear color colspan dir face height
		hspace lang noshade nowrap role rowspan size span start title type valign vspace width`)
	properties = strings.Fields(`background background-color border border-bottom border-bottom-color
		border-bottom-left-radius border-bottom-right-radius border-bottom-style border-bottom-width border-collapse
		border-color border-left border-left-color border-left-style border-left-width border-radius border-right
		border-right-color border-right-style border-right-width border-spacing border-style border-top
		border-top-color border-top-left-radius border-top-right-radius border-top-style border-top-width border-width
		box-shadow box-sizing caption-side clear color direction display float font font-family font-size font-style
		font-variant font-weight height letter-spacing line-height list-style list-style-type margin margin-bottom
		margin-left margin-right margin-top max-height max-width min-height min-width opacity outline overflow
		overflow-wrap padding padding-bottom padding-left padding-right padding-top table-layout text-align
		text-decoration text-decoration-color text-decoration-line text-indent text-overflow text-transform
		vertical-align visibility white-space width word-break word-spacing word-wrap`)

	attributeValue = regexp.MustCompile(`^[^<>]*$`)
	linkTarget     = regexp.MustCompile(`(?i)^\s*(https?|mailto|tel):`)
	inlineImage    = regexp.MustCompile(`^image/(gif|jpeg|png|webp);base64,[A-Za-z0-9+/=\s]*$`)

	cssFunction = regexp.MustCompile(`([a-z-]*)\(`)
	cssAllowed  = map[string]bool{"rgb": true, "rgba": true, "hsl": true, "hsla": true, "calc": true}
	// CSS escapes are only useful to hide something.
	escapedStyle = regexp.MustCompile(` style="[^"]*\\[^"]*"`)
)

func (s *sanitizer) sanitize(input string) string {
	p := bluemonday.NewPolicy()
	p.AllowElements(elements...)
	p.AllowNoAttrs().OnElements(elements...)
	p.AllowAttrs(attributes...).Matching(attributeValue).Globally()
	p.AllowAttrs("href").Matching(linkTarget).OnElements("a")
	p.AllowAttrs("src").OnElements("img")
	p.AllowStyles(properties...).MatchingHandler(safeStyle).Globally()
	p.RequireParseableURLs(true)
	p.AllowURLSchemes("http", "https", "mailto", "tel", "cid")
	p.AllowURLSchemeWithCustomPolicy("data", func(u *url.URL) bool {
		return u.RawQuery == "" && u.Fragment == "" && inlineImage.MatchString(u.Opaque)
	})
	p.AddTargetBlankToFullyQualifiedLinks(true)
	p.RequireNoReferrerOnLinks(true)
	p.RewriteSrc(s.rewriteImage)
	return escapedStyle.ReplaceAllString(p.Sanitize(input), "")
}

// safeStyle refuses CSS values that could load something. bluemonday passes
// them in lower case and without escapes.
func safeStyle(value string) bool {
	if strings.ContainsAny(value, `\@<>{}`) || strings.Contains(value, "/*") || strings.Contains(value, "//") {
		return false
	}
	for _, m := range cssFunction.FindAllStringSubmatch(value, -1) {
		if !cssAllowed[m[1]] {
			return false
		}
	}
	return true
}

// rewriteImage replaces the address of an image, see Message.HTML.
func (s *sanitizer) rewriteImage(u *url.URL) {
	switch u.Scheme {
	case "data":
	case "cid":
		id, err := url.PathUnescape(u.Opaque)
		*u = url.URL{Scheme: "missing", Opaque: "image"}
		for i := range s.msg.Parts {
			if part := &s.msg.Parts[i]; err == nil && id != "" && part.contentID == id {
				part.Inline = true
				*u = url.URL{Scheme: "part", Opaque: part.ID}
				return
			}
		}
	case "http", "https":
		address := u.String()
		index := -1
		for i, known := range s.msg.RemoteImages {
			if known == address {
				index = i
			}
		}
		if index < 0 {
			if len(s.msg.RemoteImages) >= maxRemoteImages {
				s.msg.Incomplete = true
				*u = url.URL{Scheme: "missing", Opaque: "image"}
				return
			}
			index = len(s.msg.RemoteImages)
			s.msg.RemoteImages = append(s.msg.RemoteImages, address)
		}
		*u = url.URL{Scheme: "remote", Opaque: strconv.Itoa(index)}
	default:
		*u = url.URL{Scheme: "missing", Opaque: "image"}
	}
}

var (
	lineEnd    = regexp.MustCompile(`(?i)<br\b[^>]*>|</(p|div|tr|li|h[1-6]|table|blockquote|pre)\s*>`)
	cellEnd    = regexp.MustCompile(`(?i)</t[dh]\s*>`)
	spaces     = regexp.MustCompile(`[ \t\r\x{a0}]+`)
	manyLines  = regexp.MustCompile(` ?\n[ \n]*\n ?`)
	onlyText   = bluemonday.StrictPolicy()
	lineMarker = "\uE000" // private use, cannot be confused with a line break of the source
)

// htmlToText gives a readable plain version. The result is text, not HTML.
func htmlToText(s string) string {
	s = strings.ReplaceAll(s, lineMarker, "")
	s = cellEnd.ReplaceAllString(lineEnd.ReplaceAllString(s, "$0"+lineMarker), "$0 ")
	s = html.UnescapeString(onlyText.Sanitize(s))
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\n", " "), lineMarker, "\n")
	s = spaces.ReplaceAllString(s, " ")
	s = strings.ReplaceAll(s, "\n ", "\n")
	return strings.TrimSpace(manyLines.ReplaceAllString(s, "\n\n"))
}

func detect(data []byte) string { return http.DetectContentType(data) }

func newReader(data []byte, end string) *bufio.Reader {
	return bufio.NewReader(io.MultiReader(bytes.NewReader(bytes.TrimRight(data, "\r\n")), strings.NewReader(end)))
}

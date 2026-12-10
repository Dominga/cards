package caldav

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
)

// Namespaces the server speaks in. A client may name them with any prefix.
const (
	nsDAV    = "DAV:"
	nsCalDAV = "urn:ietf:params:xml:ns:caldav"
	nsCTag   = "http://calendarserver.org/ns/"
	nsApple  = "http://apple.com/ns/ical/"
)

// ErrNotXML is returned for a body that is not the XML it should be.
var ErrNotXML = errors.New("the body is not XML")

// maxBody bounds what a client may send in a request of properties.
const maxBody = 1 << 20

// element is a node of the XML a client sends. The prefixes a client chooses
// are its own business: everything is read by its local name.
type element struct {
	name     string
	space    string
	attrs    map[string]string
	children []*element
	text     string
}

// node is what the decoder fills in; element is what the server works with.
type node struct {
	XMLName xml.Name
	Attrs   []xml.Attr `xml:",any,attr"`
	Nodes   []node     `xml:",any"`
	Text    string     `xml:",chardata"`
}

// readBody takes the body of a request, which is never large.
func readBody(r *http.Request) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxBody {
		return nil, errors.New("the body is too large")
	}
	return data, nil
}

// readXML parses a body.
func readXML(data []byte) (*element, error) {
	var root node
	if err := xml.Unmarshal(data, &root); err != nil || root.XMLName.Local == "" {
		return nil, ErrNotXML
	}
	return bend(root), nil
}

func bend(n node) *element {
	e := &element{name: n.XMLName.Local, space: n.XMLName.Space, text: n.Text, attrs: map[string]string{}}
	// A namespace is not an attribute of the element: it is where its name is.
	for _, a := range n.Attrs {
		if a.Name.Space == "xmlns" || (a.Name.Space == "" && a.Name.Local == "xmlns") {
			continue
		}
		e.attrs[a.Name.Local] = a.Value
	}
	for _, child := range n.Nodes {
		e.children = append(e.children, bend(child))
	}
	return e
}

// get returns the first child of that name, or nil. Nothing is asked of
// nothing: a missing element has no children and no attributes.
func (e *element) get(name string) *element {
	if e == nil {
		return nil
	}
	for _, child := range e.children {
		if child.name == name {
			return child
		}
	}
	return nil
}

// all returns every child of that name.
func (e *element) all(name string) []*element {
	var found []*element
	if e == nil {
		return found
	}
	for _, child := range e.children {
		if child.name == name {
			found = append(found, child)
		}
	}
	return found
}

// attr returns an attribute of the element, "" when it is not there.
func (e *element) attr(name string) string {
	if e == nil {
		return ""
	}
	return e.attrs[name]
}

// property is one property of a resource: its name, the namespace the client
// named it in, and the XML inside it.
type property struct {
	name  string
	space string
	inner string
}

// spaces keeps the properties that are not of DAV, by the namespace each one
// is in: most are of the calendar namespace, the change counter is of
// CalendarServer, and the color and the place are Apple's. A property that is
// not here is of DAV.
var spaces = map[string]string{
	"getctag": nsCTag, "calendar-color": nsApple, "calendar-order": nsApple,

	"calendar-data": nsCalDAV, "calendar-description": nsCalDAV, "calendar-home-set": nsCalDAV,
	"calendar-timezone": nsCalDAV, "calendar-user-address-set": nsCalDAV, "calendar-user-type": nsCalDAV,
	"supported-calendar-component-set": nsCalDAV, "supported-calendar-data": nsCalDAV,
	"max-resource-size": nsCalDAV, "min-date-time": nsCalDAV, "max-date-time": nsCalDAV,
	"max-instances": nsCalDAV, "max-attendees-per-instance": nsCalDAV, "schedule-tag": nsCalDAV,
	"schedule-inbox-URL": nsCalDAV, "schedule-outbox-URL": nsCalDAV,
}

// in tells the namespace a property is written in: the one the client asked
// it in, or, when the client named none, the one of the server.
func (p property) in() string {
	if p.space != "" {
		return p.space
	}
	if space, ok := spaces[p.name]; ok {
		return space
	}
	return nsDAV
}

// tags are the opening and the closing tag of a property. DAV and the calendar
// namespace have a prefix of their own on the root of an answer; a namespace
// the client brought is declared on the property itself.
func (p property) tags() (string, string) {
	switch space := p.in(); space {
	case nsDAV:
		return "<D:" + p.name + ">", "</D:" + p.name + ">"
	case nsCalDAV:
		return "<C:" + p.name + ">", "</C:" + p.name + ">"
	default:
		return `<p:` + p.name + ` xmlns:p="` + escape(space) + `">`, `</p:` + p.name + `>`
	}
}

// answer is one resource of a multistatus answer.
type answer struct {
	href string
	// found are the properties the resource has; missing the names of those
	// asked for that it does not have; refused the names of those a change
	// asked for and was not given.
	found   []property
	missing []property
	refused []property
	// bare leaves the found properties empty, as a list of names asks for.
	bare bool
	// status is set when there are no properties to speak of, as for a resource that is not there.
	status int
}

// multistatus answers a request for properties with 207 and every resource in
// its own response. brief says that the answers leave out what is missing
// because the client asked for that (RFC 7240), which the header names back.
func multistatus(w http.ResponseWriter, answers []answer, brief bool) {
	if brief {
		w.Header().Set("Preference-Applied", "return=minimal")
	}
	var buf bytes.Buffer
	buf.WriteString(`<?xml version="1.0" encoding="utf-8"?>` + "\r\n")
	buf.WriteString(`<D:multistatus xmlns:D="DAV:" xmlns:C="` + nsCalDAV + `">`)
	for _, a := range answers {
		buf.WriteString(`<D:response><D:href>`)
		escapeTo(&buf, a.href)
		buf.WriteString(`</D:href>`)
		if a.status != 0 {
			fmt.Fprintf(&buf, `<D:status>HTTP/1.1 %d %s</D:status>`, a.status, http.StatusText(a.status))
		} else {
			propstat(&buf, a.found, http.StatusOK, a.bare, "")
			propstat(&buf, a.missing, http.StatusNotFound, false, "")
			propstat(&buf, a.refused, http.StatusForbidden, true, protected)
		}
		buf.WriteString(`</D:response>`)
	}
	buf.WriteString(`</D:multistatus>`)

	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusMultiStatus)
	_, _ = w.Write(buf.Bytes())
}

// protected is the error that goes with the properties a change of properties
// asked for and did not get (RFC 4918, 16.12).
const protected = `<D:error><D:cannot-modify-protected-property/></D:error>`

// propstat writes one propstat of the properties, when there are any. why is
// the error that explains the status, when there is one.
func propstat(buf *bytes.Buffer, properties []property, status int, bare bool, why string) {
	if len(properties) == 0 {
		return
	}
	buf.WriteString(`<D:propstat><D:prop>`)
	for _, p := range properties {
		open, close := p.tags()
		buf.WriteString(open)
		if !bare {
			buf.WriteString(p.inner)
		}
		buf.WriteString(close)
	}
	fmt.Fprintf(buf, `</D:prop><D:status>HTTP/1.1 %d %s</D:status>%s</D:propstat>`, status, http.StatusText(status), why)
}

// escape is a text inside an element of XML.
func escape(s string) string {
	var buf bytes.Buffer
	escapeTo(&buf, s)
	return buf.String()
}

// escapeTo writes a text into XML. The newlines of a calendar object stay as
// they are, so that a client reads the object back line by line; a carriage
// return is written as a reference, as a parser would take it for a line ending.
func escapeTo(buf *bytes.Buffer, s string) {
	for {
		i := strings.IndexAny(s, "&<>\r")
		if i < 0 {
			buf.WriteString(s)
			return
		}
		buf.WriteString(s[:i])
		switch s[i] {
		case '&':
			buf.WriteString("&amp;")
		case '<':
			buf.WriteString("&lt;")
		case '>':
			buf.WriteString("&gt;")
		default:
			buf.WriteString("&#xD;")
		}
		s = s[i+1:]
	}
}

// byName puts the properties of a multistatus answer in the order of their
// names, so that the same question always gets the same answer.
func byName(properties []property) {
	sort.Slice(properties, func(i, j int) bool {
		if properties[i].name != properties[j].name {
			return properties[i].name < properties[j].name
		}
		return properties[i].space < properties[j].space
	})
}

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
	for _, a := range n.Attrs {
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

// inCalDAV are the properties of the calendar namespace; the rest are of DAV.
var inCalDAV = map[string]bool{
	"calendar-data": true, "calendar-description": true, "calendar-color": true,
	"calendar-home-set": true, "calendar-timezone": true, "calendar-user-address-set": true,
	"supported-calendar-component-set": true, "supported-calendar-data": true, "supported-report-set": true,
	"getctag": true, "max-resource-size": true, "min-date-time": true, "max-date-time": true,
	"max-instances": true, "max-attendees-per-instance": true, "schedule-tag": true,
}

// open is the opening tag of a property. A property the client asked for in
// a namespace of its own is answered in that namespace.
func (p property) open() string {
	switch p.space {
	case nsDAV:
		return "<D:" + p.name + ">"
	case nsCalDAV, "":
		if inCalDAV[p.name] {
			return "<C:" + p.name + ">"
		}
		return "<D:" + p.name + ">"
	}
	return `<p:` + p.name + ` xmlns:p="` + escape(p.space) + `">`
}

func (p property) close() string {
	switch p.space {
	case nsDAV:
		return "</D:" + p.name + ">"
	case nsCalDAV, "":
		if inCalDAV[p.name] {
			return "</C:" + p.name + ">"
		}
		return "</D:" + p.name + ">"
	}
	return "</p:" + p.name + ">"
}

// answer is one resource of a multistatus answer.
type answer struct {
	href string
	// found are the properties the resource has; missing the names of those
	// asked for that it does not have.
	found   []property
	missing []property
	// bare leaves the found properties empty, as a list of names asks for.
	bare bool
	// status is set when there are no properties to speak of, as for a resource that is not there.
	status int
}

// multistatus answers a request for properties with 207 and every resource in its own response.
func multistatus(w http.ResponseWriter, answers []answer) {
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
			propstat(&buf, a.found, http.StatusOK, a.bare)
			propstat(&buf, a.missing, http.StatusNotFound, false)
		}
		buf.WriteString(`</D:response>`)
	}
	buf.WriteString(`</D:multistatus>`)

	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusMultiStatus)
	_, _ = w.Write(buf.Bytes())
}

// propstat writes one propstat of the properties, when there are any.
func propstat(buf *bytes.Buffer, properties []property, status int, bare bool) {
	if len(properties) == 0 {
		return
	}
	buf.WriteString(`<D:propstat><D:prop>`)
	for _, p := range properties {
		buf.WriteString(p.open())
		if !bare {
			buf.WriteString(p.inner)
		}
		buf.WriteString(p.close())
	}
	fmt.Fprintf(buf, `</D:prop><D:status>HTTP/1.1 %d %s</D:status></D:propstat>`, status, http.StatusText(status))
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

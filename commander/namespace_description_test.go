package commander

import (
	"strings"
	"testing"
)

func TestNamespaceDescriptionRecords(t *testing.T) {
	raw := "bind  '#c' /dev\n" +
		"bind -bc '/work/a b''s' /dev\n" +
		"mount -aC /srv/boot /dev 'selected tree'\n" +
		"mount '#|/data' /n/private\n" +
		"mount /elsewhere/service /n/unknown\n" +
		"cd '/usr/glenda/work dir'\n"
	description := parseNamespaceDescription(raw)
	if description.Raw != raw || len(description.Records) != 6 {
		t.Fatalf("raw source or record count changed: %+v", description)
	}
	want := []namespaceRecord{
		{Kind: "bind", Source: "#c", Target: "/dev"},
		{Kind: "bind", Flags: "bc", Source: "/work/a b's", Target: "/dev"},
		{Kind: "mount", Flags: "aC", Source: "/srv/boot", Target: "/dev", Spec: "selected tree", Channel: "named service path"},
		{Kind: "mount", Source: "#|/data", Target: "/n/private", Channel: "unnamed pipe channel"},
		{Kind: "mount", Source: "/elsewhere/service", Target: "/n/unknown", Channel: "channel type unknown"},
		{Kind: "cd", Target: "/usr/glenda/work dir"},
	}
	lines := strings.Split(raw, "\n")
	for i, record := range description.Records {
		want[i].Line, want[i].Raw = i+1, lines[i]
		if record != want[i] {
			t.Errorf("record %d = %+v, want %+v", i+1, record, want[i])
		}
	}
	topology := description.topology()
	last := -1
	for _, label := range []string{"Path access and resolution are unverified.", "bind · replace", "bind · before (-bc)", "mount · after (-aC)", "named service path", "Tree selected tree", "unnamed pipe channel", "Working directory"} {
		pos := strings.Index(topology, label)
		if pos <= last {
			t.Fatalf("missing or out-of-order %q in %q", label, topology)
		}
		last = pos
	}
}

func TestNamespaceDescriptionDiagnostics(t *testing.T) {
	raw := "future /from /to\n\nbind -Z /from /to\nmount -ab /srv/name /to\nbind /from\ncd '/unclosed\ncd /valid"
	description := parseNamespaceDescription(raw)
	want := []string{
		"unrecognized record", "", "unknown mount or bind flags",
		"before and after flags conflict", "invalid number of operands", "unterminated Plan 9 quote", "",
	}
	if description.Raw != raw || len(description.Records) != len(want) {
		t.Fatalf("lost raw text or records: %+v", description)
	}
	for i, record := range description.Records {
		if record.Diagnostic != want[i] {
			t.Errorf("diagnostic on line %d = %q, want %q", record.Line, record.Diagnostic, want[i])
		}
	}
	if got := description.Records[6].Target; got != "/valid" {
		t.Errorf("valid record following malformed line has target %q", got)
	}
	topology := description.topology()
	if !strings.Contains(topology, "future /from /to") || !strings.Contains(topology, "6  unterminated Plan 9 quote") {
		t.Fatalf("topology omitted the malformed or unknown record: %s", topology)
	}
	empty := parseNamespaceDescription("")
	if empty.Raw != "" || len(empty.Records) != 0 || !strings.Contains(empty.topology(), "No namespace records.") {
		t.Fatalf("empty description = %+v", empty)
	}
}

func TestNamespaceWordsPlan9Quotes(t *testing.T) {
	record := parseNamespaceRecord(1, "mount\t'#s/'svc '/to ''x''' ''")
	if record.Diagnostic != "" || record.Source != "#s/svc" || record.Target != "/to 'x'" || record.Spec != "" {
		t.Fatalf("quoted and adjacent words = %+v", record)
	}
}

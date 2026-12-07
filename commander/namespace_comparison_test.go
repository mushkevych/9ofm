package commander

import (
	"slices"
	"strings"
	"testing"
)

func TestCompareNamespaceDescriptions(t *testing.T) {
	current := parseNamespaceDescription("bind /base /dev\nbind -b /front /dev\nmount -a /srv/test /n/test\nbind /old /old\nfuture exact text\ncd /a\n")
	selected := parseNamespaceDescription("bind -b /front /dev\nbind /base /dev\nmount -ac /srv/test /n/test\nfuture other text\nbind /new /new\ncd /b\n")
	output := compareNamespaceDescriptions(current, selected)
	for _, expected := range []string{
		"Current: /a\nSelected: /b",
		"Reordered 1 → 2: bind /base /dev",
		"Reordered 2 → 1: bind -b /front /dev",
		"Changed 3 → 3",
		"Selected: mount -ac /srv/test /n/test",
		"Removed 4: bind /old /old",
		"Removed 5: future exact text",
		"Added 4: future other text",
		"Added 5: bind /new /new",
		"Some records could not be parsed",
	} {
		if !strings.Contains(output, expected) {
			t.Errorf("comparison omitted %q:\n%s", expected, output)
		}
	}
}

func TestCompareNamespaceDescriptionsInsertionAndCWD(t *testing.T) {
	base := parseNamespaceDescription("bind /dev /dev\nbind -ac '#c' /dev\ncd /a\n")
	cwdOnly := parseNamespaceDescription("bind  /dev /dev\nbind -ca '#c' /dev\ncd /b\n")
	diff := compareNamespaceDescriptions(base, cwdOnly)
	if !strings.Contains(diff, "Current: /a\nSelected: /b") || !strings.Contains(diff, "No recorded operation changes.") {
		t.Fatalf("CWD-only comparison = %s", diff)
	}
	withInsertion := parseNamespaceDescription("bind /new /new\nbind /dev /dev\nbind -ac '#c' /dev\ncd /a\n")
	diff = compareNamespaceDescriptions(base, withInsertion)
	if !strings.Contains(diff, "Added 1") || strings.Contains(diff, "Reordered") {
		t.Fatalf("insertion reported as reordering: %s", diff)
	}
}

func TestNamespaceSimilarityGroups(t *testing.T) {
	var fingerprints []string
	for _, raw := range []string{
		"bind /base /dev\nbind -ac '#c' /dev\ncd /a",
		"bind /base /dev\nbind -ca #c /dev\ncd /b",
		"bind -ac '#c' /dev\nbind /base /dev\ncd /a",
		"bind /base /dev\nbind -bc '#c' /dev\ncd /a",
		"future raw operand\ncd /a",
		"future raw operand\ncd /b",
		"future other operand\ncd /a",
		"",
		"",
		"cd /a",
		"cd /b",
	} {
		fingerprints = append(fingerprints, namespaceFingerprint(parseNamespaceDescription(raw)))
	}
	want := []int{1, 1, 0, 0, 2, 2, 0, 0, 0, 3, 3}
	if result := namespaceSimilarityGroups(fingerprints); !slices.Equal(result, want) {
		t.Fatalf("group IDs = %v, want %v", result, want)
	}
}

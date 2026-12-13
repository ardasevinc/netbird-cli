package mutation

import (
	"reflect"
	"testing"
)

// Reported against a live server: a policy create succeeded but its
// read-back expands group IDs into objects and omits empty port_ranges.
func TestSemanticContainsPolicyReadBackShape(t *testing.T) {
	intended := `{"name":"web to db","enabled":true,"rules":[{"name":"pg","action":"accept","protocol":"tcp","bidirectional":false,"sources":["g1"],"destinations":["g2"],"ports":["5432"],"port_ranges":[]}]}`
	actual := `{"id":"p1","name":"web to db","enabled":true,"description":"","source_posture_checks":null,"rules":[{"id":"p1","name":"pg","action":"accept","protocol":"tcp","bidirectional":false,"sources":[{"id":"g1","name":"web","peers_count":2}],"destinations":[{"id":"g2","name":"db","peers_count":1}],"ports":["5432"]}]}`
	ok, err := SemanticContains([]byte(actual), []byte(intended))
	if err != nil || !ok {
		t.Fatalf("contains = %v, %v", ok, err)
	}
}

func TestSemanticContainsStillCatchesRealDifferences(t *testing.T) {
	actual := `{"rules":[{"sources":[{"id":"g1"}],"ports":["5432"],"port_ranges":[{"start":1,"end":2}]}],"enabled":true}`
	for name, want := range map[string]string{
		"other group":      `{"rules":[{"sources":["g9"]}]}`,
		"other port":       `{"rules":[{"ports":["5433"]}]}`,
		"empty vs present": `{"rules":[{"port_ranges":[]}]}`,
		"false vs true":    `{"enabled":false}`,
		"missing group":    `{"rules":[{"sources":["g1","g2"]}]}`,
	} {
		diffs, err := Differences([]byte(actual), []byte(want), 5)
		if err != nil || len(diffs) == 0 {
			t.Errorf("%s: expected a difference, got %v %v", name, diffs, err)
		}
	}
}

func TestSemanticIDListsAreSets(t *testing.T) {
	ok, err := SemanticEqual([]byte(`{"peers":[{"id":"a","name":"x"},{"id":"b","name":"y"}],"groups":["g2","g1"]}`), []byte(`{"peers":[{"id":"b","name":"y"},{"id":"a","name":"x"}],"groups":["g1","g2"]}`))
	if err != nil || !ok {
		t.Fatalf("reordered ID sets compared unequal: %v %v", ok, err)
	}
	ok, _ = SemanticEqual([]byte(`{"nameservers":[{"ip":"1.1.1.1"},{"ip":"8.8.8.8"}]}`), []byte(`{"nameservers":[{"ip":"8.8.8.8"},{"ip":"1.1.1.1"}]}`))
	if ok {
		t.Fatal("order of objects without ids must still matter")
	}
}

func TestSemanticEqualTreatsAbsentAsZero(t *testing.T) {
	ok, err := SemanticEqual([]byte(`{"name":"a","port_ranges":[],"description":"","enabled":false}`), []byte(`{"name":"a"}`))
	if err != nil || !ok {
		t.Fatalf("absent and zero compared unequal: %v %v", ok, err)
	}
	ok, _ = SemanticEqual([]byte(`{"name":"a","enabled":true}`), []byte(`{"name":"a"}`))
	if ok {
		t.Fatal("a non-zero field missing on one side must differ")
	}
}

func TestDifferencesNamesPaths(t *testing.T) {
	diffs, err := Differences([]byte(`{"rules":[{"ports":["80"]}],"name":"a"}`), []byte(`{"rules":[{"ports":["443"]}],"name":"b"}`), 5)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"name", "rules[0].ports[443]"}; !reflect.DeepEqual(diffs, want) {
		t.Fatalf("diffs = %v, want %v", diffs, want)
	}
}

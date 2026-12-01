package journal

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseTags(t *testing.T) {
	if got, want := ParseTags(" #Commute, reading,READING ,, "), []string{"commute", "reading"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	var many []string
	for i := 0; i < 21; i++ {
		many = append(many, "t"+strings.Repeat("x", i))
	}
	if got := ParseTags(strings.Join(many, ",")); len(got) != MaxTags {
		t.Errorf("len = %d, want %d", len(got), MaxTags)
	}
	if got := ParseTags(strings.Repeat("a", 45)); len(got) != 1 || len([]rune(got[0])) != MaxTagRunes {
		t.Errorf("got %v", got)
	}
}

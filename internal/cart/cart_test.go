package cart

import (
	"strconv"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	for _, s := range []string{"1,1", "0", "-1", "1.5", "3,", "abc", "01", "9007199254740992"} {
		if _, err := Parse(s); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
	var parts []string
	for i := 1; i <= 121; i++ {
		parts = append(parts, strconv.Itoa(i))
	}
	if _, err := Parse(strings.Join(parts, ",")); err == nil {
		t.Fatal("oversized cart")
	}
	ids, err := Parse("42,6")
	if err != nil || len(ids) != 2 || ids[0] != 42 || ids[1] != 6 {
		t.Fatal(ids, err)
	}
}

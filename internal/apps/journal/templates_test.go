package journal_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/iliafrenkel/on-suite/internal/apps/journal"
	"github.com/iliafrenkel/on-suite/internal/platform/auth"
)

func TestTemplateInputParse(t *testing.T) {
	bad := func(in journal.TemplateInput, field, msg string) {
		t.Helper()
		_, err := in.Parse()
		var ve *journal.ValidationError
		if !errors.As(err, &ve) {
			t.Fatalf("%+v: err = %v, want ValidationError", in, err)
		}
		if ve.Fields[field] != msg {
			t.Errorf("%+v: %s error = %q, want %q", in, field, ve.Fields[field], msg)
		}
	}
	bad(journal.TemplateInput{Name: "  ", Body: "x"}, "name", "Give the template a name.")
	bad(journal.TemplateInput{Name: strings.Repeat("é", 81), Body: "x"}, "name", "Keep the name to 80 characters or fewer.")
	bad(journal.TemplateInput{Name: "A", Body: " \n "}, "body", "Write the template's text.")
	bad(journal.TemplateInput{Name: "A", Body: strings.Repeat("é", 10001)}, "body", "Keep the template to 10000 characters or fewer.")

	got, err := journal.TemplateInput{Name: "  Evening  ", Body: "## A\r\n\r\n\r\n## B\n  ", Tags: "#Work, work, home"}.Parse()
	if err != nil {
		t.Fatal(err)
	}
	want := journal.TemplateFields{Name: "Evening", Body: "## A\n\n\n## B", Tags: []string{"work", "home"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Parse = %+v, want %+v", got, want)
	}
	if _, err := (journal.TemplateInput{Name: strings.Repeat("é", 80), Body: strings.Repeat("é", 10000)}).Parse(); err != nil {
		t.Errorf("limits are inclusive, got %v", err)
	}
}

func TestTemplateCRUD(t *testing.T) {
	st, alice, bob := newStore(t)
	ctx := context.Background()
	t0 := at(2026, 12, 1, 3)
	pin(st, t0)

	b, err := st.CreateTemplate(ctx, alice, journal.TemplateFields{Name: "Banana", Body: "b body"})
	if err != nil {
		t.Fatal(err)
	}
	a, err := st.CreateTemplate(ctx, alice, journal.TemplateFields{Name: "apple", Body: "a body", Tags: []string{"x", "y z"}})
	if err != nil {
		t.Fatal(err)
	}
	theirs, err := st.CreateTemplate(ctx, bob, journal.TemplateFields{Name: "Bobs", Body: "bob body", Tags: []string{"bob"}})
	if err != nil {
		t.Fatal(err)
	}

	list, err := st.ListTemplates(ctx, alice)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != a.ID || list[1].ID != b.ID {
		t.Fatalf("list = %+v, want apple then Banana", list)
	}
	if !reflect.DeepEqual(list[0].Tags, []string{"x", "y z"}) || len(list[1].Tags) != 0 {
		t.Errorf("tags = %v, %v", list[0].Tags, list[1].Tags)
	}
	if list[0].UserID != alice || !list[0].CreatedAt.Equal(t0) || !list[0].UpdatedAt.Equal(t0) {
		t.Errorf("row = %+v", list[0])
	}

	t1 := t0.Add(time.Hour)
	pin(st, t1)
	up, err := st.UpdateTemplate(ctx, alice, a.ID, journal.TemplateFields{Name: "Zed", Body: "new", Tags: []string{"q"}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := st.Template(ctx, alice, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Zed" || got.Body != "new" || !reflect.DeepEqual(got.Tags, []string{"q"}) ||
		!got.UpdatedAt.Equal(t1) || !got.CreatedAt.Equal(t0) || !reflect.DeepEqual(up, got) {
		t.Errorf("after update = %+v (returned %+v)", got, up)
	}

	// Somebody else's template is not there.
	if _, err := st.Template(ctx, alice, theirs.ID); !errors.Is(err, journal.ErrNotFound) {
		t.Errorf("Template foreign = %v", err)
	}
	if _, err := st.UpdateTemplate(ctx, alice, theirs.ID, journal.TemplateFields{Name: "Hacked", Body: "x"}); !errors.Is(err, journal.ErrNotFound) {
		t.Errorf("UpdateTemplate foreign = %v", err)
	}
	if err := st.DeleteTemplate(ctx, alice, theirs.ID); !errors.Is(err, journal.ErrNotFound) {
		t.Errorf("DeleteTemplate foreign = %v", err)
	}
	if err := st.DeleteTemplate(ctx, alice, 9999); !errors.Is(err, journal.ErrNotFound) {
		t.Errorf("DeleteTemplate missing = %v", err)
	}
	still, err := st.Template(ctx, bob, theirs.ID)
	if err != nil || still.Name != "Bobs" || still.Body != "bob body" || !reflect.DeepEqual(still.Tags, []string{"bob"}) {
		t.Errorf("bob's row = %+v, %v", still, err)
	}

	if err := st.DeleteTemplate(ctx, alice, b.ID); err != nil {
		t.Fatal(err)
	}
	list, _ = st.ListTemplates(ctx, alice)
	if len(list) != 1 || list[0].ID != a.ID {
		t.Errorf("after delete = %+v", list)
	}
	if err := st.DeleteTemplate(ctx, alice, b.ID); !errors.Is(err, journal.ErrNotFound) {
		t.Errorf("second delete = %v", err)
	}
}

// Saving a template with no tags clears the tags it had (#664).
func TestUpdateTemplateClearsTags(t *testing.T) {
	st, alice, _ := newStore(t)
	ctx := context.Background()
	pin(st, at(2026, 12, 1, 3))
	tpl, err := st.CreateTemplate(ctx, alice, journal.TemplateFields{Name: "A", Body: "b", Tags: []string{"x", "y"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpdateTemplate(ctx, alice, tpl.ID, journal.TemplateFields{Name: "A", Body: "b"}); err != nil {
		t.Fatal(err)
	}
	got, err := st.Template(ctx, alice, tpl.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Tags) != 0 {
		t.Errorf("tags = %q, want none", got.Tags)
	}
}

// Deleting a user removes their templates and leaves everyone else's (#664).
func TestDeleteUserRemovesTemplates(t *testing.T) {
	st, handle, alice, bob := newStoreDB(t)
	ctx := context.Background()
	pin(st, at(2026, 12, 1, 3))
	for _, u := range []int64{bob, bob, alice} {
		if _, err := st.CreateTemplate(ctx, u, journal.TemplateFields{Name: "T", Body: "b"}); err != nil {
			t.Fatal(err)
		}
	}
	// Bob, not Alice: the last admin can't be deleted.
	if err := auth.NewStore(handle).DeleteUser(ctx, bob); err != nil {
		t.Fatal(err)
	}
	count := func(u int64) int {
		var n int
		if err := handle.QueryRowContext(ctx, `SELECT count(*) FROM journal_templates WHERE user_id = ?`, u).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count(bob); n != 0 {
		t.Errorf("bob's templates = %d, want 0", n)
	}
	if n := count(alice); n != 1 {
		t.Errorf("alice's templates = %d, want 1", n)
	}
}

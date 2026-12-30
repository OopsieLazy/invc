package store

import (
	"errors"
	"testing"
)

func TestM34CustomFieldsTagsSearchAndRedo(t *testing.T) {
	db, ctx := openTestDB(t)
	a, _ := db.AddItem(ctx, Item{Name: "Reel holder", Bin: 1101, Qty: 1})
	b, _ := db.AddItem(ctx, Item{Name: "Spool", Bin: 1102, Qty: 3})

	if err := db.SetCustomField(ctx, "Material", "Material"); err != nil {
		t.Fatalf("define material: %v", err)
	}
	if err := db.SetCustomField(ctx, "bad key!", "Nope"); err == nil {
		t.Fatal("invalid key should fail")
	}
	if err := db.SetCustomField(ctx, "material", "   "); err == nil {
		t.Fatal("blank label should fail")
	}
	fields, err := db.CustomFields(ctx)
	if err != nil || len(fields) != 1 || fields[0].Key != "material" || fields[0].Label != "Material" {
		t.Fatalf("custom fields = %+v err=%v", fields, err)
	}
	if err := db.SetItemField(ctx, a.CID, "material", "PLA"); err != nil {
		t.Fatal(err)
	}
	if err := db.SetItemField(ctx, a.CID, "unknown", "x"); err == nil {
		t.Fatal("unknown field set should fail")
	}
	iv, err := db.ItemFields(ctx, a.CID)
	if err != nil || len(iv) != 1 || iv[0].Key != "material" || iv[0].Label != "Material" || iv[0].Value != "PLA" {
		t.Fatalf("item fields = %+v err=%v", iv, err)
	}
	// Field value and label are folded into the search haystack.
	for _, q := range []string{"PLA", "Material"} {
		page, err := db.Items(ctx, ItemQuery{Search: q, Limit: 10})
		if err != nil || len(page.Rows) != 1 || page.Rows[0].CID != a.CID {
			t.Fatalf("search %q = %+v err=%v", q, page.Rows, err)
		}
	}
	// Rename label -> reindex; undo/redo both directions.
	if err := db.SetCustomField(ctx, "material", "Filament"); err != nil {
		t.Fatal(err)
	}
	if page, _ := db.Items(ctx, ItemQuery{Search: "Filament"}); len(page.Rows) != 1 {
		t.Fatalf("renamed label search = %+v", page.Rows)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if page, _ := db.Items(ctx, ItemQuery{Search: "Filament"}); len(page.Rows) != 0 {
		t.Fatalf("undo field label rename search = %+v", page.Rows)
	}
	if _, err := db.Redo(ctx); err != nil {
		t.Fatal(err)
	}
	if page, _ := db.Items(ctx, ItemQuery{Search: "Filament"}); len(page.Rows) != 1 {
		t.Fatalf("redo field label rename search = %+v", page.Rows)
	}
	// Clear value -> undo -> redo -> undo restore.
	if err := db.SetItemField(ctx, a.CID, "material", ""); err != nil {
		t.Fatal(err)
	}
	if page, _ := db.Items(ctx, ItemQuery{Search: "PLA"}); len(page.Rows) != 0 {
		t.Fatalf("cleared field still found: %+v", page.Rows)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if page, _ := db.Items(ctx, ItemQuery{Search: "PLA"}); len(page.Rows) != 1 {
		t.Fatalf("undo clear field search = %+v", page.Rows)
	}
	if _, err := db.Redo(ctx); err != nil {
		t.Fatal(err)
	}
	if page, _ := db.Items(ctx, ItemQuery{Search: "PLA"}); len(page.Rows) != 0 {
		t.Fatalf("redo clear field search = %+v", page.Rows)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}

	// Tags: normalized, unique, searchable, undo/redo.
	if err := db.AddTag(ctx, a.CID, "#Needs-Review"); err != nil {
		t.Fatal(err)
	}
	if err := db.AddTag(ctx, a.CID, "needs-review"); err == nil {
		t.Fatal("duplicate tag should fail")
	}
	if err := db.AddTag(ctx, b.CID, "has space"); err == nil {
		t.Fatal("tag with space should fail")
	}
	tags, err := db.Tags(ctx, a.CID)
	if err != nil || len(tags) != 1 || tags[0] != "needs-review" {
		t.Fatalf("tags = %+v err=%v", tags, err)
	}
	if page, _ := db.Items(ctx, ItemQuery{Search: "needs-review"}); len(page.Rows) != 1 || page.Rows[0].CID != a.CID {
		t.Fatalf("tag search = %+v", page.Rows)
	}
	if err := db.RemoveTag(ctx, a.CID, "needs-review"); err != nil {
		t.Fatal(err)
	}
	if page, _ := db.Items(ctx, ItemQuery{Search: "needs-review"}); len(page.Rows) != 0 {
		t.Fatalf("removed tag still found: %+v", page.Rows)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if page, _ := db.Items(ctx, ItemQuery{Search: "needs-review"}); len(page.Rows) != 1 {
		t.Fatalf("undo tag remove search = %+v", page.Rows)
	}
	if _, err := db.Redo(ctx); err != nil {
		t.Fatal(err)
	}
	if page, _ := db.Items(ctx, ItemQuery{Search: "needs-review"}); len(page.Rows) != 0 {
		t.Fatalf("redo tag remove search = %+v", page.Rows)
	}
	if _, err := db.Undo(ctx); err != nil { // restore tag
		t.Fatal(err)
	}
	// Delete item then undo: field and tag survive and remain searchable.
	if err := db.DeleteItem(ctx, a.CID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if page, _ := db.Items(ctx, ItemQuery{Search: "needs-review"}); len(page.Rows) != 1 {
		t.Fatalf("undo delete lost tag search: %+v", page.Rows)
	}
	if page, _ := db.Items(ctx, ItemQuery{Search: "PLA"}); len(page.Rows) != 1 {
		t.Fatalf("undo delete lost field search: %+v", page.Rows)
	}
	if _, err := db.Tags(ctx, 9999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing item tags err=%v", err)
	}
	if _, err := db.ItemFields(ctx, 9999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing item fields err=%v", err)
	}
}

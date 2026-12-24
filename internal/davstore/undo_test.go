package davstore

import "testing"

func TestTrashIsLimited(t *testing.T) {
	tr := trash{deleted: map[string]deletedObject{}}
	other := tr.add(deletedObject{userID: 2})
	first := tr.add(deletedObject{userID: 1})
	for range undoMax {
		tr.add(deletedObject{userID: 1})
	}
	if _, ok := tr.get(1, first); ok || len(tr.deleted) != undoMax+1 {
		t.Errorf("%d entries", len(tr.deleted))
	}
	old := tr.deleted[other]
	old.at = old.at.Add(-undoTime)
	tr.deleted[other] = old
	if _, ok := tr.get(2, other); ok {
		t.Error("an old entry still works")
	}
	tr.add(deletedObject{userID: 1})
	if _, ok := tr.deleted[other]; ok {
		t.Error("an old entry stays in memory")
	}
}

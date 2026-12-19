package session

import (
	"os"
	"testing"
	"time"

	"github.com/elmissouri16/snow-core/pkg/protocol"
)

func TestListPageCoversEveryProjectNewestFirst(t *testing.T) {
	index := NewFileIndex(t.TempDir())
	var want []string
	for i := range 5 {
		store, err := index.Create(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		message := protocol.Message{ID: "m", Role: protocol.RoleUser, Content: []protocol.ContentBlock{{Type: protocol.BlockText, Text: "hello"}}}
		if err := store.Append(Entry{Type: EntryMessage, ID: message.ID, Message: &message}); err != nil {
			t.Fatal(err)
		}
		id, path := store.ID(), store.Path()
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
		updated := time.Now().Add(time.Duration(i) * time.Minute)
		if err := os.Chtimes(path, updated, updated); err != nil {
			t.Fatal(err)
		}
		want = append([]string{id}, want...)
	}
	var got []string
	for offset := 0; ; {
		infos, next, err := index.ListPage(offset, 2)
		if err != nil || len(infos) > 2 {
			t.Fatalf("page at %d: %d sessions, %v", offset, len(infos), err)
		}
		for _, info := range infos {
			got = append(got, info.ID)
		}
		if next == 0 {
			break
		}
		offset = next
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

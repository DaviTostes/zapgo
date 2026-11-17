package conversation

import (
	"testing"

	"github.com/davitostes/zapgo/internal/store"
)

func TestBubbleSenderFallbacks(t *testing.T) {
	cases := []struct {
		message store.Message
		want    string
	}{
		{store.Message{SenderName: "Ana"}, "Ana"},
		{store.Message{SenderName: ".", SenderJID: "123456@lid"}, "~123456"},
		{store.Message{SenderName: "18181234098278", SenderJID: "18181234098278@lid"}, "~18181234098278"},
		{store.Message{}, ""},
	}
	for _, tc := range cases {
		if got := bubbleSender(tc.message); got != tc.want {
			t.Errorf("bubbleSender(%+v) = %q, quer %q", tc.message, got, tc.want)
		}
	}
}

package conversation

import "testing"

func TestPickMentionName(t *testing.T) {
	picks := map[string]string{}
	steps := []struct{ name, jid, want string }{
		{"João Silva", "11111@lid", "João"},
		{"João Silva", "11111@lid", "João"},
		{"João Souza", "22222@lid", "João Souza"},
		{"João Souza", "33333@lid", "33333"},
		{"", "44444@lid", "44444"},
	}
	for _, step := range steps {
		if got := pickMentionName(picks, step.name, step.jid); got != step.want {
			t.Fatalf("pickMentionName(%q, %q) = %q, quer %q", step.name, step.jid, got, step.want)
		}
		if picks[step.want] != step.jid {
			t.Fatalf("escolha %q aponta para %q", step.want, picks[step.want])
		}
	}
}

package agent

import "testing"

func TestSessionRuntimeKey(t *testing.T) {
	tests := []struct {
		name      string
		agentID   string
		sessionID string
		want      string
	}{
		{name: "both empty", want: ""},
		{name: "empty agent returns session", sessionID: "main", want: "main"},
		{name: "whitespace agent returns trimmed session", agentID: " \t", sessionID: "  main\n", want: "main"},
		{name: "empty session returns agent", agentID: "bot", want: "bot"},
		{name: "whitespace session returns trimmed agent", agentID: " bot ", sessionID: "\t ", want: "bot"},
		{name: "both set", agentID: "bot", sessionID: "main", want: "bot:main"},
		{name: "both set are trimmed", agentID: "  bot\t", sessionID: "\nmain  ", want: "bot:main"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SessionRuntimeKey(tt.agentID, tt.sessionID); got != tt.want {
				t.Errorf("SessionRuntimeKey(%q, %q) = %q, want %q", tt.agentID, tt.sessionID, got, tt.want)
			}
		})
	}
}

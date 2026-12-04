package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestOutputSourceLabel(t *testing.T) {
	tests := []struct {
		name string
		src  OutputSource
		want string
	}{
		{"workflow", OutputSource{Task: "bot/triage", JobID: "job-1", Workflow: true}, "workflow bot/triage"},
		{"task", OutputSource{Task: "bot/daily", JobID: "job-2"}, "task bot/daily"},
		{"empty task", OutputSource{}, "task "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.src.Label())
		})
	}
}

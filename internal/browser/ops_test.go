package browser

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// evaluatedExpressions returns the expression of every Runtime.evaluate call.
func evaluatedExpressions(t *testing.T, f *fakeCDP) []string {
	t.Helper()
	var out []string
	for _, raw := range f.ParamsOf("Runtime.evaluate") {
		var p struct {
			Expression string `json:"expression"`
		}
		require.NoError(t, json.Unmarshal(raw, &p))
		out = append(out, p.Expression)
	}
	return out
}

func TestSessionClickClicksTheVisibleElement(t *testing.T) {
	f := newFakeCDP(t, nil)
	f.onEvaluate(func(string) map[string]any {
		return map[string]any{"type": "string", "value": "clicked"}
	})
	s := attachFakeSession(t, f)

	require.NoError(t, s.Click(`button[data-name="it's \"ok\""]`))

	exprs := evaluatedExpressions(t, f)
	require.NotEmpty(t, exprs)
	last := exprs[len(exprs)-1]
	assert.Contains(t, last, `const selector = "button[data-name=\"it's \\\"ok\\\"\"]";`,
		"the selector is embedded as a JSON string literal")
	assert.Contains(t, last, "target.click()")
}

func TestSessionClickEmbedsAnySelectorAsAStringLiteral(t *testing.T) {
	f := newFakeCDP(t, nil)
	f.onEvaluate(func(string) map[string]any {
		return map[string]any{"type": "string", "value": "clicked"}
	})
	s := attachFakeSession(t, f)

	selector := "a[title=\"line\nbreak\"] </script> \\ `tick`"
	require.NoError(t, s.Click(selector))

	exprs := evaluatedExpressions(t, f)
	require.NotEmpty(t, exprs)
	last := exprs[len(exprs)-1]
	const prefix = "const selector = "
	start := strings.Index(last, prefix)
	require.GreaterOrEqual(t, start, 0)
	literal := last[start+len(prefix):]
	literal = literal[:strings.Index(literal, ";\n")]
	assert.NotContains(t, literal, "\n", "a raw newline would end the JS string")
	assert.NotContains(t, literal, "</script>", "HTML-sensitive characters are escaped")

	var got string
	require.NoError(t, json.Unmarshal([]byte(literal), &got))
	assert.Equal(t, selector, got, "the literal decodes back to the original selector")
}

func TestSessionClickReportsWhenNoVisibleElementMatches(t *testing.T) {
	f := newFakeCDP(t, nil)
	f.onEvaluate(func(string) map[string]any {
		return map[string]any{"type": "string", "value": "not_found"}
	})
	s := attachFakeSession(t, f)

	err := s.Click("#missing")
	require.Error(t, err)
	assert.EqualError(t, err, `no visible element matched selector "#missing"`)
}

func TestSessionEvalJSFormatsTheResult(t *testing.T) {
	tests := []struct {
		name   string
		remote map[string]any
		want   string
	}{
		{
			name:   "object as json",
			remote: map[string]any{"type": "object", "value": map[string]any{"count": 2, "ok": true}},
			want:   `{"count":2,"ok":true}`,
		},
		{
			name:   "string unquoted",
			remote: map[string]any{"type": "string", "value": "hello"},
			want:   "hello",
		},
		{
			name:   "number",
			remote: map[string]any{"type": "number", "value": 3},
			want:   "3",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeCDP(t, nil)
			f.onEvaluate(func(string) map[string]any { return tt.remote })
			s := attachFakeSession(t, f)

			got, err := s.EvalJS("document.title")
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)

			exprs := evaluatedExpressions(t, f)
			require.NotEmpty(t, exprs)
			assert.Equal(t, "document.title", exprs[len(exprs)-1])
		})
	}
}

func TestFormatEvalJSResultRejectsUnencodableValues(t *testing.T) {
	for name, value := range map[string]any{
		"infinity": math.Inf(1),
		"channel":  make(chan int),
	} {
		t.Run(name, func(t *testing.T) {
			got, err := formatEvalJSResult(value)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "encoding javascript result")
			assert.Empty(t, got)
		})
	}
}

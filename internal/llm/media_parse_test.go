package llm

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseImageDataURL(t *testing.T) {
	tests := []struct {
		name     string
		in       string
		wantMIME string
		wantData string
		wantOK   bool
	}{
		{name: "valid", in: "data:image/png;base64,iVBOR=", wantMIME: "image/png", wantData: "iVBOR=", wantOK: true},
		{name: "mime lowercased and surrounding space trimmed", in: "  DATA:IMAGE/JPEG;base64,abc  ", wantMIME: "image/jpeg", wantData: "abc", wantOK: true},
		{name: "whitespace stripped from payload", in: "data:image/gif;base64,ab\r\ncd\tef gh", wantMIME: "image/gif", wantData: "abcdefgh", wantOK: true},
		{name: "extra params before base64", in: "data:image/webp;name=a.webp;base64,xyz", wantMIME: "image/webp", wantData: "xyz", wantOK: true},
		{name: "empty", in: "   "},
		{name: "not an image", in: "data:text/plain;base64,abc"},
		{name: "remote URL", in: "https://example.com/a.png"},
		{name: "no comma", in: "data:image/png;base64"},
		{name: "comma at end", in: "data:image/png;base64,"},
		{name: "no semicolon", in: "data:image/png,abc"},
		{name: "missing base64", in: "data:image/png;charset=utf-8,abc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mimeType, data, ok := ParseImageDataURL(tt.in)
			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, tt.wantMIME, mimeType)
			assert.Equal(t, tt.wantData, data)
		})
	}
}

func TestExtractFirstImageDataURL(t *testing.T) {
	tests := []struct {
		name        string
		in          string
		wantCleaned string
		wantURL     string
	}{
		{
			name:        "extracts first image only",
			in:          "look at data:image/png;base64,AAAA and data:image/png;base64,BBBB",
			wantCleaned: "look at  and data:image/png;base64,BBBB",
			wantURL:     "data:image/png;base64,AAAA",
		},
		{
			name:        "image at end of text",
			in:          "  caption\ndata:image/jpeg;base64,QUJD\n",
			wantCleaned: "caption",
			wantURL:     "data:image/jpeg;base64,QUJD",
		},
		{name: "no image", in: "  just text  ", wantCleaned: "just text"},
		{
			name:        "candidate with whitespace-only payload is left in place",
			in:          " see data:image/png;base64,\n\n! ",
			wantCleaned: "see data:image/png;base64,\n\n!",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cleaned, mediaURL := ExtractFirstImageDataURL(tt.in)
			assert.Equal(t, tt.wantCleaned, cleaned)
			assert.Equal(t, tt.wantURL, mediaURL)
		})
	}
}

func TestParseTextDataURL(t *testing.T) {
	tests := []struct {
		name     string
		in       string
		wantName string
		wantText string
		wantOK   bool
	}{
		{name: "base64 with name", in: "data:text/plain;name=my%20notes.txt;base64,aGVsbG8=", wantName: "my notes.txt", wantText: "hello", wantOK: true},
		{name: "base64 flag is case-insensitive", in: " DATA:Text/Markdown;BASE64,IyBoaQ== ", wantText: "# hi", wantOK: true},
		{name: "percent-encoded payload", in: "data:application/json,%7B%22a%22%3A1%7D", wantText: `{"a":1}`, wantOK: true},
		{name: "invalid name escape is ignored", in: "data:text/plain;name=%zz,ok", wantText: "ok", wantOK: true},
		{name: "empty payload", in: "data:text/plain,", wantOK: true},
		{name: "not a data URL", in: "file:///tmp/a.txt"},
		{name: "no comma", in: "data:text/plain;base64"},
		{name: "binary media type", in: "data:image/png;base64,AAAA"},
		{name: "invalid base64", in: "data:text/plain;base64,!!!"},
		{name: "invalid percent escape", in: "data:text/plain,100%zz"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			name, text, ok := ParseTextDataURL(tt.in)
			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, tt.wantName, name)
			assert.Equal(t, tt.wantText, text)
		})
	}
}

func TestFileURL(t *testing.T) {
	assert.Equal(t, "file:///dir/my%20file.txt", FileURL(filepath.Join("dir", "my file.txt")))
	assert.Equal(t, "file:///abs/a.txt", FileURL("/abs/a.txt"))
}

func TestParseFileURL(t *testing.T) {
	tests := []struct {
		name   string
		in     string
		want   string
		wantOK bool
	}{
		{name: "unix path", in: "file:///tmp/a%20b.txt", want: filepath.FromSlash("/tmp/a b.txt"), wantOK: true},
		{name: "scheme case and space trimmed", in: "  FILE:///tmp/a.txt ", want: filepath.FromSlash("/tmp/a.txt"), wantOK: true},
		{name: "windows drive path", in: "file:///C:/Users/me/a.txt", want: filepath.FromSlash("C:/Users/me/a.txt"), wantOK: true},
		{name: "not a file URL", in: "https://example.com/a.txt"},
		{name: "invalid URL", in: "file:///tmp/%zz"},
		{name: "empty path", in: "file://host"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := ParseFileURL(tt.in)
			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestParseDocumentDataURL_Malformed(t *testing.T) {
	for _, in := range []string{
		"data:application/pdf;base64",
		"data:application/pdf;base64,",
		"data:application/pdf,JVBERi0=",
		"https://example.com/a.pdf",
	} {
		t.Run(in, func(t *testing.T) {
			mimeType, data, ok := ParseDocumentDataURL(in)
			assert.False(t, ok)
			assert.Empty(t, mimeType)
			assert.Empty(t, data)
		})
	}
	mimeType, data, ok := ParseDocumentDataURL(" DATA:application/pdf;name=r.pdf;BASE64,JVBERi0= ")
	assert.True(t, ok)
	assert.Equal(t, "application/pdf", mimeType)
	assert.Equal(t, "JVBERi0=", data)
}

func TestContentTypeFromName_Extensions(t *testing.T) {
	tests := map[string]string{
		"notes.txt":         "text/plain",
		"config.yaml":       "application/yaml",
		"README.md":         "text/markdown",
		"data.CSV":          "text/csv",
		" photo.png ":       "image/png",
		"archive.zzunknown": "",
	}
	for name, want := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, want, ContentTypeFromName(name))
		})
	}
}

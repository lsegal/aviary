// Package filesystem resolves paths and enforces filesystem allowlists.
package filesystem

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/store"
)

// Platform hooks, replaceable in tests so the Windows-only and error paths run
// on every CI host.
var (
	absPath       = filepath.Abs
	volumeName    = filepath.VolumeName
	goos          = runtime.GOOS
	lstatAncestor = os.Lstat
)

type compiledRule struct {
	raw     string
	negated bool
	pattern string
	matcher *regexp.Regexp
	// folded is a deny rule's matcher ignoring letter case, for paths on a
	// case-insensitive filesystem. Nil for allow rules.
	folded *regexp.Regexp
}

// matches reports whether the rule covers path, the normalized resolvedPath.
// A deny rule ignores letter case where the filesystem does, so it also covers
// a path that does not exist yet and so has no on-disk spelling.
func (r compiledRule) matches(path, resolvedPath string) bool {
	if r.matcher.MatchString(path) {
		return true
	}
	return r.folded != nil && r.folded.MatchString(path) && ignoresCase(resolvedPath)
}

// Policy evaluates ordered allow/deny filesystem rules.
type Policy struct {
	rules []compiledRule
}

// NewPolicy compiles the provided ordered rules. Relative paths are resolved
// relative to baseDir.
func NewPolicy(patterns []string, baseDir string) (*Policy, error) {
	rules := make([]compiledRule, 0, len(patterns))
	for _, pattern := range patterns {
		rule, err := compileRule(pattern, baseDir)
		if err != nil {
			return nil, err
		}
		if rule.raw == "" {
			continue
		}
		rules = append(rules, rule)
	}
	return &Policy{rules: rules}, nil
}

// Allows reports whether the resolved path is allowed by the ordered rule set.
func (p *Policy) Allows(resolvedPath string) bool {
	allowed, _ := p.Decide(resolvedPath)
	return allowed
}

// Decide reports whether the resolved path is allowed and the rule that
// decided it, as written: the last rule that matches. The rule is empty when
// none matches.
func (p *Policy) Decide(resolvedPath string) (bool, string) {
	if p == nil {
		return false, ""
	}
	path := normalizePath(resolvedPath)
	allowed, decided := false, ""
	for _, rule := range p.rules {
		if rule.matches(path, resolvedPath) {
			allowed, decided = !rule.negated, strings.TrimSpace(rule.raw)
		}
	}
	return allowed, decided
}

// ExpandedRule is an allowlist rule with its pattern expanded to an absolute
// path, and Dir the directory its globs sit under. Pattern has the glob
// characters of the directories it was expanded with escaped, as EscapeGlob
// does; Dir is a plain path.
type ExpandedRule struct {
	Pattern string
	Dir     string
	Negated bool
}

// ExpandRules expands each of the ordered rules the way NewPolicy does, to
// pass them on to another enforcer such as a CLI session's own permission
// rules. Patterns keep their case and the OS's separators.
func ExpandRules(patterns []string, baseDir string) ([]ExpandedRule, error) {
	var rules []ExpandedRule
	for _, raw := range patterns {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		negated := strings.HasPrefix(trimmed, "!")
		trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, "!"))
		expanded, err := expandPath(trimmed, true, baseDir)
		if err != nil {
			return nil, fmt.Errorf("invalid allowlist rule %q: %w", raw, err)
		}
		expanded = filepath.Clean(expanded)
		rules = append(rules, ExpandedRule{Pattern: expanded, Dir: globDir(expanded), Negated: negated})
	}
	return rules, nil
}

// globDir is the deepest directory in pattern with no glob in it: pattern
// itself when it names an existing directory, or else its parent.
func globDir(pattern string) string {
	dir, globs := splitLiteralPrefix(splitPathParts(pattern))
	if len(globs) > 0 {
		return dir
	}
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		return dir
	}
	return filepath.Dir(dir)
}

// EscapeGlob returns a rule pattern that matches path literally. Each glob
// character becomes a one-character class, such as "[[]", because a backslash
// is a path separator on Windows.
func EscapeGlob(path string) string {
	return globEscaper.Replace(path)
}

var globEscaper = strings.NewReplacer("*", "[*]", "?", "[?]", "[", "[[]")

// unescapeGlob undoes EscapeGlob. It reports false when pattern has a glob in
// it that is not escaped.
func unescapeGlob(pattern string) (string, bool) {
	var b strings.Builder
	for i := 0; i < len(pattern); i++ {
		switch rest := pattern[i:]; {
		case strings.HasPrefix(rest, "[*]"), strings.HasPrefix(rest, "[?]"), strings.HasPrefix(rest, "[[]"):
			b.WriteByte(rest[1])
			i += 2
		case strings.ContainsRune("*?[", rune(rest[0])):
			return "", false
		default:
			b.WriteByte(rest[0])
		}
	}
	return b.String(), true
}

// splitLiteralPrefix splits a pattern's parts at the first one with a glob in
// it, returning the plain path before it and the pattern parts from there on.
func splitLiteralPrefix(parts []string) (string, []string) {
	literal := make([]string, 0, len(parts))
	for i, part := range parts {
		name, ok := unescapeGlob(part)
		if !ok {
			return joinPathParts(literal), parts[i:]
		}
		literal = append(literal, name)
	}
	return joinPathParts(literal), nil
}

// MayAllowWithin reports whether the policy could allow dir itself or any path
// beneath it, so a search rooted at dir is worth running.
func (p *Policy) MayAllowWithin(resolvedDir string) bool {
	if p == nil {
		return false
	}
	dir := strings.TrimSuffix(normalizePath(resolvedDir), "/")
	prefix := EscapeGlob(dir) + "/"
	for _, rule := range p.rules {
		if rule.negated {
			continue
		}
		if strings.HasPrefix(rule.pattern, prefix) || rule.matcher.MatchString(dir) || rule.matcher.MatchString(dir+"/x") {
			return true
		}
	}
	return false
}

// DeniesWithin returns the last deny rule, as written, that names paths beneath
// dir, or an empty string when there is none.
func (p *Policy) DeniesWithin(resolvedDir string) string {
	if p == nil {
		return ""
	}
	prefix := EscapeGlob(strings.TrimSuffix(normalizePath(resolvedDir), "/")) + "/"
	denied := ""
	for _, rule := range p.rules {
		if rule.negated && strings.HasPrefix(rule.pattern, prefix) {
			denied = strings.TrimSpace(rule.raw)
		}
	}
	return denied
}

// ResolvePath resolves a user-supplied path against baseDir (for relative
// paths), expands special prefixes, resolves any existing symlink ancestors, and
// spells the part that exists as it is on disk. Glob
// characters in the path are literal.
func ResolvePath(raw, baseDir string) (string, error) {
	abs, err := absolutePath(raw, baseDir)
	if err != nil {
		return "", err
	}
	return resolveExistingAncestor(abs)
}

// ResolveLinkPath resolves a path as ResolvePath does, except that a path
// naming a symlink resolves to the link itself rather than its target. Use it
// for operations on the directory entry, such as a rename or a delete.
func ResolveLinkPath(raw, baseDir string) (string, error) {
	abs, err := absolutePath(raw, baseDir)
	if err != nil {
		return "", err
	}
	if info, err := os.Lstat(abs); err != nil || info.Mode()&os.ModeSymlink == 0 {
		return resolveExistingAncestor(abs)
	}
	parent, err := resolveExistingAncestor(filepath.Dir(abs))
	if err != nil {
		return "", err
	}
	return filepath.Join(parent, onDiskName(abs)), nil
}

func absolutePath(raw, baseDir string) (string, error) {
	expanded, err := expandPath(raw, false, baseDir)
	if err != nil {
		return "", err
	}
	abs, err := absPath(expanded)
	if err != nil {
		return "", fmt.Errorf("resolving absolute path: %w", err)
	}
	return filepath.Clean(abs), nil
}

// PolicyFromAgent creates a path policy from an agent config. Relative paths
// in the allowlist are resolved relative to agentDir.
func PolicyFromAgent(cfg *config.AgentConfig, agentDir string) (*Policy, error) {
	if cfg == nil || cfg.Permissions == nil || cfg.Permissions.Filesystem == nil {
		return NewPolicy(nil, agentDir)
	}
	return NewPolicy(cfg.Permissions.Filesystem.AllowedPaths, agentDir)
}

func compileRule(raw, baseDir string) (compiledRule, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return compiledRule{}, nil
	}
	negated := strings.HasPrefix(trimmed, "!")
	if negated {
		trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, "!"))
	}
	expanded, err := expandPath(trimmed, true, baseDir)
	if err != nil {
		return compiledRule{}, fmt.Errorf("invalid allowlist rule %q: %w", raw, err)
	}
	pattern, err := canonicalizePattern(expanded)
	if err != nil {
		return compiledRule{}, fmt.Errorf("invalid allowlist rule %q: %w", raw, err)
	}
	re, err := regexp.Compile(globToRegex(pattern))
	if err != nil {
		return compiledRule{}, fmt.Errorf("compiling allowlist rule %q: %w", raw, err)
	}
	rule := compiledRule{
		raw:     raw,
		negated: negated,
		pattern: pattern,
		matcher: re,
	}
	if negated {
		// Prefixing a valid expression with a flag group keeps it valid.
		rule.folded = regexp.MustCompile("(?i)" + re.String())
	}
	return rule, nil
}

// expandPath makes raw absolute. When raw is a rule pattern, the directory it
// is expanded with is escaped, so only raw's own globs count.
func expandPath(raw string, isPattern bool, baseDir string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("path is required")
	}
	if vol := volumeName(raw); vol != "" && !filepath.IsAbs(raw) {
		return "", fmt.Errorf("drive-relative paths are not allowed: %s", raw)
	}

	join := func(base, rest string) string {
		if isPattern {
			base = EscapeGlob(base)
		}
		return joinBasePreservingGlob(base, rest)
	}
	switch {
	case strings.HasPrefix(raw, "~"):
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolving home dir: %w", err)
		}
		return join(home, strings.TrimPrefix(raw, "~")), nil
	case strings.HasPrefix(raw, "@"):
		return join(config.BaseDir(), strings.TrimPrefix(raw, "@")), nil
	case filepath.IsAbs(raw):
		return raw, nil
	default:
		base := baseDir
		if base == "" {
			base = store.WorkspaceDir()
		}
		return join(base, raw), nil
	}
}

func canonicalizePattern(expanded string) (string, error) {
	// filepath.Clean never returns "", so there is always at least one part.
	prefix, globs := splitLiteralPrefix(splitPathParts(filepath.Clean(expanded)))
	resolved, err := resolveExistingAncestor(prefix)
	if err != nil {
		return "", err
	}
	return normalizePath(filepath.Join(append([]string{EscapeGlob(resolved)}, globs...)...)), nil
}

func splitPathParts(path string) []string {
	volume := volumeName(path)
	remainder := strings.TrimPrefix(path, volume)
	if len(remainder) == 0 {
		if volume == "" {
			return nil
		}
		return []string{volume}
	}

	rooted := os.IsPathSeparator(remainder[0])
	remainder = strings.TrimLeft(remainder, `/\`)
	segments := strings.FieldsFunc(remainder, func(r rune) bool {
		return r == '/' || r == '\\'
	})

	parts := make([]string, 0, len(segments)+1)
	switch {
	case volume != "" && rooted:
		parts = append(parts, volume+string(filepath.Separator))
	case volume != "":
		parts = append(parts, volume)
	case rooted:
		parts = append(parts, string(filepath.Separator))
	}
	parts = append(parts, segments...)
	return parts
}

func joinPathParts(parts []string) string {
	if len(parts) == 0 {
		return ""
	}
	path := parts[0]
	for _, part := range parts[1:] {
		path = filepath.Join(path, part)
	}
	return path
}

func joinBasePreservingGlob(base, rest string) string {
	trimmed := strings.TrimLeft(rest, `/\`)
	if trimmed == "" {
		return base
	}
	return filepath.Join(base, filepath.FromSlash(strings.ReplaceAll(trimmed, `\`, `/`)))
}

func resolveExistingAncestor(cleanPath string) (string, error) {
	missing := make([]string, 0, 4)
	current := cleanPath
	for {
		if _, err := lstatAncestor(current); err == nil {
			resolved, err := filepath.EvalSymlinks(current)
			if err != nil {
				return "", fmt.Errorf("resolving symlinks for %s: %w", current, err)
			}
			resolved = onDiskPath(resolved)
			for i := len(missing) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, missing[i])
			}
			return filepath.Clean(resolved), nil
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", fmt.Errorf("no existing ancestor for path %s", cleanPath)
		}
		missing = append(missing, filepath.Base(current))
		current = parent
	}
}

func normalizePath(p string) string {
	norm := filepath.ToSlash(filepath.Clean(p))
	if goos == "windows" {
		norm = strings.ToLower(norm)
	}
	return norm
}

func globToRegex(pattern string) string {
	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(pattern); i++ {
		ch := pattern[i]
		switch ch {
		case '*':
			if i+1 < len(pattern) && pattern[i+1] == '*' {
				b.WriteString(".*")
				i++
			} else {
				b.WriteString("[^/]*")
			}
		case '?':
			b.WriteString("[^/]")
		case '[':
			j := i + 1
			for j < len(pattern) && pattern[j] != ']' {
				j++
			}
			if j < len(pattern) {
				b.WriteString(pattern[i : j+1])
				i = j
			} else {
				b.WriteString(`\[`)
			}
		default:
			if strings.ContainsRune(`.+()|{}^$\\`, rune(ch)) {
				b.WriteByte('\\')
			}
			b.WriteByte(ch)
		}
	}
	b.WriteString("$")
	return b.String()
}

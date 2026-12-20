package transcribe

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/lsegal/aviary/internal/store"
)

// Binary is the state of one external program.
type Binary struct {
	Name      string `json:"name"`
	Installed bool   `json:"installed"`
	Path      string `json:"path,omitempty"`
}

// Model is the state of the whisper model file.
type Model struct {
	Name       string `json:"name"`
	Downloaded bool   `json:"downloaded"`
	Path       string `json:"path"`
	// Problem says why a file at Path is unusable, such as being a directory.
	// It is empty when the model is downloaded or simply absent.
	Problem string `json:"problem,omitempty"`
}

// IsPath reports whether the model was configured as a path to a file rather
// than a model name.
func (m Model) IsPath() bool { return isModelPath(m.Name) }

// Status reports what local transcription needs and whether it is present.
type Status struct {
	Whisper Binary `json:"whisper"`
	FFmpeg  Binary `json:"ffmpeg"`
	Model   Model  `json:"model"`
}

// Missing lists what is not installed, in a form a user can act on.
func (s Status) Missing() []string { return s.missing(true) }

// missing lists what is not installed, leaving out ffmpeg when the audio
// needs no conversion.
func (s Status) missing(ffmpeg bool) []string {
	var missing []string
	if !s.Whisper.Installed {
		missing = append(missing, "whisper-cli")
	}
	if !s.Model.Downloaded {
		missing = append(missing, "whisper model "+s.Model.Name)
	}
	if ffmpeg && !s.FFmpeg.Installed {
		missing = append(missing, "ffmpeg")
	}
	return missing
}

// Ready reports whether everything is installed.
func (s Status) Ready() bool { return len(s.Missing()) == 0 }

// whisperNames are the names whisper.cpp's CLI is installed under.
var whisperNames = []string{"whisper-cli", "whisper-cpp"}

var (
	lookPath = exec.LookPath
	// modelBaseURL serves ggml model files as ggml-<name>.bin.
	modelBaseURL = "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/"
	httpClient   = http.DefaultClient
	// packageInstall installs packages with the platform package manager.
	packageInstall = installPackages
	// goos selects the platform package manager and executable suffix.
	goos = runtime.GOOS
	// createTemp, closeFile, and chmod write a model download to disk.
	createTemp = os.CreateTemp
	closeFile  = (*os.File).Close
	chmod      = os.Chmod
)

// DepsDir holds programs and models Aviary installs itself.
func DepsDir() string {
	return store.SubDir("deps")
}

// ModelsDir holds downloaded whisper models.
func ModelsDir() string {
	return filepath.Join(DepsDir(), "whisper")
}

// isModelPath reports whether model names a file rather than a model.
func isModelPath(model string) bool {
	return strings.ContainsAny(model, `/\`) || strings.HasSuffix(model, ".bin") || model == "~"
}

// ModelPath is where model is stored. A model given as a path to a file has a
// leading ~ expanded to the home directory, and a relative path is resolved
// against Aviary's data directory, so the CLI and the server find the same
// file whatever directory they run from.
func ModelPath(model string) string {
	if !isModelPath(model) {
		return filepath.Join(ModelsDir(), "ggml-"+model+".bin")
	}
	path := model
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, filepath.FromSlash(path[1:]))
		}
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(store.DataDir(), filepath.FromSlash(path))
	}
	return filepath.Clean(path)
}

// Detect finds whisper-cli, ffmpeg, and model, first in Aviary's own deps
// directory and then on PATH.
func Detect(model string) Status {
	if model == "" {
		model = defaultModel()
	}
	st := Status{
		Whisper: findBinary("whisper-cli", whisperNames...),
		FFmpeg:  findBinary("ffmpeg", "ffmpeg"),
		Model:   Model{Name: model, Path: ModelPath(model)},
	}
	if info, err := os.Stat(st.Model.Path); err == nil {
		switch {
		case info.IsDir():
			st.Model.Problem = "is a directory, not a model file"
		case info.Size() == 0:
			st.Model.Problem = "is empty"
		default:
			st.Model.Downloaded = true
		}
	}
	return st
}

func findBinary(display string, names ...string) Binary {
	bin := Binary{Name: display}
	for _, name := range names {
		local := filepath.Join(DepsDir(), "bin", name)
		if goos == "windows" {
			local += ".exe"
		}
		if info, err := os.Stat(local); err == nil && !info.IsDir() {
			bin.Path, bin.Installed = local, true
			return bin
		}
	}
	for _, name := range names {
		if path, err := lookPath(name); err == nil {
			bin.Path, bin.Installed = path, true
			return bin
		}
	}
	return bin
}

// Install installs what Detect reports missing: whisper-cli and ffmpeg
// through the platform package manager, and the model by download. logf
// receives progress lines.
func Install(ctx context.Context, model string, logf func(string)) (Status, error) {
	if logf == nil {
		logf = func(string) {
			// No progress sink was given, so progress lines are dropped.
		}
	}
	st := Detect(model)
	var packages []string
	if !st.Whisper.Installed {
		packages = append(packages, "whisper-cpp")
	}
	if !st.FFmpeg.Installed {
		packages = append(packages, "ffmpeg")
	}
	var errs []string
	if len(packages) > 0 {
		logf("Installing " + strings.Join(packages, ", "))
		if err := packageInstall(ctx, packages, logf); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if !st.Model.Downloaded {
		if st.Model.IsPath() && st.Model.Problem != "" {
			errs = append(errs, fmt.Sprintf("model %s %s; point transcription.model at a ggml .bin file", st.Model.Path, st.Model.Problem))
		} else if st.Model.IsPath() {
			errs = append(errs, fmt.Sprintf("model file %s does not exist; put a ggml model there or choose a model such as %s", st.Model.Path, DefaultModel))
		} else if !slices.Contains(knownModels, st.Model.Name) {
			errs = append(errs, fmt.Sprintf("model %s is not at %s; download it there or choose a model such as %s", st.Model.Name, st.Model.Path, DefaultModel))
		} else {
			logf("Downloading whisper model " + st.Model.Name)
			if err := downloadModel(ctx, st.Model.Name, st.Model.Path, logf); err != nil {
				errs = append(errs, err.Error())
			}
		}
	}
	st = Detect(model)
	if len(errs) > 0 {
		return st, fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return st, nil
}

// knownModels are the whisper.cpp models Install can download.
var knownModels = []string{
	"tiny", "tiny.en", "base", "base.en", "small", "small.en",
	"medium", "medium.en", "large-v3", "large-v3-turbo",
}

// downloadPrefix names the temporary file a model downloads into before it
// is renamed into place.
const downloadPrefix = ".download-"

var (
	// staleDownloadAge is how long a temporary download file can go unwritten
	// before a new download treats it as left behind by an interrupted one.
	staleDownloadAge = 5 * time.Minute
	// progressInterval is the most time between two progress lines.
	progressInterval = 5 * time.Second
)

func downloadModel(ctx context.Context, name, dest string, logf func(string)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, modelBaseURL+"ggml-"+name+".bin", nil)
	if err != nil {
		return err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("downloading model %s: %w", name, err)
	}
	defer resp.Body.Close() //nolint:errcheck
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("downloading model %s: %s", name, resp.Status)
	}
	dir := filepath.Dir(dest)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	removeStaleDownloads(dir)
	tmp, err := createTemp(dir, downloadPrefix+"*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck
	progress := &downloadProgress{total: resp.ContentLength, logf: logf, last: time.Now()}
	if _, err := io.Copy(io.MultiWriter(tmp, progress), resp.Body); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("downloading model %s: %w", name, err)
	}
	progress.finish()
	if err := closeFile(tmp); err != nil {
		return err
	}
	// CreateTemp makes the file private; a model is as readable as any other
	// downloaded file, so a deps directory shared with another user works.
	if err := chmod(tmp.Name(), 0o644); err != nil { //nolint:gosec // model files are not secret
		return err
	}
	return os.Rename(tmp.Name(), dest)
}

// removeStaleDownloads deletes temporary download files in dir that an
// interrupted download left behind. A file written to recently may belong to
// a download still running in another process, so it is kept.
func removeStaleDownloads(dir string) {
	matches, _ := filepath.Glob(filepath.Join(dir, downloadPrefix+"*"))
	for _, path := range matches {
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || time.Since(info.ModTime()) < staleDownloadAge {
			continue
		}
		_ = os.Remove(path)
	}
}

// downloadProgress logs how much of a download has arrived, at most every
// progressInterval and at least at every tenth of a download of known size.
type downloadProgress struct {
	total, done, logged int64
	logf                func(string)
	last                time.Time
}

func (p *downloadProgress) Write(b []byte) (int, error) {
	p.done += int64(len(b))
	step := p.total / 10
	if (step > 0 && p.done-p.logged >= step) || time.Since(p.last) >= progressInterval {
		p.logf(p.String())
		p.logged, p.last = p.done, time.Now()
	}
	return len(b), nil
}

// finish logs the final size unless the last progress line already showed it.
func (p *downloadProgress) finish() {
	if p.logged != p.done {
		p.logf(p.String())
	}
}

func (p *downloadProgress) String() string {
	if p.total <= 0 {
		return "Downloaded " + formatBytes(p.done)
	}
	return fmt.Sprintf("Downloaded %s of %s (%d%%)", formatBytes(p.done), formatBytes(p.total), p.done*100/p.total)
}

// formatBytes shows n in the largest binary unit that keeps it at least 1.
func formatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit && exp < 3; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGT"[exp])
}

// installPackages uses Homebrew where it exists (macOS and Linuxbrew) and
// winget on Windows. Other systems get instructions instead.
func installPackages(ctx context.Context, packages []string, logf func(string)) error {
	if brew, err := lookPath("brew"); err == nil {
		out, err := exec.CommandContext(ctx, brew, append([]string{"install"}, packages...)...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("brew install %s failed: %w: %s", strings.Join(packages, " "), err, firstLine(out))
		}
		logf(strings.TrimSpace(string(out)))
		return nil
	}
	if winget, err := lookPath("winget"); err == nil && goos == "windows" {
		ids := map[string]string{"ffmpeg": "Gyan.FFmpeg", "whisper-cpp": "ggerganov.whisper.cpp"}
		for _, pkg := range packages {
			out, err := exec.CommandContext(ctx, winget, "install", "--silent", "--accept-package-agreements", "--accept-source-agreements", "--id", ids[pkg]).CombinedOutput()
			if err != nil {
				return fmt.Errorf("winget install %s failed: %w: %s", ids[pkg], err, firstLine(out))
			}
		}
		return nil
	}
	return fmt.Errorf("no supported package manager found; install %s yourself (for example from https://github.com/ggml-org/whisper.cpp and your system's ffmpeg package), or put the binaries in %s",
		strings.Join(packages, " and "), filepath.Join(DepsDir(), "bin"))
}

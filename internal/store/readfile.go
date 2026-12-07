package store

import "github.com/lsegal/aviary/internal/sharedfile"

// ReadFile reads the whole file at path. Unlike os.ReadFile, its handle never
// blocks WriteJSON from atomically renaming a new file over path: on Windows a
// reader that opens without delete sharing makes that rename fail, so a file
// polled while another goroutine or process saves it would intermittently
// refuse the save. WriteJSON's replaceFile does the other half.
func ReadFile(path string) ([]byte, error) {
	return sharedfile.ReadFile(path)
}

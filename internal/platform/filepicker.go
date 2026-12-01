package platform

import "errors"

// Errors returned by PickFiles.
var (
	// ErrDialogCancelled means the user closed the picker without selecting
	// anything. It is not an error worth reporting to the user.
	ErrDialogCancelled = errors.New("file dialog cancelled")

	// ErrDialogUnsupported means this platform has no PickFiles implementation;
	// callers should fall back to the toolkit's native dialog.
	ErrDialogUnsupported = errors.New("file dialog unsupported on this platform")
)

// PickFiles opens a native file picker and returns the selected absolute paths.
//
// It blocks until the user chooses files or cancels, so call it off the UI
// thread. Implementations return ErrDialogUnsupported where the toolkit's own
// dialog should be used instead.
func PickFiles(title string, extensions []string) ([]string, error) {
	return pickFiles(title, extensions)
}

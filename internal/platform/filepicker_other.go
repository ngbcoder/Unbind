//go:build !linux

package platform

func pickFiles(title string, extensions []string) ([]string, error) {
	return nil, ErrDialogUnsupported
}

package engine

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/ngbcoder/Unbind/internal/domain"
	"github.com/ngbcoder/Unbind/internal/settings"
)

var esdsAtom = []byte{0x05, 0x80, 0x80, 0x80, 0x02}

// patchEsds copies src to dst while patching the AAC esds atom in the first
// 10 MB. The patch changes the decoder config descriptor length from 0x12 to
// 0x10, working around a malformed atom in some 44.1 kHz .aax files.
func patchEsds(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()

	const limit = 10 * 1024 * 1024
	head := make([]byte, limit)
	n, _ := io.ReadFull(in, head)
	if n > 0 {
		patchEsdsBytes(head[:n])
		if _, err := out.Write(head[:n]); err != nil {
			return err
		}
	}
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return nil
}

func patchEsdsBytes(data []byte) {
	i := 0
	for {
		idx := bytes.Index(data[i:], esdsAtom)
		if idx < 0 {
			break
		}
		pos := i + idx
		if pos+len(esdsAtom)+2 <= len(data) {
			if data[pos+len(esdsAtom)] == 0x12 && data[pos+len(esdsAtom)+1] == 0x12 {
				data[pos+len(esdsAtom)+1] = 0x10
			}
		}
		i = pos + len(esdsAtom)
	}
}

// fixAACEncoding produces a patched intermediate file for 44.1 kHz parts when
// FixAACEncoding is set to allModes.
func (c *Converter) fixAACEncoding(book *domain.Book, s *settings.Settings) {
	if s.FixAACEncoding != settings.FixAACEncodingAllModes {
		return
	}
	for _, part := range book.Parts {
		if part.AaxFileItem == nil || part.AaxFileItem.SampleRate != 44100 {
			continue
		}
		ext := ".aac"
		if part.IsMp3Stream() {
			ext = ".mp3"
		}
		tmp := filepath.Join(c.TempDir, fmt.Sprintf("aacfixed_%d%s", time.Now().UnixNano(), ext))
		if err := patchEsds(part.AaxFileItem.FileName, tmp); err != nil {
			continue
		}
		part.TmpFileNameAACFixed = tmp
	}
}

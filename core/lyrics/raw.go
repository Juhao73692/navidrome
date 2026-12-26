package lyrics

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/navidrome/navidrome/core/storage"
	"github.com/navidrome/navidrome/model"
	"golang.org/x/text/unicode/norm"
)

type RawFile struct {
	ID, Format, Label, Hash, CharsetHint string
	Size                                 int64
	Priority                             int
}

// RawFiles enumerates current sidecars. Only a requested edition retains its bytes.
func RawFiles(ctx context.Context, mf *model.MediaFile, wanted string) ([]RawFile, []byte, error) {
	files, closeFS, err := rawFS(mf.LibraryPath)
	if err != nil {
		return nil, nil, err
	}
	defer closeFS()
	dir := path.Dir(mf.Path)
	entries, err := fs.ReadDir(files, dir)
	if err != nil {
		return nil, nil, err
	}
	base := rawStem(path.Base(mf.Path))
	tracks := make(map[string]bool)
	for _, entry := range entries {
		if strings.HasPrefix(norm.NFC.String(entry.Name()), base+".") && model.IsAudioFile(entry.Name()) {
			tracks[rawStem(entry.Name())] = true
		}
	}
	var out []RawFile
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		name := entry.Name()
		if !entry.Type().IsRegular() {
			continue
		}
		suffix, matches := strings.CutPrefix(norm.NFC.String(name), base+".")
		if !matches || hasCloserTrack(rawStem(name), base, tracks) {
			continue
		}
		format, priority := rawFormat("." + suffix)
		if format == "" {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, nil, err
		}
		if !info.Mode().IsRegular() || info.Size() > maxLyricsFileSize {
			continue
		}
		rel := path.Join(dir, name)
		data, err := readRawFile(files, rel)
		if err != nil {
			return nil, nil, err
		}
		if int64(len(data)) > maxLyricsFileSize {
			continue
		}
		digest := fmt.Sprintf("%x", sha256.Sum256(data))
		// Include the path as identical editions are distinct, and the digest to retire stale IDs.
		key := fmt.Sprintf("%d\x00%s\x00%s\x00%s", mf.LibraryID, mf.LibraryPath, rel, digest)
		id := fmt.Sprintf("%x", sha256.Sum256([]byte(key)))
		if wanted != "" {
			if wanted == id {
				return nil, data, nil
			}
			continue
		}
		out = append(out, RawFile{
			ID: id, Format: format, Label: name, Hash: digest,
			Size: int64(len(data)), Priority: priority, CharsetHint: rawCharsetHint(data),
		})
	}
	if wanted != "" {
		return nil, nil, model.ErrNotFound
	}
	return out, nil, nil
}

// Bound all local reads to the library even if a directory is replaced with a symlink.
func rawFS(libraryPath string) (fs.FS, func() error, error) {
	store, err := storage.For(libraryPath)
	if err != nil {
		return nil, nil, err
	}
	music, err := store.FS()
	if err != nil {
		return nil, nil, err
	}
	if local, ok := music.(storage.SymlinkResolverFS); ok {
		dir, err := local.ResolveSymlink(".")
		if err != nil {
			return nil, nil, err
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			return nil, nil, err
		}
		return root.FS(), root.Close, nil
	}
	return music, func() error { return nil }, nil
}

func rawStem(name string) string {
	return norm.NFC.String(strings.TrimSuffix(name, path.Ext(name)))
}

// Song.live.ja.lrc belongs to Song.live.flac when both Song and Song.live exist.
func hasCloserTrack(candidate, base string, tracks map[string]bool) bool {
	for len(candidate) > len(base) {
		if tracks[candidate] {
			return true
		}
		idx := strings.LastIndexByte(candidate, '.')
		if idx < 0 {
			break
		}
		candidate = candidate[:idx]
	}
	return false
}

// Prefer configured exact suffixes to additional Song.edition.lrc files.
func rawFormat(suffix string) (string, int) {
	rank := 0
	variant := false
	for source := range model.LyricsSources() {
		if !model.IsLyricsFileSuffix(source) {
			continue
		}
		if strings.EqualFold(suffix, source) && len(path.Ext(source)) > 1 {
			return strings.ToLower(strings.TrimPrefix(path.Ext(source), ".")), -rank
		}
		if strings.EqualFold(source, ".lrc") && strings.EqualFold(path.Ext(suffix), ".lrc") {
			variant = true
		}
		rank++
	}
	if variant {
		return "lrc", -rank
	}
	return "", 0
}

func readRawFile(files fs.FS, rel string) ([]byte, error) {
	f, err := files.Open(rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, maxLyricsFileSize+1))
}

// A BOM is a hint only. Do not validate the body or change its bytes. Check UTF-32LE before UTF-16LE.
func rawCharsetHint(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte("\x00\x00\xfe\xff")), bytes.HasPrefix(data, []byte("\xff\xfe\x00\x00")):
		return "UTF-32"
	case bytes.HasPrefix(data, []byte("\xfe\xff")), bytes.HasPrefix(data, []byte("\xff\xfe")):
		return "UTF-16"
	case bytes.HasPrefix(data, []byte("\xef\xbb\xbf")):
		return "UTF-8"
	default:
		return ""
	}
}

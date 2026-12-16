package tools

import (
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const maxFile = 1 << 20

// Shared by direct reads/writes, directory listings, search and skill references.
func protectedName(part string) bool {
	name := strings.ToLower(strings.TrimRight(part, " ."))
	return name == ".git" || name == ".gcoder" || name == ".ssh" || name == ".env" ||
		strings.HasPrefix(name, ".env.") && name != ".env.example"
}

// Reject symlinks even inside the root so a protected name cannot be aliased.
func checkPath(root *os.Root, path string) error {
	if !fs.ValidPath(path) || path == "." || strings.ContainsAny(path, `:\`) || !filepath.IsLocal(path) {
		return errors.New("use a workspace-relative file path with forward slashes")
	}
	var prefix string
	for _, part := range strings.Split(path, "/") {
		if protectedName(part) {
			return errors.New("protected workspace path")
		}
		prefix = filepath.Join(prefix, part)
		info, err := root.Lstat(prefix)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return errors.New("symlinks are not supported")
		}
		if prefix == filepath.FromSlash(path) && !info.Mode().IsRegular() {
			return errors.New("expected regular file")
		}
	}
	return nil
}

func load(root *os.Root, path string) (string, error) {
	if err := checkPath(root, path); err != nil {
		return "", err
	}
	f, err := root.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil {
		return "", err
	}
	if len(b) > maxFile || !utf8.Valid(b) || strings.IndexByte(string(b), 0) >= 0 {
		return "", errors.New("expected UTF-8 text up to 1 MiB")
	}
	return string(b), nil
}

func save(root *os.Root, path, text string) error {
	if err := checkPath(root, path); err != nil {
		return err
	}
	if len(text) > maxFile || strings.ContainsRune(text, 0) {
		return errors.New("expected text up to 1 MiB")
	}
	dir := filepath.Dir(path)
	if err := root.MkdirAll(dir, 0755); err != nil {
		return err
	}
	mode := fs.FileMode(0644)
	if info, err := root.Stat(path); err == nil {
		mode = info.Mode().Perm()
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	temp := filepath.Join(dir, ".gcoder-"+rand.Text())
	f, err := root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	defer root.Remove(temp)
	_, err = f.WriteString(text)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return root.Rename(temp, path)
}

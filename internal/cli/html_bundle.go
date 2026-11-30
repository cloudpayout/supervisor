package cli

import (
	"archive/tar"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

// ResolveHTMLParent maps --output to an existing writable parent directory (022 FR-003, FR-009).
// printPrefix is empty when the default working directory is used, so the printed
// path is only the bundle folder name. Otherwise it is the trimmed flag value.
func ResolveHTMLParent(cwd string, outputSet bool, flag string) (parent, printPrefix string, err error) {
	if !outputSet {
		if err := requireWritableDir(cwd); err != nil {
			return "", "", err
		}
		return cwd, "", nil
	}
	printed := strings.TrimSpace(flag)
	if printed == "" {
		return "", "", errors.New("output path required")
	}
	if filepath.IsAbs(printed) {
		parent = filepath.Clean(printed)
	} else {
		parent = filepath.Clean(filepath.Join(cwd, printed))
	}
	if err := requireWritableDir(parent); err != nil {
		return "", "", err
	}
	return parent, printed, nil
}

func requireWritableDir(dir string) error {
	st, err := os.Stat(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("output parent missing: %s", dir)
		}
		return err
	}
	if !st.IsDir() {
		return fmt.Errorf("output is not a directory: %s", dir)
	}
	f, err := os.CreateTemp(dir, ".html-write-*")
	if err != nil {
		return fmt.Errorf("output is not writable: %s", dir)
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return nil
}

// HostDirFromURL is the host-based bundle directory name (022 FR-006).
func HostDirFromURL(pageURL string) string {
	u, err := url.Parse(pageURL)
	if err != nil || u.Hostname() == "" {
		return "document"
	}
	name := strings.ToLower(u.Hostname())
	if port := u.Port(); port != "" && !defaultPort(u.Scheme, port) {
		name = name + "-" + port
	}
	name = sanitizeDirName(name)
	if name == "" || name == "." || name == ".." {
		return "document"
	}
	return name
}

func defaultPort(scheme, port string) bool {
	return (scheme == "http" && port == "80") || (scheme == "https" && port == "443")
}

func sanitizeDirName(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '-':
			b.WriteRune(r)
		case unicode.IsSpace(r), r == ':', r == '/', r == '\\':
			b.WriteByte('-')
		default:
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-.")
}

type bundleManifest struct {
	PageURL string `json:"page_url"`
}

// PublishHTMLBundle unpacks a tar into a new host-named directory under parent (022 FR-008, FR-011).
// An existing directory is left unchanged. On failure the temporary tree is removed.
func PublishHTMLBundle(parent, printPrefix string, payload []byte, now time.Time) (printed string, err error) {
	pageURL, err := pageURLFromTar(payload)
	if err != nil {
		return "", err
	}
	base := HostDirFromURL(pageURL)
	tmp, err := os.MkdirTemp(parent, ".html-save-*")
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil && tmp != "" {
			os.RemoveAll(tmp)
		}
	}()
	if err = unpackTar(tmp, payload); err != nil {
		return "", err
	}
	if _, statErr := os.Stat(filepath.Join(tmp, "index.html")); statErr != nil {
		err = errors.New("bundle missing index.html")
		return "", err
	}
	_ = os.MkdirAll(filepath.Join(tmp, "frames"), 0o755)
	_ = os.MkdirAll(filepath.Join(tmp, "assets"), 0o755)

	var final string
	for n := 0; n < 1000; n++ {
		name := bundleDirName(base, now, n)
		dest := filepath.Join(parent, name)
		if _, statErr := os.Lstat(dest); statErr == nil {
			continue
		} else if !errors.Is(statErr, os.ErrNotExist) {
			err = statErr
			return "", err
		}
		if renErr := os.Rename(tmp, dest); renErr != nil {
			if errors.Is(renErr, os.ErrExist) {
				continue
			}
			err = renErr
			return "", err
		}
		final = name
		err = nil
		break
	}
	if final == "" {
		err = errors.New("no unused bundle directory name")
		return "", err
	}
	if printPrefix == "" {
		return final, nil
	}
	return filepath.Join(printPrefix, final), nil
}

func bundleDirName(base string, now time.Time, n int) string {
	if n == 0 {
		return base
	}
	stamp := now.Local().Format("20060102-150405")
	if n == 1 {
		return base + "-" + stamp
	}
	return fmt.Sprintf("%s-%s-%d", base, stamp, n)
}

func pageURLFromTar(payload []byte) (string, error) {
	tr := tar.NewReader(bytes.NewReader(payload))
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("invalid bundle: %w", err)
		}
		if hdr.Name != "manifest.json" {
			continue
		}
		var man bundleManifest
		if err := json.NewDecoder(io.LimitReader(tr, hdr.Size)).Decode(&man); err != nil {
			return "", fmt.Errorf("invalid bundle manifest: %w", err)
		}
		return man.PageURL, nil
	}
	return "", errors.New("bundle missing manifest.json")
}

func unpackTar(dir string, payload []byte) error {
	tr := tar.NewReader(bytes.NewReader(payload))
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return fmt.Errorf("invalid bundle: %w", err)
		}
		name := pathCleanBundle(hdr.Name)
		if name == "" {
			return errors.New("invalid bundle path")
		}
		dest := filepath.Join(dir, name)
		if !strings.HasPrefix(dest, filepath.Clean(dir)+string(os.PathSeparator)) && filepath.Clean(dest) != filepath.Clean(dir) {
			return errors.New("invalid bundle path")
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(dest, 0o755); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
				return err
			}
			f, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
			if err != nil {
				return err
			}
			if _, err := io.Copy(f, io.LimitReader(tr, hdr.Size)); err != nil {
				f.Close()
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
		default:
			return errors.New("invalid bundle entry")
		}
	}
}

func pathCleanBundle(name string) string {
	name = strings.TrimPrefix(name, "./")
	if name == "" || strings.Contains(name, "..") || filepath.IsAbs(name) {
		return ""
	}
	clean := filepath.ToSlash(filepath.Clean(name))
	if clean == "." || strings.HasPrefix(clean, "../") || strings.Contains(clean, "/../") {
		return ""
	}
	return filepath.FromSlash(clean)
}

package plugin

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func extractTarGz(tarPath, destDir string) error {
	f, err := os.Open(tarPath)
	if err != nil {
		return err
	}
	defer f.Close()

	gzr, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("creating gzip reader: %w", err)
	}
	defer gzr.Close()

	root := filepath.Clean(destDir)
	tr := tar.NewReader(gzr)
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("reading tar entry: %w", err)
		}

		if err := extractTarEntry(root, header, tr); err != nil {
			return err
		}
	}
	return nil
}

// extractTarEntry writes one tar entry below root and refuses entries that
// resolve outside it. The root itself is allowed only as a directory, as in
// "tar -C dir .".
func extractTarEntry(root string, header *tar.Header, tr *tar.Reader) error {
	target := filepath.Join(root, header.Name)
	if target == root && header.Typeflag == tar.TypeDir {
		return os.MkdirAll(root, os.FileMode(header.Mode))
	}
	// Keep this check inline: CodeQL's go/zipslip query accepts it as a guard
	// only where it dominates every later use of target.
	if !strings.HasPrefix(target, root+string(os.PathSeparator)) {
		return fmt.Errorf("invalid tar entry path: %s", header.Name)
	}

	switch header.Typeflag {
	case tar.TypeDir:
		return os.MkdirAll(target, os.FileMode(header.Mode))
	case tar.TypeReg:
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		outFile, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(header.Mode))
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(outFile, tr)
		closeErr := outFile.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	default:
		return nil
	}
}

func moveDir(src, dst string) error {
	err := os.Rename(src, dst)
	if err == nil {
		return nil
	}
	if !errors.Is(err, syscall.EXDEV) {
		return err
	}
	if cpErr := copyDir(src, dst); cpErr != nil {
		return cpErr
	}
	return osRemoveAll(src)
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		targetPath, err := copyTarget(src, dst, path)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return copyLink(path, targetPath)
		}
		if info.IsDir() {
			return os.MkdirAll(targetPath, info.Mode())
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		return copyFile(path, targetPath, info.Mode())
	})
}

// copyTarget returns where path, found below src, belongs below dst. Only the
// part of path relative to src is used, and it must not lead out of dst.
func copyTarget(src, dst, path string) (string, error) {
	rel, err := filepath.Rel(src, path)
	if err != nil {
		return "", err
	}
	if !filepath.IsLocal(rel) {
		return "", fmt.Errorf("path %q is outside the source directory %q", path, src)
	}
	return filepath.Join(dst, rel), nil
}

// copyLink recreates a symlink as written. checkTreeSymlinks decides afterwards
// whether it is acceptable.
func copyLink(src, dst string) error {
	target, err := os.Readlink(src)
	if err != nil {
		return err
	}
	return os.Symlink(target, dst)
}

// checkTreeSymlinks fails if any symlink under root does not resolve to
// something inside root.
func checkTreeSymlinks(root string) error {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	return filepath.WalkDir(realRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.Type()&fs.ModeSymlink == 0 {
			return err
		}
		return checkLink(realRoot, path)
	})
}

func checkLink(root, link string) error {
	name, err := filepath.Rel(root, link)
	if err != nil {
		return err
	}
	target, err := filepath.EvalSymlinks(link)
	if err != nil {
		return fmt.Errorf("symlink %q cannot be resolved: %w", name, err)
	}
	inside, err := filepath.Rel(root, target)
	if err != nil || !filepath.IsLocal(inside) {
		return fmt.Errorf("symlink %q resolves outside the plugin directory", name)
	}
	return nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}

	_, cpErr := io.Copy(out, in)
	closeErr := out.Close()
	if cpErr != nil {
		return cpErr
	}
	return closeErr
}

package updater

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	// checksumsFileName is the release asset that lists the SHA-256 of each
	// binary in `sha256sum` format.
	checksumsFileName = "SHA256SUMS"

	// checksumBinaryMarker precedes the file name when sha256sum ran in binary mode.
	checksumBinaryMarker = "*"
	// checksumLineFields is the digest followed by the file name.
	checksumLineFields = 2
)

var (
	errUnsupportedPlatform = errors.New("no release is published for this platform")
	errChecksumsMissing    = errors.New("the release's " + checksumsFileName + " could not be read")
	errChecksumNotListed   = errors.New("no checksum listed in " + checksumsFileName)
	errChecksumDuplicate   = errors.New("more than one checksum listed in " + checksumsFileName)
	errChecksumInvalid     = errors.New("invalid checksum in " + checksumsFileName)
	errChecksumMismatch    = errors.New("checksum mismatch")

	// releaseAssets maps each GOOS/GOARCH that releases are built for to its
	// asset name. Keep it in step with the platforms built in taskfile.yml.
	releaseAssets = map[string]string{
		"linux/amd64":  unixBinaryName,
		"darwin/arm64": unixBinaryName + "-darwin-arm64",
		"darwin/amd64": unixBinaryName + "-darwin-amd64",
	}
)

// releaseAssetName returns the release asset built for the given platform.
func releaseAssetName(goos, goarch string) (string, error) {
	platform := goos + "/" + goarch
	asset, ok := releaseAssets[platform]
	if !ok {
		return "", fmt.Errorf("%w: %s", errUnsupportedPlatform, platform)
	}

	return asset, nil
}

// verifyDownloadedBinary confirms that the file at path has the SHA-256 that the
// checksum file lists for asset. Anything short of a match is an error.
func verifyDownloadedBinary(path, asset, checksumsPath string) error {
	actual, err := fileSHA256(path)
	if err != nil {
		return fmt.Errorf("downloaded binary missing or unreadable: %w", err)
	}

	checksums, err := readFile(checksumsPath)
	if err != nil {
		return fmt.Errorf("%w: %w", errChecksumsMissing, err)
	}

	expected, err := findChecksum(string(checksums), asset)
	if err != nil {
		return err
	}
	if actual != expected {
		return fmt.Errorf("%w for %s: expected %s, got %s", errChecksumMismatch, asset, expected, actual)
	}

	return nil
}

// findChecksum returns the lowercase hex SHA-256 listed for asset. An asset
// listed more than once is refused, because nothing says which line is right.
func findChecksum(checksums, asset string) (string, error) {
	listed := listedDigests(checksums, asset)
	if len(listed) == 0 {
		return "", fmt.Errorf("%w for %s", errChecksumNotListed, asset)
	}
	if len(listed) > 1 {
		return "", fmt.Errorf("%w for %s", errChecksumDuplicate, asset)
	}

	digest, err := hex.DecodeString(listed[0])
	if err != nil || len(digest) != sha256.Size {
		return "", fmt.Errorf("%w for %s", errChecksumInvalid, asset)
	}

	return hex.EncodeToString(digest), nil
}

// listedDigests returns the digest field of every line that names asset.
func listedDigests(checksums, asset string) []string {
	var listed []string
	for _, line := range strings.Split(checksums, "\n") {
		fields := strings.Fields(line)
		if len(fields) == checksumLineFields && strings.TrimPrefix(fields[1], checksumBinaryMarker) == asset {
			listed = append(listed, fields[0])
		}
	}

	return listed
}

func fileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() {
		_ = file.Close()
	}()

	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}

	return hex.EncodeToString(hash.Sum(nil)), nil
}

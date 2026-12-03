// Package video keeps what a scenario's desktop showed as a video: H.264 in
// an MP4 file, which plays wherever a video plays. Cisco's OpenH264 encodes
// it: axx downloads Cisco's build from Cisco the first time it keeps a video,
// as Cisco's binary license has it, and the packs' videos setting (never)
// turns it off. OpenH264 Video Codec provided by Cisco Systems, Inc.
package video

import (
	"bytes"
	"compress/bzip2"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/nimbusxr/axx/internal/npm"
)

// Credit is the line Cisco's binary license asks of software that uses
// OpenH264, wherever it says how to turn the codec off.
const Credit = "OpenH264 Video Codec provided by Cisco Systems, Inc."

// openh264Version is the OpenH264 release axx downloads.
const openh264Version = "2.7.0"

// openh264URL is where Cisco publishes its builds of OpenH264.
var openh264URL = "https://ciscobinary.openh264.org/"

// openh264Builds are Cisco's builds of the release for each OS and
// architecture, with the SHA-256 of each file as Cisco serves it.
var openh264Builds = map[string]struct{ file, sha256 string }{
	"darwin/amd64":  {"libopenh264-2.7.0-mac-x64.dylib.bz2", "ad0da308841f532c14eaf6aee7c2284761862c834561ad2b7af1bfaae13b9130"},
	"darwin/arm64":  {"libopenh264-2.7.0-mac-arm64.dylib.bz2", "c9f2338359093a3e0628e01717be373c6948994a6070a706d303f052013e2b5f"},
	"linux/amd64":   {"libopenh264-2.7.0-linux64.8.so.bz2", "44ad0dd2c5af2bac84d26f89f2eb4e268708b8739323d15d33837f7221ce4980"},
	"linux/arm64":   {"libopenh264-2.7.0-linux-arm64.8.so.bz2", "74c7a1d02003d80daf2b4bc7bbb02f73e5548debd4c158b495e1f83d80ebd136"},
	"windows/amd64": {"openh264-2.7.0-win64.dll.bz2", "7073fda55e904ac515f787d9728c4bcf9965ec7c91c9f84eae3f260ef9b9b37c"},
	"windows/arm64": {"openh264-2.7.0-win-arm64.dll.bz2", "ec1b54b99089654cc58e0065ca6c65fc2f422f7956e2aec802c271704fa10e36"},
}

// library is OpenH264, loaded: the functions that make and free an encoder,
// and a decoder.
type library struct {
	create, destroy               uintptr
	createDecoder, destroyDecoder uintptr
}

var (
	loaded    *library
	loadErr   error
	loadOnce  sync.Once
	cacheRoot = defaultCacheRoot
)

// load is OpenH264 for this OS, downloaded from Cisco on first use into
// axx's cache and checked against its known digest.
func load() (*library, error) {
	loadOnce.Do(func() {
		var path string
		if path, loadErr = fetch(cacheRoot()); loadErr == nil {
			loaded, loadErr = open(path)
		}
	})
	return loaded, loadErr
}

func defaultCacheRoot() string {
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	return filepath.Join(base, "axx", "openh264", openh264Version)
}

// fetch is the path of OpenH264 in dir, downloaded from Cisco when it is not
// there yet.
func fetch(dir string) (string, error) {
	build, ok := openh264Builds[runtime.GOOS+"/"+runtime.GOARCH]
	if !ok {
		return "", fmt.Errorf("no build of OpenH264 from Cisco for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	path := filepath.Join(dir, strings.TrimSuffix(build.file, ".bz2"))
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	// npm.Fetch tries the download again when the network or Cisco's server fails it, for
	// these two minutes at most: one failed lookup of Cisco's host should not cost a run
	// its videos.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	body, err := npm.Fetch(ctx, openh264URL+build.file)
	if err != nil {
		return "", fmt.Errorf("cannot download OpenH264 from Cisco: %w", err)
	}
	if sum := sha256.Sum256(body); hex.EncodeToString(sum[:]) != build.sha256 {
		return "", fmt.Errorf("the OpenH264 Cisco served (%s) is not the build axx knows: its SHA-256 is %x", build.file, sum)
	}
	lib, err := io.ReadAll(bzip2.NewReader(bytes.NewReader(body)))
	if err != nil {
		return "", fmt.Errorf("cannot unpack OpenH264: %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, ".openh264-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(lib); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Chmod(tmp.Name(), 0o755); err != nil {
		return "", err
	}
	if err := place(tmp.Name(), path); err != nil {
		return "", err
	}
	return path, nil
}

// place moves the library downloaded to tmp to path. Another axx, or another test package of
// the same run, may have placed it meanwhile, from the same verified build: the first is kept,
// as Windows cannot replace a library a process has loaded.
func place(tmp, path string) error {
	if err := os.Rename(tmp, path); err != nil {
		if _, statErr := os.Stat(path); statErr == nil {
			return nil
		}
		return err
	}
	return nil
}

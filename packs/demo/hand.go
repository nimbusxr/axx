package demo

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/nimbusxr/axx/internal/mirror"
	"github.com/nimbusxr/axx/internal/npm"
)

// The hand that works a phone on the stage is a model of a hand, turned and
// posed as the stage needs it (stage/hand.js): the generic hand the W3C's
// Immersive Web group publishes for WebXR (MIT, Amazon), drawn with three.js
// (MIT, the three.js authors). Neither is distributed with axx: both are
// downloaded the first time a demo has a phone that is touched, into axx's
// cache, and checked against what is pinned here. A machine that cannot get
// them makes its demo with a pointer instead, and says so.
//
// To upgrade three.js, change its version and its integrity (`npm view
// three@<version> dist.integrity`); to take a later hand, the commit and the
// file's SHA-256. Then run the pack's browser tests: the stage reads the
// hand's joints by their WebXR names, and poses them from how they stand at
// rest.
const (
	threeVersion   = "0.187.0"
	threeIntegrity = "sha512-Qiu7R+Cmh8CstZsY1uJOSWnVlfo7ZtNLV7mF8Jltk3LB3AtDu9cRZlcnRKkAk8Y4z6KKw35z7Y7Urd7jWY8etA=="
	// handCommit is the commit of github.com/immersive-web/webxr-input-profiles
	// the hand is taken at, and handSum the SHA-256 of its file there.
	handCommit = "f4992299601614adbfefd398dc8e281556bb7444"
	handPath   = "/immersive-web/webxr-input-profiles/raw/" + handCommit + "/packages/assets/profiles/generic-hand/right.glb"
	handSum    = "291790c14f7f88a7f9bd35330c47392ed8e8d395ae6728f4bb7089f1bc1f2b96"
)

// handWait is how long the hand's files may take to come: a demo does not
// wait long for what it can do without.
const handWait = 45 * time.Second

// handFiles is the folder in axx's cache with what draws the hand:
// three.module.js and three.core.js, three.js's library (from the npm
// registry, or the mirror npm_config_registry names), and hand.glb, the
// hand (from GitHub, or the mirror AXX_GITHUB_URL names).
func handFiles(ctx context.Context, downloading func()) (string, error) {
	dir := filepath.Join(npm.CacheDir("demo"), "hand-"+threeVersion+"-"+handCommit[:12])
	if _, err := os.Stat(filepath.Join(dir, "hand.glb")); err == nil {
		return dir, nil
	}
	if downloading != nil {
		downloading()
	}
	ctx, cancel := context.WithTimeout(ctx, handWait)
	defer cancel()
	library, err := npm.Fetch(ctx, fmt.Sprintf("%s/three/-/three-%s.tgz", npm.Registry(), threeVersion))
	if err != nil {
		return "", fmt.Errorf("cannot download three.js %s: %w\n  npm_config_registry points the download at a mirror of npm's registry", threeVersion, err)
	}
	if got := npm.Integrity(library); got != threeIntegrity {
		return "", fmt.Errorf("three %s: integrity %s does not match the pinned %s", threeVersion, got, threeIntegrity)
	}
	hand, err := npm.Fetch(ctx, mirror.GitHub(handPath))
	if err != nil {
		return "", fmt.Errorf("cannot download the hand's model: %w (%s)", mirror.RedactErr(err), mirror.GitHubHelp())
	}
	if sum := sha256.Sum256(hand); hex.EncodeToString(sum[:]) != handSum {
		return "", fmt.Errorf("the hand's model: SHA-256 %s does not match the pinned %s", hex.EncodeToString(sum[:]), handSum)
	}
	// Whole or not at all: another axx may be unpacking them too.
	part := fmt.Sprintf("%s.%d.part", dir, os.Getpid())
	if err := os.MkdirAll(part, 0o755); err != nil {
		return "", err
	}
	defer os.RemoveAll(part)
	for _, name := range []string{"three.module.js", "three.core.js"} {
		if err := npm.UnpackFile(library, "package/build/"+name, filepath.Join(part, name)); err != nil {
			return "", fmt.Errorf("three %s: %w", threeVersion, err)
		}
	}
	if err := os.WriteFile(filepath.Join(part, "hand.glb"), hand, 0o644); err != nil {
		return "", err
	}
	if err := os.Rename(part, dir); err != nil {
		// Another axx got there first.
		if _, serr := os.Stat(filepath.Join(dir, "hand.glb")); serr == nil {
			return dir, nil
		}
		return "", err
	}
	return dir, nil
}

// handCached is handFiles where they are in axx's cache already, and ""
// where they are not: a show downloads nothing as it starts.
func handCached() string {
	dir := filepath.Join(npm.CacheDir("demo"), "hand-"+threeVersion+"-"+handCommit[:12])
	if _, err := os.Stat(filepath.Join(dir, "hand.glb")); err != nil {
		return ""
	}
	return dir
}

// touched reports whether a take has a phone, a tablet or a folding phone that was touched: what the hand
// is for.
func touched(take *Take) bool {
	for _, shot := range take.Footage {
		if slices.Contains(devices, shot.Surface) && len(shot.Pointer) == 2 {
			return true
		}
	}
	return false
}

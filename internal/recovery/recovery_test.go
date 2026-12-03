package recovery

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha512"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"coldrelease/internal/testrepo"
	"github.com/theupdateframework/go-tuf/v2/metadata"
)

type fixture struct {
	dir   string
	kit   string
	state string
	now   time.Time
	repo  *testrepo.Repository
}

func newFixture(t *testing.T, floor int64) fixture {
	t.Helper()
	dir := t.TempDir()
	now := time.Now().UTC()
	repo, err := testrepo.New(now.Add(48 * time.Hour))
	must(t, err)
	f := fixture{dir: dir, kit: filepath.Join(dir, "kit"), state: filepath.Join(dir, "state"), now: now, repo: repo}
	must(t, repo.WriteKit(f.kit, floor))
	must(t, Init(f.kit, f.state))
	return f
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func requireError(t *testing.T, err error, match string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), match) {
		t.Fatalf("want error containing %q, got %v", match, err)
	}
}

func (f fixture) publish(t *testing.T, name string, version, sequence int64, image string) (string, string) {
	t.Helper()
	dir := filepath.Join(f.dir, name)
	imagePath, err := f.repo.WriteRelease(dir, testrepo.Release{
		Version: version, Sequence: sequence, Expires: f.now.Add(time.Hour), Image: []byte(image),
	})
	must(t, err)
	return dir, imagePath
}

func TestVerifyAndRepeat(t *testing.T) {
	for _, consistent := range []bool{true, false} {
		t.Run(map[bool]string{true: "consistent", false: "plain"}[consistent], func(t *testing.T) {
			f := newFixture(t, 2)
			if !consistent {
				f.repo.Root.Signed.Version++
				f.repo.Root.Signed.ConsistentSnapshot = false
				f.repo.Root.ClearSignatures()
			}
			dir, _ := f.publish(t, "current", 2, 2, testrepo.Data)
			got, err := Verify(f.state, dir)
			must(t, err)
			digest := sha512.Sum512([]byte(testrepo.Data))
			if got.Sequence != 2 || got.Project != testrepo.Project || got.SHA512 != hex.EncodeToString(digest[:]) || got.Size != int64(len(testrepo.Data)) || got.Expires.IsZero() {
				t.Fatalf("unexpected receipt: %+v", got)
			}
			out, err := os.ReadFile(got.Path)
			must(t, err)
			if !bytes.Equal(out, []byte(testrepo.Data)) {
				t.Fatal("published image does not match the authenticated bytes")
			}
			info, err := os.Stat(got.Path)
			must(t, err)
			if info.Mode().Perm() != 0400 {
				t.Fatalf("image permissions %o", info.Mode().Perm())
			}
			again, err := Verify(f.state, dir)
			must(t, err)
			if got != again {
				t.Fatalf("retry changed receipt: %+v", again)
			}
			status, err := Inspect(f.state)
			must(t, err)
			if status.Sequence != got.Sequence || status.SHA512 != got.SHA512 || status.RootVersion != got.RootVersion {
				t.Fatalf("receipt missing from state: %+v", status)
			}
		})
	}
}

func TestRejectUntrustedInput(t *testing.T) {
	for _, example := range []struct {
		name  string
		want  string
		edit  func(*testing.T, fixture, *testrepo.Release)
		alter func(*testing.T, string, string)
	}{
		{name: "kit-floor", want: "minimum 2", edit: func(t *testing.T, f fixture, r *testrepo.Release) { r.Sequence = 1 }},
		{name: "wrong-project", want: "expected \"example-recovery\"", edit: func(t *testing.T, f fixture, r *testrepo.Release) { r.Project = "other" }},
		{name: "threshold", want: "not enough signatures", edit: func(t *testing.T, f fixture, r *testrepo.Release) { r.TargetsVotes = 1 }},
		{name: "signed-manifest-mismatch", want: "digest differs", edit: func(t *testing.T, f fixture, r *testrepo.Release) { r.ManifestSHA512 = strings.Repeat("a", 128) }},
		{name: "expired", want: "expired", edit: func(t *testing.T, f fixture, r *testrepo.Release) { r.Expires = f.now.Add(-time.Minute) }},
		{name: "tampered-image", want: "digest mismatch", alter: func(t *testing.T, dir, path string) {
			must(t, os.WriteFile(path, bytes.Repeat([]byte("X"), len(testrepo.Data)), 0600))
		}},
		{name: "truncated-image", want: "length mismatch", alter: func(t *testing.T, dir, path string) {
			must(t, os.Truncate(path, 1))
		}},
		{name: "oversized-image", want: "length mismatch", alter: func(t *testing.T, dir, path string) {
			must(t, os.Truncate(path, int64(len(testrepo.Data)+100)))
		}},
		{name: "outside-symlink", want: "open image", alter: func(t *testing.T, dir, path string) {
			outside := filepath.Join(t.TempDir(), "outside")
			must(t, os.WriteFile(outside, []byte(testrepo.Data), 0600))
			must(t, os.Remove(path))
			must(t, os.Symlink(outside, path))
		}},
		{name: "fifo", want: "not a regular file", alter: func(t *testing.T, dir, path string) {
			must(t, os.Remove(path))
			must(t, syscall.Mkfifo(path, 0600))
		}},
		{name: "oversized-metadata", want: "exceeds", alter: func(t *testing.T, dir, path string) {
			must(t, os.Truncate(filepath.Join(dir, "metadata", "timestamp.json"), metadataLimit+1))
		}},
		{name: "snapshot-mismatch", want: "mismatch", alter: func(t *testing.T, dir, path string) {
			p := filepath.Join(dir, "metadata", "2.snapshot.json")
			data, err := os.ReadFile(p)
			must(t, err)
			data[len(data)-3] ^= 1
			must(t, os.WriteFile(p, data, 0600))
		}},
	} {
		t.Run(example.name, func(t *testing.T) {
			f := newFixture(t, 2)
			release := testrepo.Release{Version: 2, Sequence: 2, Expires: f.now.Add(time.Hour), Image: []byte(testrepo.Data)}
			if example.edit != nil {
				example.edit(t, f, &release)
			}
			dir := filepath.Join(f.dir, "candidate")
			image, err := f.repo.WriteRelease(dir, release)
			must(t, err)
			if example.alter != nil {
				example.alter(t, dir, image)
			}
			result, err := Verify(f.state, dir)
			requireError(t, err, example.want)
			if result != (Receipt{}) {
				t.Fatalf("rejected image produced a receipt: %+v", result)
			}
			status, err := Inspect(f.state)
			must(t, err)
			if status.Sequence != 0 {
				t.Fatalf("rejected image advanced release checkpoint: %+v", status)
			}
			for _, pattern := range []string{"verified-*", ".image-*", ".tuf-*"} {
				matches, err := filepath.Glob(filepath.Join(f.state, pattern))
				must(t, err)
				if len(matches) != 0 {
					t.Fatalf("rejected image left artifacts: %v", matches)
				}
			}
		})
	}
}

func TestMetadataAndReleaseRollback(t *testing.T) {
	f := newFixture(t, 1)
	old, _ := f.publish(t, "old", 1, 1, "old")
	current, _ := f.publish(t, "current", 2, 2, "current")
	_, err := Verify(f.state, current)
	must(t, err)
	_, err = Verify(f.state, old)
	requireError(t, err, "version")
	repacked, _ := f.publish(t, "repacked", 3, 1, "old")
	_, err = Verify(f.state, repacked)
	requireError(t, err, "release rollback")
	reused, _ := f.publish(t, "reused", 4, 2, "different image")
	_, err = Verify(f.state, reused)
	requireError(t, err, "already used for different image bytes")
	newer, _ := f.publish(t, "newer", 5, 3, "new image")
	_, err = Verify(f.state, newer)
	must(t, err)
}

func TestObservedRootSurvivesMissingImageAndMetadata(t *testing.T) {
	f := newFixture(t, 1)
	previous, _ := f.publish(t, "previous", 1, 1, "old")
	_, err := Verify(f.state, previous)
	must(t, err)
	must(t, f.repo.RotateTargets())
	current, _ := f.publish(t, "current", 2, 2, "new")
	timestamp := filepath.Join(current, "metadata", "timestamp.json")
	saved, err := os.ReadFile(timestamp)
	must(t, err)
	must(t, os.Remove(timestamp))
	_, err = Verify(f.state, current)
	requireError(t, err, "timestamp.json")
	status, err := Inspect(f.state)
	must(t, err)
	if status.RootVersion != 2 || status.Sequence != 1 {
		t.Fatalf("lost rotation or advanced release unexpectedly: %+v", status)
	}
	_, err = Verify(f.state, previous)
	if err == nil {
		t.Fatal("previous targets key remained authorized")
	}
	must(t, os.WriteFile(timestamp, saved, 0600))
	_, err = Verify(f.state, current)
	must(t, err)
}

func TestClassicalRootRotationRejected(t *testing.T) {
	f := newFixture(t, 1)
	role := f.repo.Root.Signed.Roles[metadata.TARGETS]
	original := role.KeyIDs[0]
	must(t, f.repo.Root.Signed.RevokeKey(original, metadata.TARGETS))
	pub, _, err := ed25519.GenerateKey(nil)
	must(t, err)
	key, err := metadata.KeyFromPublicKey(pub)
	must(t, err)
	must(t, f.repo.Root.Signed.AddKey(key, metadata.TARGETS))
	f.repo.Root.Signed.Version++
	dir, _ := f.publish(t, "candidate", 2, 2, "new")
	_, err = Verify(f.state, dir)
	requireError(t, err, "only ML-DSA-65")
	status, err := Inspect(f.state)
	must(t, err)
	if status.RootVersion != 1 {
		t.Fatalf("rejected root changed state to version %d", status.RootVersion)
	}
}

func TestPublishFailureCanRetrySameBytes(t *testing.T) {
	f := newFixture(t, 1)
	dir, _ := f.publish(t, "current", 1, 1, testrepo.Data)
	digest := sha512.Sum512([]byte(testrepo.Data))
	output := filepath.Join(f.state, "verified-"+hex.EncodeToString(digest[:])+".img")
	must(t, os.Mkdir(output, 0700))
	fallbacks := 0
	_, err := VerifyMirrors(f.state, []string{dir, dir}, 0, func(string, error) { fallbacks++ })
	requireError(t, err, "publish verified image")
	if fallbacks != 0 {
		t.Fatal("local publication failure attempted mirror fallback")
	}
	status, err := Inspect(f.state)
	must(t, err)
	if status.Sequence != 1 {
		t.Fatalf("release checkpoint did not survive publication failure: %+v", status)
	}
	must(t, os.Remove(output))
	_, err = Verify(f.state, dir)
	must(t, err)
}

func TestIncidentFloorAndMirrorFallback(t *testing.T) {
	f := newFixture(t, 1)
	older, _ := f.publish(t, "older", 1, 1, "an authorized but insufficient release")
	current, _ := f.publish(t, "current", 2, 2, "the intended recovery release")
	var rejected []string
	receipt, err := VerifyMirrors(f.state, []string{older, current}, 2, func(path string, err error) {
		rejected = append(rejected, path)
		requireError(t, err, "below requested minimum 2")
		// No other verifier can open the state between mirror attempts.
		_, lockErr := Inspect(f.state)
		requireError(t, lockErr, "lock state")
	})
	must(t, err)
	if len(rejected) != 1 || rejected[0] != older || receipt.Sequence != 2 {
		t.Fatalf("wrong fallback or receipt: %v, %+v", rejected, receipt)
	}
	_, err = VerifyMirrors(f.state, []string{older}, 1, nil)
	requireError(t, err, "version")
}

func TestFailedIncidentFloorKeepsPolicy(t *testing.T) {
	f := newFixture(t, 2)
	older, _ := f.publish(t, "older", 1, 1, "old image")
	_, err := VerifyMirrors(f.state, []string{older}, 1, nil)
	requireError(t, err, "trust kit policy (minimum 2)")
	current, _ := f.publish(t, "current", 2, 2, "current image")
	receipt, err := VerifyMirrors(f.state, []string{current}, 3, nil)
	requireError(t, err, "below requested minimum 3")
	if receipt != (Receipt{}) {
		t.Fatalf("rejected release produced a receipt: %+v", receipt)
	}
	status, err := Inspect(f.state)
	must(t, err)
	if status.Policy.MinimumSequence != 2 || status.Sequence != 0 {
		t.Fatalf("transient floor changed durable release policy: %+v", status)
	}
	receipt, err = Verify(f.state, current)
	must(t, err)
	if receipt.Sequence != 2 {
		t.Fatalf("unexpected release after failed request: %+v", receipt)
	}
}

func TestRootRotationPersistsAcrossFallback(t *testing.T) {
	f := newFixture(t, 1)
	old, _ := f.publish(t, "old", 1, 1, "old image")
	must(t, f.repo.RotateTargets())
	incomplete, _ := f.publish(t, "incomplete", 2, 2, "next image")
	must(t, os.Remove(filepath.Join(incomplete, "metadata", "timestamp.json")))
	current, _ := f.publish(t, "current", 2, 2, "next image")
	var rejected []string
	receipt, err := VerifyMirrors(f.state, []string{incomplete, old, current}, 2, func(path string, _ error) {
		rejected = append(rejected, path)
	})
	must(t, err)
	if len(rejected) != 2 || rejected[0] != incomplete || rejected[1] != old || receipt.RootVersion != 2 {
		t.Fatalf("unexpected fallback through root rotation: %v, %+v", rejected, receipt)
	}
}

func TestStateAccessAndClock(t *testing.T) {
	f := newFixture(t, 1)
	dir, _ := f.publish(t, "current", 1, 1, testrepo.Data)
	requireError(t, Init(f.kit, f.state), "choose an unused path")
	lock, saved, err := openState(f.state)
	must(t, err)
	_, err = Verify(f.state, dir)
	requireError(t, err, "lock state")
	saved.LastChecked = f.now.Add(time.Hour)
	must(t, saved.save(f.state))
	must(t, lock.Close())
	_, err = Verify(f.state, dir)
	requireError(t, err, "clock moved backwards")
	must(t, os.Chmod(f.state, 0755))
	_, err = Verify(f.state, dir)
	requireError(t, err, "mode 0700")
}

func TestManifestFieldNamesAreUnambiguous(t *testing.T) {
	tests := map[string]string{
		`{"project":"first","project":"second"}`:      "duplicate JSON field",
		`{"project":"first","Project":"second"}`:      "unexpected JSON field",
		`{"pro\u006aect":"first","project":"second"}`: "duplicate JSON field",
	}
	for document, want := range tests {
		_, err := parseRelease([]byte(document), Policy{})
		requireError(t, err, want)
	}
}

func FuzzRootPolicy(f *testing.F) {
	f.Add([]byte("{\"signed\":null}"))
	f.Add([]byte("{}"))
	repository, err := testrepo.New(time.Now().Add(time.Hour))
	if err != nil {
		f.Fatal(err)
	}
	root, err := repository.Root.ToBytes(false)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(root)
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) <= metadataLimit {
			_, _ = checkRoot(raw)
		}
	})
}

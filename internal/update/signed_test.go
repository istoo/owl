package update

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// signedRelease is a release of version v whose files are signed by a key
// made for the test, which becomes the embedded one.
func signedRelease(t *testing.T, v string, files map[string]string) *Release {
	t.Helper()
	pub, priv, _ := ed25519.GenerateKey(nil)
	old := signingKey
	signingKey = base64.StdEncoding.EncodeToString(pub)
	t.Cleanup(func() { signingKey = old })
	t.Setenv("OWL_UPDATE_FEED", "")
	var sums strings.Builder
	rel := &Release{Version: v, Assets: map[string]Asset{}}
	for name, body := range files {
		h := sha256.Sum256([]byte(body))
		sums.WriteString(hex.EncodeToString(h[:]) + "  " + name + "\n")
		rel.Assets[name] = Asset{URL: "https://x/" + name, SHA256: hex.EncodeToString(h[:])}
	}
	sig := ed25519.Sign(priv, []byte("owl release "+v+"\n"+sums.String()))
	rel.Signed = &Signed{Sums: sums.String(), Sig: base64.StdEncoding.EncodeToString(sig)}
	return rel
}

func TestSignedReleaseAccepted(t *testing.T) {
	rel := signedRelease(t, "0.1.4000", map[string]string{"owl-linux-amd64": "bin", "owl-darwin-arm64.zip": "zip"})
	if err := rel.verify(); err != nil {
		t.Fatal(err)
	}
	if len(rel.Assets) != 2 {
		t.Fatalf("assets %v", rel.Assets)
	}
}

// A hash the feed gives for itself is replaced by the signed one, and a
// file the signed list doesn't name is dropped.
func TestSignedListGivesTheHash(t *testing.T) {
	rel := signedRelease(t, "0.1.4000", map[string]string{"a": "1"})
	a := rel.Assets["a"]
	a.SHA256 = ""
	rel.Assets["a"] = a
	rel.Assets["extra"] = Asset{URL: "https://evil/extra", SHA256: "00"}
	if err := rel.verify(); err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256([]byte("1"))
	if rel.Assets["a"].SHA256 != hex.EncodeToString(h[:]) {
		t.Fatalf("hash %q", rel.Assets["a"].SHA256)
	}
	if _, ok := rel.Assets["extra"]; ok {
		t.Fatal("an unsigned file stayed")
	}
}

func TestTamperedReleaseRefused(t *testing.T) {
	// signed-era releases (signingOn), so a dropped signature is a refusal
	wasOn := signingOn
	signingOn = true
	t.Cleanup(func() { signingOn = wasOn })
	cases := map[string]func(*Release){
		"feed hash swapped": func(r *Release) {
			a := r.Assets["a"]
			a.SHA256 = strings.Repeat("ab", 32)
			r.Assets["a"] = a
		},
		"signed list swapped": func(r *Release) {
			r.Signed.Sums = strings.Repeat("ab", 32) + "  a\n"
		},
		"signature flipped": func(r *Release) {
			b, _ := base64.StdEncoding.DecodeString(r.Signed.Sig)
			b[0] ^= 1
			r.Signed.Sig = base64.StdEncoding.EncodeToString(b)
		},
		"signature garbage": func(r *Release) { r.Signed.Sig = "zz" },
		"other version":     func(r *Release) { r.Version = "0.1.4001" },
		"signature dropped": func(r *Release) { r.Signed = nil },
	}
	for name, tamper := range cases {
		t.Run(name, func(t *testing.T) {
			rel := signedRelease(t, "0.1.4000", map[string]string{"a": "1"})
			tamper(rel)
			if err := rel.verify(); err == nil {
				t.Fatal("accepted")
			}
		})
	}
}

// Another key's signature is no signature.
func TestSignedByOtherKeyRefused(t *testing.T) {
	rel := signedRelease(t, "0.1.4000", map[string]string{"a": "1"})
	pub, _, _ := ed25519.GenerateKey(nil)
	signingKey = base64.StdEncoding.EncodeToString(pub)
	if rel.verify() == nil {
		t.Fatal("accepted")
	}
}

// Before the first signed release, no signature is asked for; a bad one
// there is still refused.
func TestUnsignedEraNeedsNoSignature(t *testing.T) {
	t.Setenv("OWL_UPDATE_FEED", "")
	old := &Release{Version: "0.1.3000", Assets: map[string]Asset{"a": {SHA256: "ab"}}}
	if err := old.verify(); err != nil {
		t.Fatal(err)
	}
	if old.Assets["a"].SHA256 != "ab" {
		t.Fatal("hash changed")
	}
	// owl's own releases aren't signed yet (signingOn false); with the key in
	// place the signature is asked for from firstSigned on
	wasOn := signingOn
	signingOn = true
	t.Cleanup(func() { signingOn = wasOn })
	first := &Release{Version: firstSigned}
	if first.verify() == nil {
		t.Fatal("the first signed release passed unsigned")
	}
	if (&Release{Version: "0.2.0"}).verify() == nil {
		t.Fatal("a later release passed unsigned")
	}
}

// The embedded key is the one release CI signs with: a sample signed by
// the private key (UPDATE_SIGNING_KEY) with openssl, as the workflow does.
func TestEmbeddedKeyVerifiesCIsSignature(t *testing.T) {
	pub, _ := base64.StdEncoding.DecodeString(signingKey)
	msg, err := os.ReadFile("testdata/signed-sample.msg")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile("testdata/signed-sample.sig")
	sig, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
	if !ed25519.Verify(pub, msg, sig) {
		t.Fatal("the embedded key does not verify CI's signature")
	}
}

// The feed path end to end: a tampered answer is an error, a signed one a release.
func TestLatestVerifiesTheFeed(t *testing.T) {
	rel := signedRelease(t, "0.1.4000", map[string]string{"a": "1"})
	serve := func(r *Release) string {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { json.NewEncoder(w).Encode(r) }))
		t.Cleanup(s.Close)
		return s.URL
	}
	if _, err := latestAt(context.Background(), serve(rel), ""); err != nil {
		t.Fatal(err)
	}
	bad := *rel
	bad.Assets = map[string]Asset{"a": {URL: "https://evil/a", SHA256: strings.Repeat("cd", 32)}}
	if _, err := latestAt(context.Background(), serve(&bad), ""); err == nil {
		t.Fatal("a swapped hash was taken")
	}
}

// End-to-end check that scripts/release_feed.py produces a latest.json and
// SHA256SUMS.sig accepted by Release.verify().
func TestReleaseFeedScriptProducesVerifiableSignature(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	old := signingKey
	signingKey = base64.StdEncoding.EncodeToString(pub)
	t.Cleanup(func() { signingKey = old })
	t.Setenv("OWL_UPDATE_FEED", "")

	dir := t.TempDir()
	bin := filepath.Join(dir, "owl-linux-amd64")
	notes := filepath.Join(dir, "NOTES.md")
	out := filepath.Join(dir, "out")
	if err := os.WriteFile(bin, []byte("owl binary bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(notes, []byte("# Notes\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("python3", filepath.Join("..", "..", "scripts", "release_feed.py"),
		"--repo", "istoo/owl", "--version", "0.2.69", "--notes", notes, "--out", out, bin)
	cmd.Env = append(os.Environ(), "UPDATE_SIGNING_KEY="+base64.StdEncoding.EncodeToString(priv.Seed()))
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("release_feed.py failed: %v\n%s", err, b)
	}
	raw, err := os.ReadFile(filepath.Join(out, "latest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rel Release
	if err := json.Unmarshal(raw, &rel); err != nil {
		t.Fatal(err)
	}
	if rel.Signed == nil {
		t.Fatal("latest.json missing signed block")
	}
	if err := rel.verify(); err != nil {
		t.Fatalf("verify failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "SHA256SUMS.sig")); err != nil {
		t.Fatalf("SHA256SUMS.sig missing: %v", err)
	}
}

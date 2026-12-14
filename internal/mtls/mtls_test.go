package mtls

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func leafOf(t *testing.T, b []byte) *x509.Certificate {
	t.Helper()
	p, _ := pem.Decode(b)
	if p == nil {
		t.Fatal("not PEM")
	}
	c, err := x509.ParseCertificate(p.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func verifies(t *testing.T, st Store, c *x509.Certificate) error {
	t.Helper()
	pool, err := st.Pool()
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Verify(x509.VerifyOptions{Roots: pool, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}})
	return err
}

// TestIssueAdmitsRevoke: a certificate issued verifies by the CA and is
// admitted; revoked, it is refused; issuing the name again revokes the one
// before and admits the new one alone.
func TestIssueAdmitsRevoke(t *testing.T) {
	st := Store{Dir: filepath.Join(t.TempDir(), "mtls")}
	a, err := st.Issue("laptop")
	if err != nil {
		t.Fatal(err)
	}
	ca := leafOf(t, a.CA)
	if !ca.IsCA {
		t.Fatal("ca.pem isn't a CA")
	}
	la := leafOf(t, a.Cert)
	if err := verifies(t, st, la); err != nil {
		t.Fatalf("issued certificate doesn't verify: %v", err)
	}
	if _, err := tls.X509KeyPair(a.Cert, a.Key); err != nil {
		t.Fatalf("cert and key don't pair: %v", err)
	}
	if err := st.Admits(la); err != nil {
		t.Fatalf("issued certificate refused: %v", err)
	}
	b, err := st.Issue("LAPTOP")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Admits(la); err == nil {
		t.Fatal("a name issued again still admits the certificate before")
	}
	lb := leafOf(t, b.Cert)
	if err := st.Admits(lb); err != nil {
		t.Fatalf("new certificate refused: %v", err)
	}
	if n, err := st.Revoke("laptop"); err != nil || n != 1 {
		t.Fatalf("revoke = %d, %v", n, err)
	}
	if err := st.Admits(lb); err == nil || !strings.Contains(err.Error(), "revoked") {
		t.Fatalf("revoked certificate: %v", err)
	}
	if _, err := st.Revoke("laptop"); err == nil {
		t.Fatal("revoking nothing in use is no error")
	}
	l, err := st.List()
	if err != nil || len(l) != 2 {
		t.Fatalf("list = %v, %v", l, err)
	}
	for _, c := range l {
		if c.Good(c.Issued) {
			t.Errorf("%s still good", c.Serial)
		}
	}
}

// TestRevokeBySerial: a serial names one certificate.
func TestRevokeBySerial(t *testing.T) {
	st := Store{Dir: t.TempDir()}
	a, _ := st.Issue("a")
	b, _ := st.Issue("b")
	if n, err := st.Revoke(strings.ToUpper(a.Serial)); err != nil || n != 1 {
		t.Fatalf("revoke = %d, %v", n, err)
	}
	if st.Admits(leafOf(t, a.Cert)) == nil || st.Admits(leafOf(t, b.Cert)) != nil {
		t.Fatal("the serial revoked the wrong certificate")
	}
}

// TestAdmitsRefusesForeign: a certificate another CA signed, or this CA's
// own not on the list (the list lost or unreadable), is refused.
func TestAdmitsRefusesForeign(t *testing.T) {
	st := Store{Dir: t.TempDir()}
	other := Store{Dir: t.TempDir()}
	st.Issue("mine")
	o, _ := other.Issue("theirs")
	lo := leafOf(t, o.Cert)
	if verifies(t, st, lo) == nil {
		t.Fatal("another CA's certificate verifies")
	}
	if st.Admits(lo) == nil {
		t.Fatal("another CA's certificate admitted")
	}
	m, _ := st.Issue("phone")
	lm := leafOf(t, m.Cert)
	if err := os.WriteFile(st.clientsFile(), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := st.Admits(lm); err == nil {
		t.Fatal("an unreadable list admits")
	}
	if _, err := st.Issue("x"); err == nil {
		t.Fatal("issue over an unreadable list wrote over it")
	}
	os.Remove(st.clientsFile())
	if err := st.Admits(lm); err == nil {
		t.Fatal("a lost list admits")
	}
}

// TestCAHalfMissing: a CA with its key or its certificate gone is an
// error, never made over (which would orphan every certificate issued).
func TestCAHalfMissing(t *testing.T) {
	st := Store{Dir: t.TempDir()}
	if _, _, err := st.CA(); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(st.caKeyFile()); fi.Mode().Perm() != 0o600 {
			t.Errorf("ca-key.pem mode %v", fi.Mode().Perm())
		}
	}
	os.Remove(st.caFile())
	if _, _, err := st.CA(); err == nil {
		t.Fatal("a CA without its certificate was made over")
	}
	if _, err := os.Stat(st.caFile()); err == nil {
		t.Fatal("ca.pem written again")
	}
}

func TestIssueName(t *testing.T) {
	st := Store{Dir: t.TempDir()}
	for _, n := range []string{"", "  ", "a/b", `a\b`, "a:b", "a\nb"} {
		if _, err := st.Issue(n); err == nil {
			t.Errorf("%q issued", n)
		}
	}
}

// TestServerCert: signed by the CA for the names and addresses given.
func TestServerCert(t *testing.T) {
	st := Store{Dir: t.TempDir()}
	c, err := st.ServerCert([]string{"localhost", "box.local"}, []net.IP{net.IPv4(192, 168, 1, 5)})
	if err != nil {
		t.Fatal(err)
	}
	pool, _ := st.Pool()
	for _, name := range []string{"box.local", "192.168.1.5"} {
		if _, err := c.Leaf.Verify(x509.VerifyOptions{Roots: pool, DNSName: name}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := c.Leaf.Verify(x509.VerifyOptions{Roots: pool, DNSName: "evil.example"}); err == nil {
		t.Error("signed for a name not given")
	}
}

// TestExport: three files, the key 0600, a second export beside the first.
func TestExport(t *testing.T) {
	st := Store{Dir: t.TempDir()}
	out := t.TempDir()
	iss, _ := st.Issue("my phone")
	d1, err := Export(iss, out)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(d1) != "owl-my-phone" {
		t.Fatalf("folder %s", d1)
	}
	d2, _ := Export(iss, out)
	if d2 == d1 {
		t.Fatal("second export over the first")
	}
	for _, f := range []string{"client.pem", "client-key.pem", "ca.pem"} {
		if _, err := os.Stat(filepath.Join(d1, f)); err != nil {
			t.Error(err)
		}
	}
	if _, err := tls.LoadX509KeyPair(filepath.Join(d1, "client.pem"), filepath.Join(d1, "client-key.pem")); err != nil {
		t.Error(err)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(filepath.Join(d1, "client-key.pem")); fi.Mode().Perm() != 0o600 {
			t.Errorf("key mode %v", fi.Mode().Perm())
		}
	}
}

// An unreadable list is unknown, not empty: every certificate is refused
// and issuing writes nothing over it.
func TestUnreadableClientsListRefusesAndIsKept(t *testing.T) {
	st := Store{Dir: t.TempDir()}
	m, err := st.Issue("phone")
	if err != nil {
		t.Fatal(err)
	}
	lm := leafOf(t, m.Cert)
	if err := os.Remove(st.clientsFile()); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(st.clientsFile(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := st.Admits(lm); err == nil {
		t.Fatal("an unreadable list admitted a certificate")
	}
	if _, err := st.Issue("x"); err == nil {
		t.Fatal("issuing over an unreadable list reported as done")
	}
	if fi, err := os.Stat(st.clientsFile()); err != nil || !fi.IsDir() {
		t.Fatalf("an unreadable list was replaced: %v", err)
	}
}

// A clients.json rewritten within one mtime tick to the same size is read
// again: a serial added is admitted, one taken away is not, and a revoked
// one is refused, at once. cachedClients' size and time (and its saves
// generation, which another process's write doesn't move) missed exactly
// this rewrite; filememo.ReadNow keeps the bytes while the file is too
// recent to tell the two writes apart.
func TestClientsRereadSameSizeAndTime(t *testing.T) {
	st := Store{Dir: t.TempDir()}
	a, err := st.Issue("laptop")
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.Issue("phone")
	if err != nil {
		t.Fatal(err)
	}
	la, lb := leafOf(t, a.Cert), leafOf(t, b.Cert)

	type listed struct {
		Name    string    `json:"name"`
		Serial  string    `json:"serial"`
		Issued  time.Time `json:"issued"`
		Expires time.Time `json:"expires"`
		Revoked time.Time `json:"revoked"`
	}
	// another serial of the same length, so both files are one size
	replacement := a.Serial[:len(a.Serial)-1]
	if a.Serial[len(a.Serial)-1] == '0' {
		replacement += "1"
	} else {
		replacement += "0"
	}
	written := func(serialA string, revoked time.Time) []byte {
		t.Helper()
		raw, err := json.MarshalIndent([]listed{
			{Name: a.Name, Serial: serialA, Issued: a.Issued, Expires: a.Expires},
			{Name: b.Name, Serial: b.Serial, Issued: b.Issued, Expires: b.Expires, Revoked: revoked},
		}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		return append(raw, '\n')
	}
	good := written(a.Serial, time.Time{})
	revoked := written(replacement, time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC))
	if len(good) != len(revoked) {
		t.Fatalf("the two lists differ in size: %d, %d", len(good), len(revoked))
	}
	when := time.Now()
	write := func(b []byte) {
		t.Helper()
		if err := os.WriteFile(st.clientsFile(), b, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(st.clientsFile(), when, when); err != nil {
			t.Fatal(err)
		}
	}
	write(good)
	if err := st.Admits(la); err != nil {
		t.Fatalf("a good certificate refused: %v", err)
	}
	if err := st.Admits(lb); err != nil {
		t.Fatalf("a good certificate refused: %v", err)
	}

	write(revoked)
	if err := st.Admits(lb); err == nil || !strings.Contains(err.Error(), "revoked") {
		t.Fatalf("a revoked certificate: %v", err)
	}
	if err := st.Admits(la); err == nil {
		t.Fatal("a serial taken away is still admitted")
	}
	n, ok := new(big.Int).SetString(replacement, 16)
	if !ok {
		t.Fatalf("serial %q isn't hex", replacement)
	}
	if err := st.Admits(&x509.Certificate{SerialNumber: n}); err != nil {
		t.Fatalf("a serial added is not admitted at once: %v", err)
	}
}

// A clients.json written to zeroes or cut short is unknown: every
// certificate is refused, issuing fails, and the file is left as it is. A
// .bak from before the revocation is not read, or the certificate revoked
// in the last good write would come back with it.
func TestCorruptClientsListRefusesAndIsNotOverwritten(t *testing.T) {
	st := Store{Dir: t.TempDir()}
	old, err := st.Issue("old")
	if err != nil {
		t.Fatal(err)
	}
	kept, err := st.Issue("kept")
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(st.clientsFile())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Revoke("old"); err != nil {
		t.Fatal(err)
	}
	good, err := os.ReadFile(st.clientsFile())
	if err != nil {
		t.Fatal(err)
	}
	// what lastgood would have kept: the generation before the revocation
	if err := os.WriteFile(st.clientsFile()+".bak", before, 0o600); err != nil {
		t.Fatal(err)
	}
	lold, lkept := leafOf(t, old.Cert), leafOf(t, kept.Cert)
	for name, bad := range map[string][]byte{
		"zeroes":    bytes.Repeat([]byte{0}, len(good)),
		"truncated": good[:len(good)-2],
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.WriteFile(st.clientsFile(), bad, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := st.Admits(lold); err == nil {
				t.Fatal("a revoked certificate came back through the bad list's .bak")
			}
			if err := st.Admits(lkept); err == nil {
				t.Fatal("a corrupt list admitted the certificate it held")
			}
			if _, err := st.Issue("x"); err == nil {
				t.Fatal("issuing over a corrupt list reported as done")
			}
			if got, err := os.ReadFile(st.clientsFile()); err != nil || !bytes.Equal(got, bad) {
				t.Fatalf("the corrupt list was overwritten: %v", err)
			}
		})
	}
}

func TestForwardProofChecksSignatureExpiryAndRevocation(t *testing.T) {
	st := Store{Dir: t.TempDir()}
	iss, err := st.Issue("laptop")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Truncate(time.Second)
	tok, err := st.SignForward(iss.Serial, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.VerifyForward(tok, now.Add(10*time.Second)); err != nil {
		t.Fatalf("fresh proof failed: %v", err)
	}
	if err := st.VerifyForward(tok, now.Add(2*forwardProofWindow)); err == nil {
		t.Fatal("expired proof accepted")
	}
	if err := st.VerifyForward(tok+"0", now); err == nil {
		t.Fatal("tampered proof accepted")
	}
	if _, err := st.Revoke(iss.Name); err != nil {
		t.Fatal(err)
	}
	if err := st.VerifyForward(tok, now); err == nil {
		t.Fatal("revoked certificate proof accepted")
	}
}

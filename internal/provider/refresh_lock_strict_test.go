package provider

import (
	"context"
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/istoo/owl/internal/filelock"
)

// shortRefreshWait makes a refresh that can't take the rotation lock give
// up at once, rather than after filelock.Wait: the tests never sleep, and
// a bug that goes on without the lock shows in a fraction of a second.
func shortRefreshWait(t *testing.T) {
	t.Helper()
	old := refreshLockWait.Load()
	refreshLockWait.Store(int64(50 * time.Millisecond))
	t.Cleanup(func() { refreshLockWait.Store(old) })
}

// holdRefreshLock is another owl mid-refresh: a goroutine takes lock
// itself and keeps it until release, so a refresh here meets a lock it
// cannot have.
func holdRefreshLock(t *testing.T, lock string) (release func()) {
	t.Helper()
	got := make(chan func(), 1)
	go func() {
		unlock, held := filelock.Lock(lock, time.Second)
		if !held {
			got <- nil
			return
		}
		got <- unlock
	}()
	unlock := <-got
	if unlock == nil {
		t.Fatalf("%s: the lock wasn't to be had", lock)
	}
	var once sync.Once
	release = func() { once.Do(unlock) }
	t.Cleanup(release)
	return release
}

// countRefreshes points ChatGPT's token endpoint at a server that counts
// what reaches it, and gives the count.
func countRefreshes(t *testing.T) *atomic.Int32 {
	t.Helper()
	var n atomic.Int32
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		json.NewEncoder(w).Encode(map[string]any{
			"access_token":  fakeJWT(map[string]any{"exp": float64(time.Now().Add(time.Hour).Unix())}),
			"refresh_token": "r-fake"})
	}))
	t.Cleanup(fake.Close)
	t.Cleanup(CodexTokenURLForTest(fake.URL))
	return &n
}

// refuseRefreshes points ChatGPT's token endpoint at a server that turns
// every refresh down as a dead sign-in, and counts what reaches it.
func refuseRefreshes(t *testing.T) *atomic.Int32 {
	t.Helper()
	var n atomic.Int32
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error":"invalid_grant","error_description":"refresh token has been revoked"}`))
	}))
	t.Cleanup(fake.Close)
	t.Cleanup(CodexTokenURLForTest(fake.URL))
	return &n
}

func savedAccess(t *testing.T, user string) string {
	t.Helper()
	var a codexAuth
	for _, l := range readLogins() {
		if l.Agent == "codex" && strings.EqualFold(l.User, user) {
			if err := json.Unmarshal(l.Auth, &a); err != nil {
				t.Fatal(err)
			}
			if a.Tokens.AccessToken == "" {
				t.Fatalf("%s has no saved access token", user)
			}
			return a.Tokens.AccessToken
		}
	}
	t.Fatalf("no saved codex account %q", user)
	return ""
}

func savedLapse(t *testing.T, user string) string {
	t.Helper()
	for _, l := range readLogins() {
		if l.Agent == "codex" && strings.EqualFold(l.User, user) {
			return l.Lapsed
		}
	}
	t.Fatalf("no saved codex account %q", user)
	return ""
}

// A Codex refresh that can't take the lock sends nothing: OpenAI rotates
// the refresh token as it answers, so a refresh beside another owl's
// spends the token that owl is rotating (#H10, P59).
func TestCodexRefreshOutsideTheLockSendsNothing(t *testing.T) {
	isolate(t)
	shortRefreshWait(t)
	refreshes := countRefreshes(t)

	path, _ := dueCodexAuth(t)
	release := holdRefreshLock(t, loginsPath()+".codex.lock")
	_, _, err := codexToken(context.Background(), filepath.Dir(path))
	release()

	if err == nil {
		t.Fatal("refreshed while another owl held the lock")
	}
	if !transientTokenError(err) {
		t.Fatalf("another owl's lock reads as %v, not transient", err)
	}
	if n := refreshes.Load(); n != 0 {
		t.Fatalf("%d refresh(es) sent outside the lock", n)
	}
}

// The other owl refreshed the sign-in before this one found its lock
// held: its tokens are used, not another refresh made with the refresh
// token it spent.
func TestCodexRefreshTakesAnotherOwlsToken(t *testing.T) {
	isolate(t)
	shortRefreshWait(t)
	refreshes := countRefreshes(t)

	path, _ := dueCodexAuth(t)
	theirs := fakeJWT(map[string]any{"exp": float64(time.Now().Add(time.Hour).Unix()), "by": "the other owl"})
	release := holdRefreshLock(t, loginsPath()+".codex.lock")
	writeFile(t, path, map[string]any{"tokens": map[string]any{
		"access_token": theirs, "refresh_token": "r-rotated", "account_id": "acct-1"}})
	tok, accountID, err := codexToken(context.Background(), filepath.Dir(path))
	release()

	if err != nil || tok != theirs || accountID != "acct-1" {
		t.Fatalf("used %q/%q (%v), want the other owl's %q", tok, accountID, err, theirs)
	}
	if n := refreshes.Load(); n != 0 {
		t.Fatalf("%d refresh(es) sent, the other owl's tokens were in the store", n)
	}
}

// The same for a saved account: no refresh goes out beside another owl's,
// and the failure reads as transient rather than as the sign-in refused,
// so the account is not marked lapsed.
func TestSavedRefreshOutsideTheLockSendsNothing(t *testing.T) {
	home := signIn(t)
	rememberLogins(true) // me@ saved…
	codexSignIn(t, home, "work@example.com", "r-work")
	rememberLogins(true) // …and codex is on work@ now
	shortRefreshWait(t)
	refreshes := countRefreshes(t)

	stale := savedAccess(t, "me@example.com")
	release := holdRefreshLock(t, loginsPath()+".renew.lock")
	_, _, err := renewSavedLoginFrom(context.Background(), "codex", "me@example.com", stale)
	release()

	if err == nil {
		t.Fatal("refreshed while another owl held the lock")
	}
	if !transientTokenError(err) {
		t.Fatalf("another owl's lock reads as %v, not transient", err)
	}
	if errors.As(err, new(refreshRefused)) {
		t.Fatalf("another owl's lock reads as the sign-in refused: %v", err)
	}
	if n := refreshes.Load(); n != 0 {
		t.Fatalf("%d refresh(es) sent outside the lock", n)
	}
	if lapsed := savedLapse(t, "me@example.com"); lapsed != "" {
		t.Fatalf("an account another owl is refreshing was marked lapsed: %q", lapsed)
	}
}

// A saved account's refresh that finds the lock held after the other owl
// wrote back uses that sign-in: the refresh token it started from was
// spent, and sending it again is refresh_token_reused.
func TestSavedRefreshTakesAnotherOwlsToken(t *testing.T) {
	home := signIn(t)
	rememberLogins(true)
	codexSignIn(t, home, "work@example.com", "r-work")
	rememberLogins(true)
	shortRefreshWait(t)
	refreshes := countRefreshes(t)

	stale := savedAccess(t, "me@example.com")
	theirs := fakeJWT(map[string]any{"exp": float64(time.Now().Add(time.Hour).Unix()), "by": "the other owl"})
	ls := readLogins()
	for i := range ls {
		if ls[i].Agent != "codex" || !strings.EqualFold(ls[i].User, "me@example.com") {
			continue
		}
		var a codexAuth
		if err := json.Unmarshal(ls[i].Auth, &a); err != nil {
			t.Fatal(err)
		}
		a.Tokens.AccessToken, a.Tokens.RefreshToken = theirs, "r-me-2"
		b, err := json.Marshal(a)
		if err != nil {
			t.Fatal(err)
		}
		ls[i].Auth = b
		ls[i].Renewed = time.Now().UTC().Truncate(time.Second)
	}
	release := holdRefreshLock(t, loginsPath()+".renew.lock")
	writeFile(t, loginsPath(), ls)
	tok, _, err := renewSavedLoginFrom(context.Background(), "codex", "me@example.com", stale)
	release()

	if err != nil || tok != theirs {
		t.Fatalf("used %q (%v), want the other owl's %q", tok, err, theirs)
	}
	if n := refreshes.Load(); n != 0 {
		t.Fatalf("%d refresh(es) sent, the other owl's sign-in was in the store", n)
	}
}

// A lock this owl couldn't take is not the vendor refusing the sign-in:
// a 401 handled while another owl refreshes marks nothing (#H11's rule,
// through transientTokenError).
func TestRefreshLockFailureMarksNothing(t *testing.T) {
	home := signIn(t)
	resetRevoked()
	t.Cleanup(resetRevoked)
	rememberLogins(true)
	codexSignIn(t, home, "work@example.com", "r-work")
	rememberLogins(true)
	if err := SetLoginOn("codex", "me@example.com", true); err != nil {
		t.Fatal(err)
	}
	shortRefreshWait(t)
	// a refresh that got out would be refused, which the lax lock took
	// for the sign-in gone and marked the account
	refuses := refuseRefreshes(t)

	stale := savedAccess(t, "me@example.com")
	p, err := Find("codex")
	if err != nil {
		t.Fatal(err)
	}
	var a *Account
	for _, x := range p.AlsoOn() {
		if strings.EqualFold(x.Account.User, "me@example.com") {
			a = x.Account
		}
	}
	if a == nil || a.token == nil {
		t.Fatalf("me@ isn't a saved account beside Codex's own: %+v", p.AlsoOn())
	}
	release := holdRefreshLock(t, loginsPath()+".renew.lock")
	NoteRevokedSignIn(context.Background(), a, revokedReq(t, stale))
	release()

	if _, ok := RevokedSignIn(a, revokedReq(t, stale)); ok {
		t.Fatal("revoked, although another owl was the one refreshing")
	}
	if n := refuses.Load(); n != 0 {
		t.Fatalf("%d refresh(es) sent outside the lock", n)
	}
	if lapsed := savedLapse(t, "me@example.com"); lapsed != "" {
		t.Fatalf("marked lapsed by another owl's lock: %q", lapsed)
	}
}

// TestRotatingLocksAreTakenStrictly guards P59/#H10 in the package that
// keeps them: a lock two owls rotate one refresh token under is taken
// strictly, with the credential read again when it can't be had. The lax
// Lock goes on without it after Wait, which spends the token the other
// owl is rotating. Only a local change (a switch, a kept account's edit),
// which rotates nothing, may take these locks lax.
func TestRotatingLocksAreTakenStrictly(t *testing.T) {
	rotating := map[string]bool{"savedTokenMu": true, "codexMu": true}
	laxAllowed := map[string]bool{
		"switchSavedLogin":   true, // puts a sign-in in the agent's store
		"syncSavedClaude":    true, // reads back what Claude Code made of it
		"claudeSavedDir":     true, // reads the saved account's folder
		"SetLoginAccessOnly": true, // edits the account's row
	}
	strict := map[string]bool{"renewSaved": true, "codexTokenRenewing": true}
	seenStrict := map[string]bool{}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				id, ok := sel.X.(*ast.Ident)
				if !ok || !rotating[id.Name] {
					return true
				}
				switch sel.Sel.Name {
				case "Lock", "LockTimeout":
					if !laxAllowed[fn.Name.Name] {
						t.Errorf("%s:%d: %s.%s takes a rotating lock lax in %s; a refresh takes it strictly and reads the credential again",
							name, fset.Position(call.Pos()).Line, id.Name, sel.Sel.Name, fn.Name.Name)
					}
				case "LockStrict", "LockStrictTimeout":
					if strict[fn.Name.Name] {
						seenStrict[fn.Name.Name] = true
					}
				}
				return true
			})
		}
	}
	for fn := range strict {
		if !seenStrict[fn] {
			t.Errorf("%s no longer takes its rotating lock strictly", fn)
		}
	}
}

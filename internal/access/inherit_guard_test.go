package access

import (
	"reflect"
	"testing"
)

// inheritKind is how a field of a key reaches a key issued under another
// (issue.go's identityOf): folded into the child's own, read through
// Identity.Issuer, not inherited at all, refused outright, or no
// capability to inherit.
type inheritKind string

const (
	// folded: identityOf merges the issuer's value into the child's
	// (Models, Accounts, ReadOnly, Browser, Quotas, Redact, Expires).
	folded inheritKind = "folded"
	// pointer: the child keeps its own value and the issuer's is read
	// through Identity.Issuer (Limit, More, MCP, MaxConcurrency).
	pointer inheritKind = "pointer"
	// notInherited: the child's own value alone applies.
	notInherited inheritKind = "not-inherited"
	// forbidden: an issued key may never hold it, whatever the file says.
	forbidden inheritKind = "forbidden"
	// notCapability: an identity, a display or a per-request value.
	notCapability inheritKind = "not-capability"
)

// inheritField is a field's kind and why it is that kind. The "why" is
// what makes a later change check the field against the inheritance rule
// rather than only see it listed.
type inheritField struct {
	kind inheritKind
	why  string
}

// inheritedFields classifies every field of Identity and Key. A field
// added to either must be added here with its kind and reason, and a
// field removed must be taken out: TestEveryKeyFieldSaysHowItIsInherited
// fails either way, so a new capability cannot silently skip the rule
// that an issued key never exceeds its issuer.
var inheritedFields = map[string]map[string]inheritField{
	"Identity": {
		"KeyID":   {notCapability, "the key's id, for its lane and its record"},
		"KeyName": {notCapability, "the key's display name"},
		"Limit":   {pointer, "the child's own limit; the gateway adds the issuer's through Issuer (keyLimited)"},
		"More":    {pointer, "the child's own later limits; the issuer's are read through Issuer"},
		"Models":  {folded, "foldModels narrows the child to what both let it use"},
		"Aliases": {notInherited, "names are the key's own; a target still has to pass the folded Models"},
		"AccountModels": {notCapability,
			"derived from the child's and issuer's Models and Accounts, for a routing group"},
		"Accounts": {folded, "foldAccounts keeps of each provider only what both let the child use"},
		"MCP":      {pointer, "MCPServer, MCPAllows and MCPHeld ask the issuer's list too"},
		"Quotas":   {folded, "identityOf ands it with the issuer's: a child can't see what the issuer hides"},
		"ReadOnly": {folded, "identityOf ors it with the issuer's"},
		"Browser":  {folded, "identityOf ors it with the issuer's"},
		"Admin":    {forbidden, "adminOf returns none for any key with an Issuer"},
		"sum":      {notCapability, "the hash of the secret, for telling a rotated key"},
		"Expires":  {folded, "the earlier of the child's and the issuer's"},
		"Issuer":   {pointer, "the link itself: the issuer's identity, read for the pointer fields above"},
		"Issues":   {forbidden, "identityOf sets it false whenever the key has an Issuer"},
		"MaxConcurrency": {pointer,
			"keyCapped and keyHold.take take the issuer's lane too"},
		"ServiceTier": {notInherited, "the key's own choice of tier; it bounds no model or account"},
		"Redact":      {folded, "the issuer's RedactOn holds for what it issued"},
		"Default":     {notCapability, "derived from LAN and the sharing key's id"},
		"Group":       {notCapability, "set per request by HeldToGroup"},
		"Spent":       {notCapability, "the limits found spent for this request"},
	},
	"Key": {
		"ID":     {notCapability, "the key's id"},
		"Name":   {notCapability, "the key's display name"},
		"Off":    {notCapability, "enabled state; an issuer that is off refuses its keys rather than passing it on"},
		"LAN":    {notCapability, "the sharing key's marker"},
		"Secret": {notCapability, "the credential itself"},
		"Masked": {notCapability, "the display form List gives it"},
		"Limit":  {pointer, "the key's own limit; an issued key's issuer is read through Identity.Issuer"},
		"More":   {pointer, "the key's own later limits, read as Limit"},
		"Models": {folded, "foldModels narrows a child to the issuer's models"},
		"Aliases": {notInherited,
			"names are the key's own; they don't widen what the folded Models allow"},
		"Accounts":       {folded, "foldAccounts keeps of each provider only what both allow"},
		"MCP":            {pointer, "the issuer's list is read through Identity.Issuer"},
		"Quotas":         {folded, "anded with the issuer's"},
		"ReadOnly":       {folded, "ored with the issuer's"},
		"Browser":        {folded, "ored with the issuer's"},
		"Admin":          {forbidden, "adminOf returns none for any key with an Issuer"},
		"Expires":        {folded, "the earlier of the key's and the issuer's"},
		"Issuer":         {pointer, "names the issuer; the capability fields above are read through it"},
		"Issues":         {forbidden, "IssueKey and Update refuse it for a key with an Issuer"},
		"MaxConcurrency": {pointer, "the issuer's lane is taken too"},
		"ServiceTier":    {notInherited, "the key's own choice of tier"},
		"Redact":         {folded, "the issuer's RedactOn holds"},
	},
}

// TestEveryKeyFieldSaysHowItIsInherited fails when a field of Identity or
// Key is not classified, when it is classified with no kind or reason,
// and when the table names a field the struct no longer has. A field
// added to either struct thus forces a decision about how an issued key
// is held to its issuer.
func TestEveryKeyFieldSaysHowItIsInherited(t *testing.T) {
	for _, st := range []reflect.Type{reflect.TypeFor[Identity](), reflect.TypeFor[Key]()} {
		table, ok := inheritedFields[st.Name()]
		if !ok {
			t.Fatalf("%s has no inheritance table", st.Name())
		}
		seen := make(map[string]bool, st.NumField())
		for i := range st.NumField() {
			f := st.Field(i)
			seen[f.Name] = true
			entry, ok := table[f.Name]
			if !ok {
				t.Errorf("%s.%s is not classified: say whether it is folded, read through Issuer, not inherited, forbidden or not a capability, and why",
					st.Name(), f.Name)
				continue
			}
			switch entry.kind {
			case folded, pointer, notInherited, forbidden, notCapability:
			default:
				t.Errorf("%s.%s has the unknown kind %q", st.Name(), f.Name, entry.kind)
			}
			if entry.why == "" {
				t.Errorf("%s.%s is classified %q with no reason", st.Name(), f.Name, entry.kind)
			}
		}
		for name := range table {
			if !seen[name] {
				t.Errorf("%s.%s is in the inheritance table but no longer a field", st.Name(), name)
			}
		}
	}
}

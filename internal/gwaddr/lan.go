package gwaddr

// LANURLs are the addresses other machines on the network reach the
// gateway at: OWL_PUBLIC_URL when set, else one per IPv4 address this
// computer has there. In a LazyCat app on the box's network, the box's
// LAN addresses come first, before the app's domain, which only devices
// with LazyCat's client reach; a OWL_PUBLIC_URL of the user's own
// (another domain, an address) stays first. Set by the gateway's init; nil
// is no address, as a process with no gateway has none.
var LANURLs func() []string

// LANAddresses are LANURLs, none when the gateway isn't linked in.
func LANAddresses() []string {
	if LANURLs == nil {
		return nil
	}
	return LANURLs()
}

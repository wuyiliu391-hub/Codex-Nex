package hooks

// HookTrustStatus represents the trust verification status of a hook handler.
type HookTrustStatus string

const (
	Untrusted    HookTrustStatus = "untrusted"
	Trusted      HookTrustStatus = "trusted"
	Managed      HookTrustStatus = "managed"
	Modified     HookTrustStatus = "modified"
)

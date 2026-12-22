// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package registry

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
)

const (
	MaxDNSSlugLen = 33
	MaxPGSlugLen  = 20
)

// DNSSlug returns the deterministic Kubernetes DNS slug (<= 33 chars) for a plugin ID:
// truncate(lowercase(replace_non_alnum(plugin_id, "-")), 24) + "-" + hex(sha256(plugin_id)[:4]).
// Service/Deployment mm-plugin-<dns_slug> is <= 43 chars and SAN mm-plugin-<dns_slug>.<ns>.svc
// fits comfortably in DNS SANs (X.509 CN is left empty).
func DNSSlug(pluginID string) string {
	sum := sha256.Sum256([]byte(pluginID))
	hash := hex.EncodeToString(sum[:4])

	var b strings.Builder
	b.Grow(len(pluginID))
	for _, r := range strings.ToLower(pluginID) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	prefix := strings.Trim(b.String(), "-")
	if len(prefix) > 24 {
		prefix = strings.TrimRight(prefix[:24], "-")
	}
	if prefix == "" {
		prefix = "p"
	}
	return prefix + "-" + hash
}

// PGSlug returns the deterministic PostgreSQL slug (<= 20 bytes, guaranteed ^[a-z][a-z0-9_]{0,19}$)
// for a plugin ID: last non-empty dot-segment normalized to [a-z0-9_], prefixed with "p_" if its
// first character is not [a-z], truncated to 11 + "_" + 8 hex chars of sha256(plugin_id).
// On SaaS (<ns> = id_<26>), <ns>_p_<pgslug>_o is at most 54 bytes (inside 63-byte NAMEDATALEN).
func PGSlug(pluginID string) string {
	sum := sha256.Sum256([]byte(pluginID))
	hash := hex.EncodeToString(sum[:4])

	parts := strings.Split(pluginID, ".")
	seg := ""
	for _, part := range slices.Backward(parts) {
		if part != "" {
			seg = part
			break
		}
	}

	var b strings.Builder
	b.Grow(len(seg))
	for _, r := range strings.ToLower(seg) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	norm := b.String()
	if norm == "" || norm[0] < 'a' || norm[0] > 'z' {
		norm = "p_" + norm
	}
	if len(norm) > 11 {
		norm = norm[:11]
	}
	return norm + "_" + hash
}

// SANForPlugin returns the canonical mTLS DNS SAN for a remote plugin pod.
// X.509 Common Name is always left empty; identity lives solely in the DNS SAN.
func SANForPlugin(pluginID, k8sNamespace string) string {
	return fmt.Sprintf("mm-plugin-%s.%s.svc", DNSSlug(pluginID), k8sNamespace)
}

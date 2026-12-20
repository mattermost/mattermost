// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package netpol

import (
	"errors"
	"fmt"
)

var (
	ErrAllPortsEgressForbidden = errors.New("netpol: all-ports egress rule is forbidden")
	ErrValkeyEgressForbidden   = errors.New("netpol: egress to Core Valkey (:6379) is unconditionally forbidden in v2.0")
	ErrTier0DBEgressForbidden  = errors.New("netpol: Tier 0 (database.tier=none) plugin cannot have :5432 DB egress")
	ErrPodSecurityViolation    = errors.New("netpol: pod violates Kubernetes Restricted PodSecurity standard")
)

type PortRule struct {
	Protocol string
	Port     int
}

type IPBlock struct {
	CIDR   string
	Except []string
}

type EgressRule struct {
	Name    string
	Ports   []PortRule
	IPBlock *IPBlock
	PodApp  string
}

type IngressRule struct {
	Name   string
	Ports  []PortRule
	PodApp string
}

type GeneratedPolicy struct {
	Name           string
	Namespace      string
	PluginSlug     string
	DatabaseTier   string
	ExistingPolicy string // Operator-supplied override when non-empty.
	Ingress        []IngressRule
	Egress         []EgressRule
}

type PolicySpec struct {
	PluginSlug          string
	Namespace           string
	DatabaseTier        string // "none" | "own_tables" | "core_views" | "all_tables" | "shared_role"
	ExistingPolicy      string
	CorePostgresCIDR    string
	CoreValkeyCIDR      string
	PluginDBEndpoint    string // CIDR for plugin's DB when DatabaseTier != "none"
	AllowExternalCIDRs  []string
	BlockPrivateDefault bool
}

// GenerateNetworkPolicy builds the default-deny allow-only Kubernetes NetworkPolicy for a Mode 4 plugin:
//   - Ingress ONLY from Core pods on :8443 and Kubelet/Prometheus on :9090.
//   - Egress ONLY to Core Gateway :8444, DNS :53, allowlisted CIDRs (excluding Core PG and Core Valkey
//     via ipBlock.except even when BlockPrivateDefault == false), and plugin DB :5432 ONLY when tier != "none".
func GenerateNetworkPolicy(spec PolicySpec) (*GeneratedPolicy, error) {
	if spec.DatabaseTier == "" {
		spec.DatabaseTier = "none"
	}
	pol := &GeneratedPolicy{
		Name:           fmt.Sprintf("mm-plugin-%s", spec.PluginSlug),
		Namespace:      spec.Namespace,
		PluginSlug:     spec.PluginSlug,
		DatabaseTier:   spec.DatabaseTier,
		ExistingPolicy: spec.ExistingPolicy,
		Ingress: []IngressRule{
			{
				Name:   "core-mtls-bridge-http",
				PodApp: "mattermost-core",
				Ports:  []PortRule{{Protocol: "TCP", Port: 8443}},
			},
			{
				Name:  "kubelet-prometheus-probes",
				Ports: []PortRule{{Protocol: "TCP", Port: 9090}},
			},
		},
		Egress: []EgressRule{
			{
				Name:   "core-gateway-mtls",
				PodApp: "mattermost-core",
				Ports:  []PortRule{{Protocol: "TCP", Port: 8444}},
			},
			{
				Name: "cluster-dns",
				Ports: []PortRule{
					{Protocol: "UDP", Port: 53},
					{Protocol: "TCP", Port: 53},
				},
			},
		},
	}

	// Always exclude Core's Postgres and Valkey CIDRs from any external egress CIDR block.
	var except []string
	if spec.CorePostgresCIDR != "" {
		except = append(except, spec.CorePostgresCIDR)
	}
	if spec.CoreValkeyCIDR != "" {
		except = append(except, spec.CoreValkeyCIDR)
	}
	if spec.BlockPrivateDefault {
		except = append(except, "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16")
	}

	for i, cidr := range spec.AllowExternalCIDRs {
		pol.Egress = append(pol.Egress, EgressRule{
			Name:    fmt.Sprintf("external-https-%d", i),
			IPBlock: &IPBlock{CIDR: cidr, Except: append([]string(nil), except...)},
			Ports:   []PortRule{{Protocol: "TCP", Port: 443}},
		})
	}

	// DB egress (:5432) is emitted ONLY when database.tier != "none".
	if spec.DatabaseTier != "none" && spec.PluginDBEndpoint != "" {
		pol.Egress = append(pol.Egress, EgressRule{
			Name:    "plugin-postgres",
			IPBlock: &IPBlock{CIDR: spec.PluginDBEndpoint},
			Ports:   []PortRule{{Protocol: "TCP", Port: 5432}},
		})
	}

	if err := ValidateNetworkPolicy(pol); err != nil {
		return nil, err
	}
	return pol, nil
}

// ValidateNetworkPolicy enforces the hard v2.0 NetworkPolicy invariants.
func ValidateNetworkPolicy(pol *GeneratedPolicy) error {
	for _, e := range pol.Egress {
		if len(e.Ports) == 0 {
			return fmt.Errorf("%w: rule %q", ErrAllPortsEgressForbidden, e.Name)
		}
		for _, p := range e.Ports {
			if p.Port == 6379 {
				return fmt.Errorf("%w: rule %q", ErrValkeyEgressForbidden, e.Name)
			}
			if p.Port == 5432 && pol.DatabaseTier == "none" {
				return fmt.Errorf("%w: rule %q", ErrTier0DBEgressForbidden, e.Name)
			}
		}
	}
	return nil
}

// PodSecuritySpec models Kubernetes Restricted PodSecurity fields for Mode 4 plugin pods.
type PodSecuritySpec struct {
	RunAsNonRoot             bool
	ReadOnlyRootFilesystem   bool
	AllowPrivilegeEscalation bool
	DropCapabilities         []string
	SeccompProfile           string
	DigestPinnedImage        string // Must contain "@sha256:"
}

func ValidatePodSecurity(p PodSecuritySpec) error {
	if !p.RunAsNonRoot || !p.ReadOnlyRootFilesystem || p.AllowPrivilegeEscalation {
		return fmt.Errorf("%w: runAsNonRoot, readOnlyRootFilesystem, and allowPrivilegeEscalation=false are required", ErrPodSecurityViolation)
	}
	hasDropAll := false
	for _, c := range p.DropCapabilities {
		if c == "ALL" {
			hasDropAll = true
			break
		}
	}
	if !hasDropAll {
		return fmt.Errorf("%w: must drop ALL capabilities", ErrPodSecurityViolation)
	}
	if p.SeccompProfile != "RuntimeDefault" {
		return fmt.Errorf("%w: seccompProfile must be RuntimeDefault", ErrPodSecurityViolation)
	}
	return nil
}

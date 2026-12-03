package inventory

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	certificateID = regexp.MustCompile(`^(cert_signatureAlgorithm|cert_keySize)( <hostCert#[0-9]+>)?$`)
	tlsAlgorithm  = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._+/-]{0,119}$`)
	serverKeySize = regexp.MustCompile(`^([a-zA-Z0-9-]+) ([0-9]+) bits(?: .*)?$`)
	dhGroup       = regexp.MustCompile(`^((?:ffdhe[0-9]+|[A-Z][A-Z0-9_.-]*)(?:[ ,]+(?:ffdhe[0-9]+|[A-Z][A-Z0-9_.-]*))*)(?: \([0-9]+ bits\))?$`)
)

func parseTLS(data []byte) ([]Observation, error) {
	var rows []struct {
		ID      string `json:"id"`
		IP      string `json:"ip"`
		Port    string `json:"port"`
		Finding string `json:"finding"`
	}
	if err := decode(data, &rows, false); err != nil {
		return nil, fmt.Errorf("expected flat testssl.sh --jsonfile output: %w", err)
	}
	if rows == nil {
		return nil, errors.New("expected a flat testssl.sh JSON array")
	}
	var result []Observation
	for _, row := range rows {
		name := certificateID.FindStringSubmatch(row.ID)
		isGroup := row.ID == "FS_ECDHE_curves" || row.ID == "FS_KEMs" || row.ID == "DH_groups"
		if !isGroup && name == nil {
			continue
		}
		port, err := strconv.Atoi(row.Port)
		if row.IP == "" || err != nil || port < 1 || port > 65535 {
			return nil, fmt.Errorf("TLS finding %q is missing a valid endpoint", row.ID)
		}
		asset := row.IP + ":" + row.Port
		finding := strings.TrimSpace(row.Finding)
		add := func(role, algorithm, kind string, bits int) {
			result = append(result, Observation{
				Asset: asset, Role: role, Algorithm: algorithm, Kind: kind, Evidence: row.ID, KeyBits: bits,
			})
		}
		if isGroup {
			switch strings.ToLower(finding) {
			case "no kems offered", "none", "not offered":
				add("TLS key exchange", "Unknown", "not offered", 0)
				continue
			case "":
				continue
			}
			if row.ID == "DH_groups" {
				match := dhGroup.FindStringSubmatch(finding)
				if match == nil {
					add("TLS key exchange", "Unknown", "unparsed", 0)
					continue
				}
				finding = match[1]
			}
			groups := strings.FieldsFunc(finding, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' })
			// Group findings are lists of algorithm tokens. Treat prose as
			// unparsed rather than inventing algorithms from free-form text.
			if unclearGroupList(groups) {
				add("TLS key exchange", "Unknown", "unparsed", 0)
				continue
			}
			for _, group := range groups {
				add("TLS key exchange", group, "offered", 0)
			}
			continue
		}
		switch name[1] {
		case "cert_signatureAlgorithm":
			if tlsAlgorithm.MatchString(finding) {
				add("TLS certificate signature", finding, "observed", 0)
			} else {
				add("TLS certificate signature", "Unknown", "unparsed", 0)
			}
		case "cert_keySize":
			if match := serverKeySize.FindStringSubmatch(finding); match != nil {
				bits, _ := strconv.Atoi(match[2])
				add("TLS certificate public key", match[1], "observed", bits)
			} else if algorithm := singleNamedPublicKey(finding); algorithm != "" {
				add("TLS certificate public key", algorithm, "observed", 0)
			} else {
				add("TLS certificate public key", "Unknown", "unparsed", 0)
			}
		}
	}
	return result, nil
}

func unclearGroupList(groups []string) bool {
	for _, group := range groups {
		// OpenSSL group names from these testssl.sh records contain digits.
		if !tlsAlgorithm.MatchString(group) || !strings.ContainsAny(group, "0123456789") {
			return true
		}
	}
	return len(groups) == 0
}

func singleNamedPublicKey(finding string) string {
	fields := strings.Fields(finding)
	if len(fields) != 2 || !tlsAlgorithm.MatchString(fields[1]) {
		return ""
	}
	switch fields[0] {
	case "EdDSA", "ML-DSA", "SLH-DSA":
		return fields[1]
	default:
		return ""
	}
}

type sshEndpoint struct {
	Target string            `json:"target"`
	KEX    []json.RawMessage `json:"kex"`
	Keys   []json.RawMessage `json:"key"`
	Enc    []json.RawMessage `json:"enc"`
	MAC    []json.RawMessage `json:"mac"`
}

func parseSSH(data []byte) ([]Observation, error) {
	var endpoints []sshEndpoint
	switch data := bytes.TrimSpace(data); {
	case bytes.HasPrefix(data, []byte("[")):
		if err := decode(data, &endpoints, false); err != nil {
			return nil, err
		}
	case bytes.HasPrefix(data, []byte("{")):
		var endpoint sshEndpoint
		if err := decode(data, &endpoint, false); err != nil {
			return nil, err
		}
		endpoints = []sshEndpoint{endpoint}
	default:
		return nil, errors.New("expected ssh-audit JSON server output")
	}

	var result []Observation
	for _, ep := range endpoints {
		if ep.Target == "" || (ep.KEX == nil && ep.Keys == nil) {
			return nil, errors.New("ssh-audit entry needs a server target and algorithm lists; use a regular JSON server audit")
		}
		for _, list := range []struct {
			role, field string
			values      []json.RawMessage
		}{
			{"SSH key exchange", "kex", ep.KEX},
			{"SSH host authentication", "key", ep.Keys},
			{"SSH encryption", "enc", ep.Enc},
			{"SSH MAC", "mac", ep.MAC},
		} {
			for i, raw := range list.values {
				var entry struct {
					Algorithm   string `json:"algorithm"`
					KeySize     int    `json:"keysize"`
					CAAlgorithm string `json:"ca_algorithm"`
					CASize      int    `json:"casize"`
				}
				if bytes.HasPrefix(raw, []byte("\"")) {
					if err := json.Unmarshal(raw, &entry.Algorithm); err != nil {
						return nil, err
					}
				} else if err := json.Unmarshal(raw, &entry); err != nil {
					return nil, err
				}
				if entry.Algorithm == "" || entry.KeySize < 0 || entry.CASize < 0 {
					return nil, fmt.Errorf("invalid ssh-audit algorithm at %s[%d]", list.field, i)
				}
				if list.field == "kex" && (strings.HasPrefix(entry.Algorithm, "ext-info-") || strings.HasPrefix(entry.Algorithm, "kex-strict-")) {
					continue
				}
				evidence := fmt.Sprintf("%s[%d]", list.field, i)
				result = append(result, Observation{
					Asset: ep.Target, Role: list.role, Algorithm: entry.Algorithm, Kind: "offered", Evidence: evidence, KeyBits: entry.KeySize,
				})
				if list.field == "key" && entry.CAAlgorithm != "" {
					result = append(result, Observation{
						Asset: ep.Target, Role: "SSH certificate CA", Algorithm: entry.CAAlgorithm,
						Kind: "observed", Evidence: evidence + ".ca_algorithm", KeyBits: entry.CASize,
					})
				}
			}
		}
	}
	return result, nil
}

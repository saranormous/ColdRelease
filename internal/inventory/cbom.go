package inventory

import (
	"errors"
	"fmt"
	"strings"
)

type component struct {
	Type       string            `json:"type"`
	Name       string            `json:"name"`
	Ref        string            `json:"bom-ref"`
	Components []component       `json:"components"`
	Crypto     *cryptoProperties `json:"cryptoProperties"`
}

type cryptoProperties struct {
	AssetType string `json:"assetType"`
	Algorithm struct {
		Functions []string `json:"cryptoFunctions"`
	} `json:"algorithmProperties"`
	Certificate struct {
		Signature string `json:"signatureAlgorithmRef"`
		PublicKey string `json:"subjectPublicKeyRef"`
	} `json:"certificateProperties"`
	Material struct {
		Type         string `json:"type"`
		AlgorithmRef string `json:"algorithmRef"`
		Size         int    `json:"size"`
	} `json:"relatedCryptoMaterialProperties"`
	Protocol struct {
		Type    string   `json:"type"`
		Version string   `json:"version"`
		Refs    []string `json:"cryptoRefArray"`
	} `json:"protocolProperties"`
}

func parseCBOM(data []byte) ([]Observation, error) {
	var bom struct {
		Format      string      `json:"bomFormat"`
		SpecVersion string      `json:"specVersion"`
		Components  []component `json:"components"`
		Metadata    struct {
			Component *component `json:"component"`
		} `json:"metadata"`
	}
	if err := decode(data, &bom, false); err != nil {
		return nil, err
	}
	if bom.Format != "CycloneDX" || (bom.SpecVersion != "1.6" && bom.SpecVersion != "1.7") {
		return nil, errors.New("expected a CycloneDX 1.6 or 1.7 JSON BOM")
	}

	// Traverse nested components once to index references, then report each
	// cryptographic asset. References remain useful if a producer omitted a node.
	var entries []component
	refs := make(map[string]component)
	var visit func(component) error
	visit = func(entry component) error {
		if entry.Ref != "" {
			if _, exists := refs[entry.Ref]; exists {
				return fmt.Errorf("repeated bom-ref %q", entry.Ref)
			}
			refs[entry.Ref] = entry
		}
		if entry.Type == "cryptographic-asset" {
			if entry.Crypto == nil || entry.Name == "" || entry.Crypto.AssetType == "" {
				return errors.New("cryptographic asset needs a name and cryptoProperties.assetType")
			}
			entries = append(entries, entry)
		}
		for _, child := range entry.Components {
			if err := visit(child); err != nil {
				return err
			}
		}
		return nil
	}
	if bom.Metadata.Component != nil {
		if err := visit(*bom.Metadata.Component); err != nil {
			return nil, err
		}
	}
	for _, entry := range bom.Components {
		if err := visit(entry); err != nil {
			return nil, err
		}
	}

	var result []Observation
	for _, entry := range entries {
		props := entry.Crypto
		evidence := entry.Ref
		if evidence == "" {
			evidence = entry.Name
		}
		add := func(role, display, ref string, bits int) {
			pointer := evidence
			if ref != "" {
				pointer += " -> " + ref
				display = refs[ref].Name
			}
			if display == "" {
				display = "Unknown"
			}
			result = append(result, Observation{
				Asset: entry.Name, Role: role, Algorithm: display, Kind: "declared", Evidence: pointer, KeyBits: bits,
			})
		}
		switch props.AssetType {
		case "algorithm":
			role := strings.Join(props.Algorithm.Functions, ", ")
			if role == "" {
				role = "algorithm"
			}
			add(role, entry.Name, "", 0)
		case "certificate":
			add("certificate signature", "", props.Certificate.Signature, 0)
			add("certificate public key", "", props.Certificate.PublicKey, 0)
		case "protocol":
			if props.Protocol.Type != "" {
				add("protocol", strings.TrimSpace(props.Protocol.Type+" "+props.Protocol.Version), "", 0)
			}
			for _, ref := range props.Protocol.Refs {
				add("protocol algorithm reference", "", ref, 0)
			}
		case "related-crypto-material":
			role := "cryptographic material"
			if props.Material.Type != "" {
				role += " (" + props.Material.Type + ")"
			}
			add(role, "", props.Material.AlgorithmRef, props.Material.Size)
		default:
			return nil, fmt.Errorf("unsupported cryptographic asset type %q", props.AssetType)
		}
	}
	return result, nil
}

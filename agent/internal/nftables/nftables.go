package nftables

import (
	"fmt"
	"os/exec"
	"strings"
)

const (
	tableName   = "wiremesh"
	tableFamily = "inet"
)

// Rule represents an nftables rule
type Rule struct {
	Table   string
	Chain   string
	Rule    string
	Comment string
}

// InitTable creates the WireMesh nftables table
func InitTable() error {
	// Create table
	cmd := exec.Command("nft", "add", "table", tableFamily, tableName)
	output, err := cmd.CombinedOutput()
	if err != nil {
		// Table may already exist
		if !strings.Contains(string(output), "exists") {
			return fmt.Errorf("failed to create nftables table: %s", string(output))
		}
	}

	// Create forward chain
	chainCmd := exec.Command("nft", "add", "chain", tableFamily, tableName, "forward",
		"{", "type", "filter", "hook", "forward", "priority", "0", ";", "policy", "accept", ";", "}")
	_ = chainCmd.Run()

	// Create input chain
	inputChainCmd := exec.Command("nft", "add", "chain", tableFamily, tableName, "input",
		"{", "type", "filter", "hook", "input", "priority", "0", ";", "policy", "accept", ";", "}")
	_ = inputChainCmd.Run()

	return nil
}

// ApplyRules applies nftables rules
func ApplyRules(rules []Rule) error {
	// Flush existing rules in our chains
	_ = exec.Command("nft", "flush", "chain", tableFamily, tableName, "forward").Run()
	_ = exec.Command("nft", "flush", "chain", tableFamily, tableName, "input").Run()

	for _, rule := range rules {
		if err := addRule(rule); err != nil {
			return fmt.Errorf("failed to add rule: %w", err)
		}
	}
	return nil
}

// addRule adds a single nftables rule
func addRule(rule Rule) error {
	chain := rule.Chain
	if chain == "" {
		chain = "forward"
	}

	args := []string{"add", "rule", tableFamily, tableName, chain}

	// Parse rule string into args (split by spaces, respecting quotes)
	ruleParts := tokenize(rule.Rule)
	args = append(args, ruleParts...)

	if rule.Comment != "" {
		args = append(args, "comment", fmt.Sprintf("%q", rule.Comment))
	}

	cmd := exec.Command("nft", args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("nft command failed: %s", string(output))
	}
	return nil
}

// FlushTable removes all rules from the WireMesh table
func FlushTable() error {
	cmd := exec.Command("nft", "flush", "table", tableFamily, tableName)
	return cmd.Run()
}

// DeleteTable removes the WireMesh table entirely
func DeleteTable() error {
	cmd := exec.Command("nft", "delete", "table", tableFamily, tableName)
	return cmd.Run()
}

// IsAvailable checks if nftables is available on the system
func IsAvailable() bool {
	_, err := exec.LookPath("nft")
	return err == nil
}

// AddMasquerade adds a masquerade rule for NAT (used by exit nodes and hubs)
func AddMasquerade(interfaceName string) error {
	args := []string{"add", "rule", tableFamily, tableName, "postrouting",
		"oifname", interfaceName, "masquerade"}

	// Create postrouting chain if not exists
	_ = exec.Command("nft", "add", "chain", tableFamily, tableName, "postrouting",
		"{", "type", "nat", "hook", "postrouting", "priority", "100", ";", "}").Run()

	cmd := exec.Command("nft", args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to add masquerade: %s", string(output))
	}
	return nil
}

// tokenize splits a string into tokens, respecting double quotes
func tokenize(s string) []string {
	var tokens []string
	var current strings.Builder
	inQuotes := false

	for _, ch := range s {
		switch ch {
		case '"':
			inQuotes = !inQuotes
		case ' ', '\t':
			if !inQuotes {
				if current.Len() > 0 {
					tokens = append(tokens, current.String())
					current.Reset()
				}
			} else {
				current.WriteRune(ch)
			}
		default:
			current.WriteRune(ch)
		}
	}
	if current.Len() > 0 {
		tokens = append(tokens, current.String())
	}

	return tokens
}

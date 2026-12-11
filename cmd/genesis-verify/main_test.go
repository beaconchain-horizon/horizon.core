package main

import (
	"os"
	"strings"
	"testing"
)

func TestVerifyLockedGenesisArtifact(t *testing.T) {
	data, err := os.ReadFile("../../GENESIS.json")
	if err != nil { t.Fatal(err) }
	if err := verifyGenesis(data); err != nil { t.Fatalf("locked Genesis rejected: %v", err) }
}

func TestVerifyGenesisRejectsMutatedSignature(t *testing.T) {
	data, err := os.ReadFile("../../GENESIS.json")
	if err != nil { t.Fatal(err) }
	mutated := strings.Replace(string(data), "afac005b", "bfac005b", 1)
	if mutated == string(data) { t.Fatal("test signature marker not found") }
	if err := verifyGenesis([]byte(mutated)); err == nil { t.Fatal("mutated Genesis signature unexpectedly verified") }
}

func TestVerifyGenesisRejectsChainIDDrift(t *testing.T) {
	data, err := os.ReadFile("../../GENESIS.json")
	if err != nil { t.Fatal(err) }
	mutated := strings.Replace(string(data), "horizon-core-v1.5", "horizon-core-v1.4", 1)
	if err := verifyGenesis([]byte(mutated)); err == nil { t.Fatal("unapproved chain ID drift unexpectedly accepted") }
}

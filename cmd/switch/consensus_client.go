package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type ConsensusTx struct {
	TxID        string  `json:"tx_id"`
	From        string  `json:"from"`
	To          string  `json:"to"`
	Amount      float64 `json:"amount"`
	LicenseID   string  `json:"license_id"`
	LicenseHash string  `json:"license_hash"`
	Type        string  `json:"type"`
	Payload     string  `json:"payload"`
}

type ConsensusLicense struct {
	LicenseID     string `json:"license_id"`
	UserID        string `json:"user_id"`
	ProductID     string `json:"product_id"`
	Volume        int64  `json:"volume"`
	Used          int64  `json:"used"`
	Duration      int64  `json:"duration"`
	LicenseType   string `json:"license_type"`
	IssuedAt      int64  `json:"issued_at"`
	ExpiresAt     int64  `json:"expires_at"`
	HardwareID    string `json:"hardware_id"`
	Status        string `json:"status"`
	Signature     string `json:"signature"`
	MerkleRoot    string `json:"merkle_root"`
	WOTSSignature string `json:"wots_signature"`
	WOTSPubKey    string `json:"wots_pubkey"`
}

type ConsensusPayload struct {
	BlockNumber    uint64             `json:"block_number"`
	BlockHash      string             `json:"block_hash"`
	PrevHash       string             `json:"prev_hash"`
	MerkleRoot     string             `json:"merkle_root"`
	MerkleType     string             `json:"merkle_type"`
	Timestamp      int64              `json:"timestamp"`
	TxCount        int                `json:"tx_count"`
	Signature      string             `json:"signature"`
	SignerAddr     string             `json:"signer_addr"`
	BlockLicenseID string             `json:"block_license_id"`
	Licenses       []ConsensusLicense `json:"licenses"`
	Txs            []ConsensusTx      `json:"txs"`
}

type ConsensusVote struct {
	Role   string `json:"role"`
	Vote   string `json:"vote"`
	Reason string `json:"reason"`
}

type licenseCommitmentPayload struct {
	LicenseID     string `json:"license_id"`
	UserID        string `json:"user_id"`
	ProductID     string `json:"product_id"`
	Volume        int64  `json:"volume"`
	LicenseType   string `json:"license_type"`
	Duration      int64  `json:"duration"`
	MerkleRoot    string `json:"merkle_root"`
	WOTSPubKey    string `json:"wots_pubkey"`
	IssuedAt      int64  `json:"issued_at"`
	ExpiresAt     int64  `json:"expires_at"`
	HardwareID    string `json:"hardware_id"`
	Signature     string `json:"signature"`
	WOTSSignature string `json:"wots_signature"`
}

func ConsensusLicenseHash(lic ConsensusLicense) (string, error) {
	p := licenseCommitmentPayload{
		LicenseID: lic.LicenseID, UserID: lic.UserID, ProductID: lic.ProductID,
		Volume: lic.Volume, LicenseType: lic.LicenseType, Duration: lic.Duration,
		MerkleRoot: lic.MerkleRoot, WOTSPubKey: lic.WOTSPubKey,
		IssuedAt: lic.IssuedAt, ExpiresAt: lic.ExpiresAt, HardwareID: lic.HardwareID,
		Signature: lic.Signature, WOTSSignature: lic.WOTSSignature,
	}
	b, err := json.Marshal(p)
	if err != nil { return "", err }
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}

type consensusNode struct { port int; role string }

func postConsensusVote(client *http.Client, port int, body []byte) (ConsensusVote, error) {
	var vote ConsensusVote
	url := fmt.Sprintf("http://127.0.0.1:%d/consensus", port)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil { return vote, err }
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil { return vote, err }
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 { return vote, fmt.Errorf("HTTP status %d", resp.StatusCode) }
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&vote); err != nil {
		return vote, fmt.Errorf("invalid vote response: %w", err)
	}
	if vote.Role == "" || vote.Vote == "" { return vote, fmt.Errorf("vote response missing role or vote") }
	return vote, nil
}

func RequestConsensus(payload ConsensusPayload) (bool, map[string]string, error) {
	votes := make(map[string]string)
	if payload.BlockNumber == 0 { return false, votes, fmt.Errorf("block number must be positive") }
	if payload.TxCount != len(payload.Txs) {
		return false, votes, fmt.Errorf("transaction count mismatch: payload=%d actual=%d", payload.TxCount, len(payload.Txs))
	}
	body, err := json.Marshal(payload)
	if err != nil { return false, votes, fmt.Errorf("marshal consensus payload: %w", err) }
	nodes := []consensusNode{
		{9001, "Merkle"}, {9002, "Hash"}, {9003, "ECDSA"}, {9004, "Type"},
		{9005, "Volume"}, {9006, "Time"}, {9007, "User"},
	}
	client := &http.Client{Timeout: 30 * time.Second}
	type result struct { expected string; vote ConsensusVote; err error }
	results := make(chan result, len(nodes))
	for _, node := range nodes {
		n := node
		go func() {
			v, e := postConsensusVote(client, n.port, body)
			results <- result{expected:n.role, vote:v, err:e}
		}()
	}
	criticalAccept, majorityAccept := 0, 0
	for range nodes {
		r := <-results
		if r.err != nil {
			votes[r.expected] = "ERROR: " + r.err.Error()
			continue
		}
		if r.vote.Role != r.expected {
			votes[r.expected] = "REJECT (unexpected role: " + r.vote.Role + ")"
			continue
		}
		votes[r.expected] = r.vote.Vote + " (" + r.vote.Reason + ")"
		if r.vote.Vote == "ACCEPT" {
			switch r.expected {
			case "Merkle", "Hash", "ECDSA", "Type": criticalAccept++
			case "Volume", "Time", "User": majorityAccept++
			}
		}
	}
	if criticalAccept != 4 { return false, votes, fmt.Errorf("critical validators failed: %d/4", criticalAccept) }
	if majorityAccept < 2 { return false, votes, fmt.Errorf("policy majority failed: %d/3", majorityAccept) }

	// AgentGuardian is a separate veto observer, never an eighth PBFT vote.
	guardian, err := postConsensusVote(client, 9008, body)
	if err != nil {
		votes["AgentGuardian"] = "VETO: " + err.Error()
		return false, votes, fmt.Errorf("AgentGuardian unavailable; fail-closed: %w", err)
	}
	votes["AgentGuardian"] = guardian.Vote + " (" + guardian.Reason + ")"
	if guardian.Role != "AgentGuardian" || guardian.Vote != "ACCEPT" {
		return false, votes, fmt.Errorf("AgentGuardian vetoed or returned an invalid role")
	}
	return true, votes, nil
}

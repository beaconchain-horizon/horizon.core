package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/big"
	"net/http"
	"os"
	"strings"
	"sync"

	secp256k1 "github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/decred/dcrd/dcrec/secp256k1/v4/ecdsa"
)

const (
	authorityPublicKeyHex = "04cf6aaaba8e7a6fddde63a2e2588553dc95503d2de6b2a5c78f4a30a0b91b0aca4d28d06fc1ccbaf730abe1dcda7c29726dab18008353b521c9253c04b1641214"
	maxGuardianBodyBytes  = 128 << 20
	maxGuardianTxCount    = 5000
)

type VR struct {
	Role   string `json:"role"`
	Vote   string `json:"vote"`
	Reason string `json:"reason"`
}

type GuardianTx struct {
	TxID        string  `json:"tx_id"`
	From        string  `json:"from"`
	To          string  `json:"to"`
	Amount      float64 `json:"amount"`
	LicenseID   string  `json:"license_id"`
	LicenseHash string  `json:"license_hash"`
	Type        string  `json:"type"`
	Payload     string  `json:"payload"`
}

type GuardianLicense struct {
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

type P struct {
	BlockNumber    uint64            `json:"block_number"`
	BlockHash      string            `json:"block_hash"`
	PrevHash       string            `json:"prev_hash"`
	MerkleRoot     string            `json:"merkle_root"`
	MerkleType     string            `json:"merkle_type"`
	Timestamp      int64             `json:"timestamp"`
	TxCount        int               `json:"tx_count"`
	Signature      string            `json:"signature"`
	SignerAddr     string            `json:"signer_addr"`
	BlockLicenseID string            `json:"block_license_id"`
	Txs            []GuardianTx      `json:"txs"`
	Licenses       []GuardianLicense `json:"licenses"`
}

type licenseSigningPayload struct {
	LicenseID   string `json:"license_id"`
	UserID      string `json:"user_id"`
	ProductID   string `json:"product_id"`
	Volume      int64  `json:"volume"`
	LicenseType string `json:"license_type"`
	Duration    int64  `json:"duration"`
	MerkleRoot  string `json:"merkle_root"`
	WOTSPubKey  string `json:"wots_pubkey"`
	IssuedAt    int64  `json:"issued_at"`
	ExpiresAt   int64  `json:"expires_at"`
	HardwareID  string `json:"hardware_id"`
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

var (
	blocks int64
	txs    int64
	mu     sync.Mutex
)

func main() {
	port := os.Getenv("AGENT_NODE_PORT")
	if port == "" {
		port = "9008"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", health)
	mux.HandleFunc("/consensus", consensus)
	mux.HandleFunc("/stats", statsHandler)
	if monitorRoot := os.Getenv("HORIZON_MONITOR_ROOT"); monitorRoot != "" {
		mux.Handle("/", http.FileServer(http.Dir(monitorRoot)))
	}
	bind := os.Getenv("AGENT_NODE_BIND")
	if bind == "" {
		bind = "127.0.0.1"
	}
	addr := bind + ":" + port
	log.Printf("Agent Guardian on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func health(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"role": "AgentGuardian", "status": "online"})
}

func consensus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		_ = json.NewEncoder(w).Encode(VR{Role: "AgentGuardian", Vote: "REJECT", Reason: "POST required"})
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxGuardianBodyBytes+1))
	if err != nil || len(body) > maxGuardianBodyBytes {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		_ = json.NewEncoder(w).Encode(VR{Role: "AgentGuardian", Vote: "REJECT", Reason: "request body too large or unreadable"})
		return
	}
	var p P
	if err := json.Unmarshal(body, &p); err != nil {
		_ = json.NewEncoder(w).Encode(VR{Role: "AgentGuardian", Vote: "REJECT", Reason: "bad json"})
		return
	}
	if err := verifyGuardianPayload(p); err != nil {
		_ = json.NewEncoder(w).Encode(VR{Role: "AgentGuardian", Vote: "REJECT", Reason: err.Error()})
		return
	}
	mu.Lock()
	blocks++
	txs += int64(p.TxCount)
	b, t := blocks, txs
	mu.Unlock()
	_ = json.NewEncoder(w).Encode(VR{Role: "AgentGuardian", Vote: "ACCEPT", Reason: fmt.Sprintf("independent Merkle, block-hash, ECDSA and license-commitment verification passed; accepted_blocks=%d accepted_txs=%d", b, t)})
}

func verifyGuardianPayload(p P) error {
	pubBytes, err := hex.DecodeString(authorityPublicKeyHex)
	if err != nil {
		return fmt.Errorf("configured authority public key is invalid")
	}
	pub, err := secp256k1.ParsePubKey(pubBytes)
	if err != nil {
		return fmt.Errorf("configured authority public key cannot be parsed")
	}
	return verifyGuardianPayloadWithPubKey(p, pub)
}

func verifyGuardianPayloadWithPubKey(p P, pub *secp256k1.PublicKey) error {
	if pub == nil {
		return fmt.Errorf("authority public key is missing")
	}
	if p.BlockNumber == 0 || p.Timestamp <= 0 || strings.TrimSpace(p.SignerAddr) == "" {
		return fmt.Errorf("incomplete block identity")
	}
	if p.TxCount <= 0 || p.TxCount > maxGuardianTxCount || p.TxCount != len(p.Txs) {
		return fmt.Errorf("invalid transaction count")
	}
	if p.MerkleType != "binary" && p.MerkleType != "ternary" {
		return fmt.Errorf("unsupported Merkle type")
	}
	if _, err := decodeFixedHex(p.PrevHash, 32); err != nil {
		return fmt.Errorf("invalid previous block hash")
	}
	if _, err := decodeFixedHex(p.BlockHash, 32); err != nil {
		return fmt.Errorf("invalid block hash")
	}
	if _, err := decodeFixedHex(p.MerkleRoot, 32); err != nil {
		return fmt.Errorf("invalid Merkle root")
	}
	sigBytes, err := decodeFixedHex(p.Signature, 64)
	if err != nil {
		return fmt.Errorf("invalid block signature encoding")
	}

	licenseMap := make(map[string]GuardianLicense, len(p.Licenses))
	for _, lic := range p.Licenses {
		if lic.LicenseID == "" || lic.UserID == "" {
			return fmt.Errorf("license identity is incomplete")
		}
		if _, exists := licenseMap[lic.LicenseID]; exists {
			return fmt.Errorf("duplicate license in block")
		}
		if err := verifyGuardianLicenseSignature(lic, pub); err != nil {
			return err
		}
		licenseMap[lic.LicenseID] = lic
	}

	referenced := make(map[string]bool, len(licenseMap))
	seenTxIDs := make(map[string]bool, len(p.Txs))
	leaves := make([][]byte, len(p.Txs))
	for i, tx := range p.Txs {
		if tx.TxID == "" || seenTxIDs[tx.TxID] {
			return fmt.Errorf("missing or duplicate transaction ID")
		}
		seenTxIDs[tx.TxID] = true
		if tx.LicenseID == "" {
			if tx.From != "system" && tx.Type != "CEREMONY" {
				return fmt.Errorf("customer transaction has no license ID")
			}
			if tx.LicenseHash != "" {
				return fmt.Errorf("license hash exists without license ID")
			}
		} else {
			lic, ok := licenseMap[tx.LicenseID]
			if !ok {
				return fmt.Errorf("transaction references a license absent from the block")
			}
			expected, err := guardianLicenseHash(lic)
			if err != nil || expected != tx.LicenseHash {
				return fmt.Errorf("transaction license commitment mismatch")
			}
			referenced[tx.LicenseID] = true
		}
		encoded, err := json.Marshal(tx)
		if err != nil {
			return fmt.Errorf("transaction serialization failed")
		}
		leaf := sha256.Sum256(encoded)
		leaves[i] = leaf[:]
	}
	for licenseID := range licenseMap {
		if !referenced[licenseID] {
			return fmt.Errorf("unreferenced license in block")
		}
	}

	var computedRoot string
	if p.MerkleType == "ternary" {
		computedRoot = guardianTernaryRoot(leaves)
	} else {
		computedRoot = guardianBinaryRoot(leaves)
	}
	if computedRoot != p.MerkleRoot {
		return fmt.Errorf("Merkle root mismatch")
	}

	// Match the canonical block identity used by cmd/switch/license_chain.go:
	// HZBLK1|<block number>|<previous hash>|<Merkle root>|<timestamp>
	canonicalMessage := fmt.Sprintf("HZBLK1|%d|%s|%s|%d", p.BlockNumber, p.PrevHash, p.MerkleRoot, p.Timestamp)
	computedBlockHash := sha256.Sum256([]byte(canonicalMessage))
	if hex.EncodeToString(computedBlockHash[:]) != p.BlockHash {
		return fmt.Errorf("block hash mismatch")
	}
	if !verifyRawECDSA(pub, computedBlockHash[:], sigBytes) {
		return fmt.Errorf("block ECDSA signature invalid")
	}
	return nil
}

func verifyGuardianLicenseSignature(lic GuardianLicense, pub *secp256k1.PublicKey) error {
	if lic.WOTSSignature != "" || lic.WOTSPubKey != "" {
		return fmt.Errorf("WOTS+ is quarantined: Guardian accepts only the audited ECDSA-only envelope")
	}
	sig, err := decodeFixedHex(lic.Signature, 64)
	if err != nil {
		return fmt.Errorf("invalid license ECDSA signature encoding: %s", lic.LicenseID)
	}
	payload := licenseSigningPayload{
		LicenseID: lic.LicenseID, UserID: lic.UserID, ProductID: lic.ProductID,
		Volume: lic.Volume, LicenseType: lic.LicenseType, Duration: lic.Duration,
		MerkleRoot: lic.MerkleRoot, WOTSPubKey: lic.WOTSPubKey,
		IssuedAt: lic.IssuedAt, ExpiresAt: lic.ExpiresAt, HardwareID: lic.HardwareID,
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("license canonical serialization failed: %s", lic.LicenseID)
	}
	digest := sha256.Sum256(encoded)
	if !verifyRawECDSA(pub, digest[:], sig) {
		return fmt.Errorf("license ECDSA signature invalid: %s", lic.LicenseID)
	}
	return nil
}

func guardianLicenseHash(lic GuardianLicense) (string, error) {
	payload := licenseCommitmentPayload{
		LicenseID: lic.LicenseID, UserID: lic.UserID, ProductID: lic.ProductID,
		Volume: lic.Volume, LicenseType: lic.LicenseType, Duration: lic.Duration,
		MerkleRoot: lic.MerkleRoot, WOTSPubKey: lic.WOTSPubKey,
		IssuedAt: lic.IssuedAt, ExpiresAt: lic.ExpiresAt, HardwareID: lic.HardwareID,
		Signature: lic.Signature, WOTSSignature: lic.WOTSSignature,
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:]), nil
}

func decodeFixedHex(value string, size int) ([]byte, error) {
	if len(value) != size*2 {
		return nil, fmt.Errorf("wrong hex length")
	}
	decoded, err := hex.DecodeString(value)
	if err != nil || len(decoded) != size {
		return nil, fmt.Errorf("invalid hex")
	}
	return decoded, nil
}

func verifyRawECDSA(pub *secp256k1.PublicKey, digest, rawSig []byte) bool {
	if pub == nil || len(digest) != sha256.Size || len(rawSig) != 64 {
		return false
	}
	var r, s secp256k1.ModNScalar
	if r.SetByteSlice(rawSig[:32]) || s.SetByteSlice(rawSig[32:]) || r.IsZero() || s.IsZero() {
		return false
	}
	halfN := new(big.Int).Rsh(new(big.Int).Set(secp256k1.S256().Params().N), 1)
	if new(big.Int).SetBytes(rawSig[32:]).Cmp(halfN) > 0 {
		return false
	}
	return ecdsa.NewSignature(&r, &s).Verify(digest, pub)
}

func guardianBinaryRoot(leaves [][]byte) string {
	level := cloneLeaves(leaves)
	for len(level) > 1 {
		next := make([][]byte, 0, (len(level)+1)/2)
		for i := 0; i < len(level); i += 2 {
			left, right := level[i], level[i]
			if i+1 < len(level) {
				right = level[i+1]
			}
			h := sha256.New()
			_, _ = h.Write(left)
			_, _ = h.Write(right)
			next = append(next, h.Sum(nil))
		}
		level = next
	}
	return hex.EncodeToString(level[0])
}

func guardianTernaryRoot(leaves [][]byte) string {
	level := cloneLeaves(leaves)
	for len(level) > 1 {
		next := make([][]byte, 0, (len(level)+2)/3)
		for i := 0; i < len(level); i += 3 {
			a, b, c := level[i], level[i], level[i]
			if i+1 < len(level) {
				b = level[i+1]
			}
			if i+2 < len(level) {
				c = level[i+2]
			} else {
				c = b
			}
			h := sha256.New()
			_, _ = h.Write(a)
			_, _ = h.Write(b)
			_, _ = h.Write(c)
			next = append(next, h.Sum(nil))
		}
		level = next
	}
	return hex.EncodeToString(level[0])
}

func cloneLeaves(leaves [][]byte) [][]byte {
	level := make([][]byte, len(leaves))
	for i, leaf := range leaves {
		level[i] = append([]byte(nil), leaf...)
	}
	return level
}

func statsHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	mu.Lock()
	defer mu.Unlock()
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"role": "AgentGuardian", "accepted_blocks": blocks, "accepted_txs": txs})
}

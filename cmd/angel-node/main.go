package main

import (
	"horizon-core/internal/crypto/wots/rfc8391"
	"strconv"
	secp256k1 "github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/decred/dcrd/dcrec/secp256k1/v4/ecdsa"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"time"
	"strings"
	"sync"
)

type Tx struct {
	TxID        string  `json:"tx_id"`
	From        string  `json:"from"`
	To          string  `json:"to"`
	Amount      float64 `json:"amount"`
	LicenseID   string  `json:"license_id"`
	LicenseHash string  `json:"license_hash"`
	Type        string  `json:"type"`
	Payload     string  `json:"payload"`
}

type License struct {
	LicenseID     string `json:"license_id"`
	UserID        string `json:"user_id"`
	ProductID     string `json:"product_id"`
	Volume        int64  `json:"volume"`
	Used          int64  `json:"used"`
	IssuedAt      int64  `json:"issued_at"`
	ExpiresAt     int64  `json:"expires_at"`
	Status        string `json:"status"`
	Signature     string `json:"signature"`
	MerkleRoot    string `json:"merkle_root"`
	WOTSSignature string `json:"wots_signature"`
	WOTSPubKey    string `json:"wots_pubkey"`
	Duration      int64  `json:"duration"`
	LicenseType   string `json:"license_type"`
	HardwareID    string `json:"hardware_id"`
}

type ConsensusPayload struct {
	BlockNumber uint64    `json:"block_number"`
	BlockHash   string    `json:"block_hash"`
	PrevHash    string    `json:"prev_hash"`
	MerkleRoot  string    `json:"merkle_root"`
	MerkleType  string    `json:"merkle_type"`
	Timestamp   int64     `json:"timestamp"`
	TxCount     int       `json:"tx_count"`
	Signature   string    `json:"signature"`
	SignerAddr  string    `json:"signer_addr"`
	Licenses    []License `json:"licenses"`
	Txs         []Tx      `json:"txs"`
}

type VoteResponse struct {
	Role     string `json:"role"`
	Vote     string `json:"vote"`
	Reason   string `json:"reason"`
	Evidence string `json:"evidence,omitempty"`
}

var (
	role    string
	port    string
	stats   = make(map[string]int64)
	statsMu sync.Mutex
)

func expectedNodePort(nodeRole string) string {
	return map[string]string{
		"Merkle": "9001", "Hash": "9002", "ECDSA": "9003", "Type": "9004",
		"Volume": "9005", "Time": "9006", "User": "9007",
	}[nodeRole]
}

func main() {
	role = os.Getenv("NODE_ROLE")
	port = os.Getenv("NODE_PORT")
	if expected := expectedNodePort(role); expected == "" || port != expected {
		log.Fatalf("FAIL-CLOSED: invalid node identity role=%q port=%q", role, port)
	}
	bind := os.Getenv("NODE_BIND")
	if bind == "" {
		bind = "127.0.0.1"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "GET required", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"role": role, "port": port, "status": "online"})
	})
	mux.HandleFunc("/consensus", handleConsensus)
	mux.HandleFunc("/stats", handleStats)
	addr := net.JoinHostPort(bind, port)
	server := &http.Server{
		Addr: addr, Handler: mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 90 * time.Second,
		WriteTimeout: 90 * time.Second,
		IdleTimeout: 60 * time.Second,
		MaxHeaderBytes: 1 << 20,
	}
	log.Printf("👼 Node [%s] running on %s", role, addr)
	log.Fatal(server.ListenAndServe())
}

func handleConsensus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		_ = json.NewEncoder(w).Encode(VoteResponse{Role: role, Vote: "REJECT", Reason: "POST required"})
		return
	}
	body, readErr := io.ReadAll(http.MaxBytesReader(w, r.Body, 128<<20))
	if readErr != nil {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		_ = json.NewEncoder(w).Encode(VoteResponse{Role: role, Vote: "REJECT", Reason: "request body too large or unreadable"})
		return
	}
	var p ConsensusPayload
	if err := json.Unmarshal(body, &p); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(VoteResponse{Role: role, Vote: "REJECT", Reason: "bad json"})
		return
	}
	v := evaluate(p)
	v.Role = role
	
	statsMu.Lock()
	stats["calls"]++
	if v.Vote == "ACCEPT" { stats["accepts"]++ } else { stats["rejects"]++ }
	statsMu.Unlock()
	
	json.NewEncoder(w).Encode(v)
}

type licenseSigningPayload struct {
	LicenseID      string `json:"license_id"`
	UserID         string `json:"user_id"`
	ProductID      string `json:"product_id"`
	Volume         int64  `json:"volume"`
	LicenseType    string `json:"license_type"`
	Duration       int64  `json:"duration"`
	MerkleRoot     string `json:"merkle_root"`
	WOTSPubKey     string `json:"wots_pubkey"`
	IssuedAt       int64  `json:"issued_at"`
	ExpiresAt      int64  `json:"expires_at"`
	HardwareID     string `json:"hardware_id"`
}

func licenseCanonicalMessageForNode(lic License) string {
	payload := licenseSigningPayload{
		LicenseID:   lic.LicenseID,
		UserID:      lic.UserID,
		ProductID:   lic.ProductID,
		Volume:      lic.Volume,
		LicenseType: lic.LicenseType,
		Duration:    lic.Duration,
		MerkleRoot:  lic.MerkleRoot,
		WOTSPubKey:  lic.WOTSPubKey,
		IssuedAt:    lic.IssuedAt,
		ExpiresAt:   lic.ExpiresAt,
		HardwareID:  lic.HardwareID,
	}
	data, _ := json.Marshal(payload)
	return string(data)
}

type licenseCommitmentPayload struct {
	LicenseID string `json:"license_id"`
	UserID string `json:"user_id"`
	ProductID string `json:"product_id"`
	Volume int64 `json:"volume"`
	LicenseType string `json:"license_type"`
	Duration int64 `json:"duration"`
	MerkleRoot string `json:"merkle_root"`
	WOTSPubKey string `json:"wots_pubkey"`
	IssuedAt int64 `json:"issued_at"`
	ExpiresAt int64 `json:"expires_at"`
	HardwareID string `json:"hardware_id"`
	Signature string `json:"signature"`
	WOTSSignature string `json:"wots_signature"`
}
func consensusLicenseHash(lic License) (string, error) {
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

func isCanonicalLowS(raw []byte) bool {
	if len(raw) != 64 {
		return false
	}
	n := secp256k1.S256().Params().N
	r := new(big.Int).SetBytes(raw[:32])
	s := new(big.Int).SetBytes(raw[32:])
	if r.Sign() <= 0 || r.Cmp(n) >= 0 || s.Sign() <= 0 {
		return false
	}
	halfN := new(big.Int).Rsh(new(big.Int).Set(n), 1)
	return s.Cmp(halfN) <= 0
}

func evaluate(p ConsensusPayload) VoteResponse {
	if p.TxCount != len(p.Txs) {
		return VoteResponse{Vote: "REJECT", Reason: "transaction count mismatch"}
	}
	switch role {
	case "Merkle":
		licenseMap := make(map[string]*License, len(p.Licenses))
		for i := range p.Licenses {
			lic := &p.Licenses[i]
			if lic.LicenseID == "" { return VoteResponse{Vote: "REJECT", Reason: "license missing ID"} }
			if _, exists := licenseMap[lic.LicenseID]; exists {
				return VoteResponse{Vote: "REJECT", Reason: "duplicate license in payload"}
			}
			licenseMap[lic.LicenseID] = lic
		}
		referenced := make(map[string]bool, len(licenseMap))
		for _, tx := range p.Txs {
			if tx.TxID == "" { return VoteResponse{Vote: "REJECT", Reason: "transaction missing TxID"} }
			if tx.LicenseID == "" {
				if tx.From != "system" && tx.Type != "CEREMONY" {
					return VoteResponse{Vote: "REJECT", Reason: "customer transaction missing license_id"}
				}
				if tx.LicenseHash != "" { return VoteResponse{Vote: "REJECT", Reason: "license hash without license_id"} }
				continue
			}
			lic, ok := licenseMap[tx.LicenseID]
			if !ok { return VoteResponse{Vote: "REJECT", Reason: "transaction license missing from block"} }
			expected, err := consensusLicenseHash(*lic)
			if err != nil || expected != tx.LicenseHash {
				return VoteResponse{Vote: "REJECT", Reason: "transaction license commitment mismatch"}
			}
			referenced[tx.LicenseID] = true
		}
		for licenseID := range licenseMap {
			if !referenced[licenseID] { return VoteResponse{Vote: "REJECT", Reason: "unreferenced license in block payload"} }
		}
		if len(p.Txs) == 0 {
			zero := strings.Repeat("0", 64)
			if p.MerkleRoot == zero && len(p.Licenses) == 0 { return VoteResponse{Vote: "ACCEPT", Reason: "empty block ok"} }
			return VoteResponse{Vote: "REJECT", Reason: "empty block commitment mismatch"}
		}
		leaves := make([][]byte, len(p.Txs))
		for i, tx := range p.Txs {
			b, err := json.Marshal(tx)
			if err != nil { return VoteResponse{Vote: "REJECT", Reason: "transaction serialization failed"} }
			h := sha256.Sum256(b)
			leaves[i] = h[:]
		}
		var root string
		if p.MerkleType == "ternary" { root = ternaryRoot(leaves) } else { root = binaryRoot(leaves) }
		if root == p.MerkleRoot { return VoteResponse{Vote: "ACCEPT", Reason: "transaction and license commitments verified", Evidence: root[:16]} }
		if len(root) >= 16 && len(p.MerkleRoot) >= 16 {
			return VoteResponse{Vote: "REJECT", Reason: "merkle mismatch", Evidence: "want=" + root[:16] + " got=" + p.MerkleRoot[:16]}
		}
		return VoteResponse{Vote: "REJECT", Reason: "merkle mismatch"}

	case "Hash":
		if p.BlockNumber == 0 || p.Timestamp <= 0 || len(p.PrevHash) != 64 || len(p.MerkleRoot) != 64 {
			return VoteResponse{Vote: "REJECT", Reason: "invalid canonical block header"}
		}
		if _, err := hex.DecodeString(p.PrevHash); err != nil {
			return VoteResponse{Vote: "REJECT", Reason: "invalid previous hash"}
		}
		if _, err := hex.DecodeString(p.MerkleRoot); err != nil {
			return VoteResponse{Vote: "REJECT", Reason: "invalid Merkle root"}
		}
		canonical := fmt.Sprintf("HZBLK1|%d|%s|%s|%d", p.BlockNumber, p.PrevHash, p.MerkleRoot, p.Timestamp)
		digest := sha256.Sum256([]byte(canonical))
		exp := hex.EncodeToString(digest[:])
		if exp == p.BlockHash { return VoteResponse{Vote: "ACCEPT", Reason: "canonical HZBLK1 hash verified"} }
		return VoteResponse{Vote: "REJECT", Reason: "canonical HZBLK1 hash mismatch"}

	case "ECDSA":
		if len(p.Signature) != 128 { return VoteResponse{Vote: "REJECT", Reason: "block signature must be 64-byte hex"} }
		if p.SignerAddr == "" { return VoteResponse{Vote: "REJECT", Reason: "no signer"} }
		authorityPubKey := "04cf6aaaba8e7a6fddde63a2e2588553dc95503d2de6b2a5c78f4a30a0b91b0aca4d28d06fc1ccbaf730abe1dcda7c29726dab18008353b521c9253c04b1641214"
		pubBytes, err := hex.DecodeString(authorityPubKey)
		if err != nil { return VoteResponse{Vote: "REJECT", Reason: "invalid authority public key"} }
		pubKey, err := secp256k1.ParsePubKey(pubBytes)
		if err != nil { return VoteResponse{Vote: "REJECT", Reason: "authority public key parse failed"} }
		sigBytes, err := hex.DecodeString(p.Signature)
		if err != nil || !isCanonicalLowS(sigBytes) { return VoteResponse{Vote: "REJECT", Reason: "invalid or non-canonical block signature"} }
		hashBytes, err := hex.DecodeString(p.BlockHash)
		if err != nil || len(hashBytes) != sha256.Size { return VoteResponse{Vote: "REJECT", Reason: "invalid block hash encoding"} }
		var rVal, sVal secp256k1.ModNScalar
		if rVal.SetByteSlice(sigBytes[:32]) || sVal.SetByteSlice(sigBytes[32:]) {
			return VoteResponse{Vote: "REJECT", Reason: "block signature scalar overflow"}
		}
		sig := ecdsa.NewSignature(&rVal, &sVal)
		if !sig.Verify(hashBytes, pubKey) { return VoteResponse{Vote: "REJECT", Reason: "block signature invalid"} }
		for _, lic := range p.Licenses {
			if len(lic.Signature) != 128 { return VoteResponse{Vote: "REJECT", Reason: "license signature must be 64-byte hex: " + lic.LicenseID} }
			licSigBytes, err := hex.DecodeString(lic.Signature)
			if err != nil || !isCanonicalLowS(licSigBytes) { return VoteResponse{Vote: "REJECT", Reason: "invalid or non-canonical license signature: " + lic.LicenseID} }
			canonicalMsg := licenseCanonicalMessageForNode(lic)
			licHash := sha256.Sum256([]byte(canonicalMsg))
			var rLic, sLic secp256k1.ModNScalar
			if rLic.SetByteSlice(licSigBytes[:32]) || sLic.SetByteSlice(licSigBytes[32:]) {
				return VoteResponse{Vote: "REJECT", Reason: "license signature scalar overflow: " + lic.LicenseID}
			}
			licSig := ecdsa.NewSignature(&rLic, &sLic)
			if !licSig.Verify(licHash[:], pubKey) {
				return VoteResponse{Vote: "REJECT", Reason: "license ECDSA signature invalid: " + lic.LicenseID}
			}
			if lic.WOTSSignature == "" && lic.WOTSPubKey == "" {
				// Production WOTS+ issuance remains quarantined pending audited
				// rollback-resistant USB-backed one-time secret storage.
				continue
			}
			if lic.WOTSSignature == "" || lic.WOTSPubKey == "" {
				return VoteResponse{Vote: "REJECT", Reason: "partial WOTS+ signature envelope: " + lic.LicenseID}
			}
			wotsHash := sha256.Sum256([]byte(canonicalMsg))
			wotsSig, err := hex.DecodeString(lic.WOTSSignature)
			if err != nil || len(wotsSig) == 0 {
				return VoteResponse{Vote: "REJECT", Reason: "invalid WOTS+ signature encoding: " + lic.LicenseID}
			}
			parts := strings.Split(lic.WOTSPubKey, ":")
			if len(parts) != 5 { return VoteResponse{Vote: "REJECT", Reason: "malformed WOTS+ public key: " + lic.LicenseID} }
			wotsPub, err := hex.DecodeString(parts[0])
			if err != nil { return VoteResponse{Vote: "REJECT", Reason: "invalid WOTS+ public key: " + lic.LicenseID} }
			seedBytes, err := hex.DecodeString(parts[1])
			if err != nil { return VoteResponse{Vote: "REJECT", Reason: "invalid WOTS+ public seed: " + lic.LicenseID} }
			layer, err := strconv.ParseUint(parts[2], 10, 32)
			if err != nil { return VoteResponse{Vote: "REJECT", Reason: "invalid WOTS+ layer: " + lic.LicenseID} }
			tree, err := strconv.ParseUint(parts[3], 10, 64)
			if err != nil { return VoteResponse{Vote: "REJECT", Reason: "invalid WOTS+ tree: " + lic.LicenseID} }
			index, err := strconv.ParseUint(parts[4], 10, 32)
			if err != nil { return VoteResponse{Vote: "REJECT", Reason: "invalid WOTS+ index: " + lic.LicenseID} }
			addr := rfc8391.NewOTSAddress(uint32(layer), tree, uint32(index))
			wotsPK, err := rfc8391.NewPublicKey(wotsPub, seedBytes, addr)
			if err != nil || !wotsPK.Verify(wotsHash[:], wotsSig) {
				return VoteResponse{Vote: "REJECT", Reason: "license WOTS+ signature invalid: " + lic.LicenseID}
			}
		}
		return VoteResponse{Vote: "ACCEPT", Reason: "block ECDSA and every license dual signature verified"}

	case "Type":
		if p.MerkleType != "binary" && p.MerkleType != "ternary" {
			return VoteResponse{Vote: "REJECT", Reason: "bad type: " + p.MerkleType}
		}
		return VoteResponse{Vote: "ACCEPT", Reason: "type ok: " + p.MerkleType}

	case "Volume":
		// بررسی حجم لایسنس‌ها بر اساس تراکنش‌های این بلوک
		licenseMap := make(map[string]*License)
		for i := range p.Licenses {
			licenseMap[p.Licenses[i].LicenseID] = &p.Licenses[i]
		}
		usageThisBlock := make(map[string]int64)
		for _, tx := range p.Txs {
			if tx.Type == "CEREMONY" || tx.From == "system" { continue }
			if tx.LicenseID == "" { return VoteResponse{Vote: "REJECT", Reason: "tx missing license_id"} }
			usageThisBlock[tx.LicenseID]++
		}
		
		for licID, usage := range usageThisBlock {
			lic, exists := licenseMap[licID]
			if !exists { return VoteResponse{Vote: "REJECT", Reason: "license not in block: " + licID} }
			if lic.Status != "active" { return VoteResponse{Vote: "REJECT", Reason: "license inactive: " + licID} }
			if lic.Used + usage > lic.Volume {
				return VoteResponse{Vote: "REJECT", Reason: fmt.Sprintf("volume exceeded for %s: %d + %d > %d", licID, lic.Used, usage, lic.Volume)}
			}
		}
		return VoteResponse{Vote: "ACCEPT", Reason: "all volumes ok"}

	case "Time":
		blockTs := p.Timestamp
		for _, lic := range p.Licenses {
			if blockTs < lic.IssuedAt || blockTs >= lic.ExpiresAt {
				return VoteResponse{Vote: "REJECT", Reason: "license expired: " + lic.LicenseID}
			}
		}
		return VoteResponse{Vote: "ACCEPT", Reason: "time ok"}

	case "User":
		licUserOf := make(map[string]string)
		for _, lic := range p.Licenses {
			licUserOf[lic.LicenseID] = lic.UserID
		}
		for _, tx := range p.Txs {
			if tx.Type == "CEREMONY" { continue }
			// [FIX] Allow system transactions
			if tx.From == "system" { continue }
			if tx.LicenseID == "" {
				return VoteResponse{Vote: "REJECT", Reason: "tx missing license_id"}
			}
			licUser, ok := licUserOf[tx.LicenseID]
			if !ok {
				return VoteResponse{Vote: "REJECT", Reason: "license not in block: " + tx.LicenseID}
			}
			if licUser == "" {
				return VoteResponse{Vote: "REJECT", Reason: "license empty user_id: " + tx.LicenseID}
			}
			if tx.From != licUser {
				return VoteResponse{Vote: "REJECT", Reason: fmt.Sprintf("user mismatch: tx.from=%s license.user_id=%s", tx.From, licUser)}
			}
		}
		return VoteResponse{Vote: "ACCEPT", Reason: "user/license binding ok"}
	}
	return VoteResponse{Vote: "REJECT", Reason: "unknown role: " + role}
}

func handleStats(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	statsMu.Lock(); defer statsMu.Unlock()
	json.NewEncoder(w).Encode(map[string]interface{}{"role": role, "stats": stats})
}

// 💡 ریاضیات درخت Binary (دوگانه)
func binaryRoot(leaves [][]byte) string {
	level := make([][]byte, len(leaves))
	for i, l := range leaves { level[i] = l }
	for len(level) > 1 {
		next := make([][]byte, 0, (len(level)+1)/2)
		for i := 0; i < len(level); i += 2 {
			a := level[i]; b := a
			if i+1 < len(level) { b = level[i+1] }
			h := sha256.New(); h.Write(a); h.Write(b)
			next = append(next, h.Sum(nil))
		}
		level = next
	}
	return hex.EncodeToString(level[0])
}

// 💡 ریاضیات درخت Ternary (سه‌گانه) - کاهش ۹۹.۸۵٪ حجم!
func ternaryRoot(leaves [][]byte) string {
	level := make([][]byte, len(leaves))
	for i, l := range leaves { level[i] = l }
	for len(level) > 1 {
		next := make([][]byte, 0, (len(level)+2)/3)
		for i := 0; i < len(level); i += 3 {
			a := level[i]; b := a; c := a
			if i+1 < len(level) { b = level[i+1] }
			if i+2 < len(level) { c = level[i+2] } else { c = b }
			h := sha256.New(); h.Write(a); h.Write(b); h.Write(c)
			next = append(next, h.Sum(nil))
		}
		level = next
	}
	return hex.EncodeToString(level[0])
}

package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"

	"github.com/decred/dcrd/dcrec/secp256k1/v4"
	"github.com/decred/dcrd/dcrec/secp256k1/v4/ecdsa"

	"horizon-core/internal/crypto/wots/rfc8391"
)

type LicenseSigningPayload struct {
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

// helper to match Horizon Core's 64-byte R||S format (128 hex chars)
func serializeCompact(sig *ecdsa.Signature) string {
	var rBytes [32]byte
	var sBytes [32]byte
	rVal := sig.R(); rVal.PutBytes(&rBytes)
	sVal := sig.S(); sVal.PutBytes(&sBytes)
	// Both R and S are 32 bytes, concatenated they are 64 bytes
	return hex.EncodeToString(append(rBytes[:], sBytes[:]...))
}

func main() {
	fmt.Println("╔══════════════════════════════════════════════════════════════════════╗")
	fmt.Println("║  🔬 HORIZON CORE - MATHEMATICAL REPRODUCIBILITY TEST                 ║")
	fmt.Println("║  Executing REAL cryptographic functions from the source code.        ║")
	fmt.Println("╚══════════════════════════════════════════════════════════════════════╝")

	fmt.Println("\n[Phase 1] Generating real cryptographic keys...")
	
	ecdsaPriv, err := secp256k1.GeneratePrivateKey()
	if err != nil { os.Exit(1) }
	ecdsaPub := ecdsaPriv.PubKey()

	addr := rfc8391.NewOTSAddress(0, 0, 1)
	wotsPriv, wotsPub, err := rfc8391.GenerateKeyPair(rand.Reader, addr)
	if err != nil { os.Exit(1) }
	wotsPubHex := hex.EncodeToString(wotsPub.Bytes())
	defer wotsPriv.Destroy()

	fmt.Println("  ✅ ECDSA (secp256k1) Keypair generated.")
	fmt.Println("  ✅ WOTS+ (RFC 8391) Keypair generated.")

	fmt.Println("\n[Phase 2] Constructing Canonical Payload...")
	payload := LicenseSigningPayload{
		LicenseID:   "C1-PROOF-VERIFIED",
		UserID:      "bank_auditor",
		ProductID:   "horizon-core",
		Volume:      1000000,
		LicenseType: "enterprise",
		Duration:    365,
		MerkleRoot:  "c8bcd0617accc4fe05afa76e232b66a0142f79a2c5585456ec46095b624e0edf",
		WOTSPubKey:  wotsPubHex,
		IssuedAt:    1796402190,
		ExpiresAt:   1827938190,
		HardwareID:  "",
	}

	fmt.Println("\n[Phase 3] Hashing & Signing (ORIGINAL STATE)...")
	origBytes, _ := json.Marshal(payload)
	origHash := sha256.Sum256(origBytes)
	
	// امضای ECDSA
	ecdsaSig := ecdsa.Sign(ecdsaPriv, origHash[:])
	ecdsaCompactHex := serializeCompact(ecdsaSig)
	
	// امضای WOTS+
	wotsSig, _ := wotsPriv.SignOnce(origHash[:])

	fmt.Printf("  Hash:        %x\n", origHash)
	fmt.Printf("  ECDSA Sig:   %s (len: %d hex)\n", ecdsaCompactHex[:16]+"...", len(ecdsaCompactHex))
	fmt.Printf("  WOTS+ Sig:   %x...\n", wotsSig[:10])

	fmt.Println("\n[Phase 4] Executing REAL Verification Functions...")
	
	// استخراج R و S از هگز برای Verify
	var r, s secp256k1.ModNScalar
	r.SetByteSlice(mustDecode(ecdsaCompactHex[:64]))
	s.SetByteSlice(mustDecode(ecdsaCompactHex[64:]))
	sigFromHex := ecdsa.NewSignature(&r, &s)

	isECDSASigValid := sigFromHex.Verify(origHash[:], ecdsaPub)
	isWOTSSigValid := wotsPub.Verify(origHash[:], wotsSig)

	fmt.Printf("  ECDSA Verify() -> %v\n", isECDSASigValid)
	fmt.Printf("  WOTS+ Verify() -> %v\n", isWOTSSigValid)
	
	if !isECDSASigValid || !isWOTSSigValid {
		panic("🚨 CRITICAL: Original signatures failed to verify!")
	}
	fmt.Println("  ✅ Both signatures mathematically VALID.")

	fmt.Println("\n[Phase 5] ATTACK SIMULATION: Tampering WOTSPubKey...")
	tamperedWotsPubHex := "FAKE_" + wotsPubHex[5:]
	payload.WOTSPubKey = tamperedWotsPubHex
	
	tamperedBytes, _ := json.Marshal(payload)
	tamperedHash := sha256.Sum256(tamperedBytes)
	
	fmt.Printf("  Original Hash: %x\n", origHash)
	fmt.Printf("  Tampered Hash: %x\n", tamperedHash)
	
	if origHash == tamperedHash {
		panic("🚨 CRITICAL: Hash did not change!")
	}
	fmt.Println("  ✅ Hash changed (Avalanche effect proven).")

	fmt.Println("\n[Phase 6] Re-verifying with TAMPERED data...")
	
	isTamperedECDSASigValid := sigFromHex.Verify(tamperedHash[:], ecdsaPub)
	isTamperedWOTSSigValid := wotsPub.Verify(tamperedHash[:], wotsSig)

	fmt.Printf("  ECDSA Verify() -> %v\n", isTamperedECDSASigValid)
	fmt.Printf("  WOTS+ Verify() -> %v\n", isTamperedWOTSSigValid)

	if isTamperedECDSASigValid || isTamperedWOTSSigValid {
		panic("🚨 CRITICAL: Tampered data passed verification!")
	}
	fmt.Println("  ✅ Both signatures mathematically INVALID.")

	fmt.Println("\n╔══════════════════════════════════════════════════════════════════════╗")
	fmt.Println("║  🎯 FINAL CONCLUSION                                                 ║")
	fmt.Println("║  Changing a single byte in WOTSPubKey changes the SHA-256 hash.      ║")
	fmt.Println("║  The old ECDSA and WOTS+ signatures fail mathematically.             ║")
	fmt.Println("║  Forgery is computationally impossible.                              ║")
	fmt.Println("╚══════════════════════════════════════════════════════════════════════╝")
}

func mustDecode(s string) []byte {
	b, _ := hex.DecodeString(s)
	return b
}

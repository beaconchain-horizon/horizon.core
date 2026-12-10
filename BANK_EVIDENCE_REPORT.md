# HORIZON CORE v1.5 — BANK TECHNICAL EVIDENCE REPORT

**Date:** 2026-12-06
**Reference Tag:** v1.5-pq-secure2
**Prepared by:** Horizon Core Technical Team
**Status:** Ready for bank presentation (pending Tier 3)

## Evidence Tier Structure

| Tier | Definition | Usage in bank meeting |
|:---:|:---|:---|
| **Tier 1: Fact** | Verifiable by running a command | Screen share + demo |
| **Tier 2: Design Claim** | Backed by math proof or code | Reference to file/test |
| **Tier 3: Needs Independent Verification** | Requires third-party audit | Stated honestly |

---

## Section 1: TIER 1 — VERIFIED FACTS

### 1.1 Chain Integrity

**Claim:** Chain from Genesis to Block #2 is unbroken.

**Reproducible evidence:**

    git clone https://github.com/beaconchain-horizon/horizon.core.git
    cd horizon.core
    go run ./cmd/chain-verify

**Expected output:**

    OK genesis #0: 8c0763dd...7990603
    OK #1: hash=f981652e6c25.. prev=8c0763dd5b13..
    OK #2: hash=adc9cbb0ee4f.. prev=f981652e6c25.. tx=90000
    OK CHAIN INTACT: 3 blocks, head #2

**Proves:** prev_hash linkage between blocks.
**Does NOT prove:** individual block signature authenticity.

### 1.2 WOTS+ Signature

**Claim:** Each license has a 4288-hex-char WOTS+ signature.

**Observed (2026-12-06):**

    "wots_signature":"2be4b5c3f53e28e8a731b118f98bc520..."
    Length: 4288 hex chars = 2144 bytes

**Proves:** A 4288 hex char string is generated.
**Does NOT prove:** it is a valid WOTS+ signature (needs Tier 3).

### 1.3 ECDSA Signature

**Claim:** Each license has a 128-hex-char ECDSA signature.

**Observed:** signature field = 128 hex = 64 bytes (R||S).

### 1.4 USB Air-Gap Key Loading

**Claim:** Private key must be loaded from USB.

**Evidence:**

    Without USB: {"error":"USB key not found"}
    With USB:    {"public_addr":"0x616d...","status":"unlocked"}

**Proves:** Fail-closed without USB.
**Does NOT prove:** physical network isolation.

### 1.5 Performance Benchmarks (REAL — including failures)

| Test | Success Rate | TPS | Date |
|:---|:---:|:---:|:---:|
| 10K tx (single) | 100% | 2,190 | 2026-12-04 |
| 100K tx (single) | 45.8% | 159.72 | 2026-12-04 |
| 200 tx (batch) | 100% | 727 | 2026-12-06 |
| In-memory batch | N/A | 124,533 | historical |

**DISCLOSURE:** 100K test had 54.2% failure. Root cause: single-use X-Session-Token + Windows TCP TIME_WAIT.
**Production path:** /api/v1/tx/batch (up to 100K txs/request).

### 1.6 90,000 License Generation

    Insert rate: 7,673 licenses/sec
    Merkle depth: 17 levels
    Merkle root: fcaee33490d65e68d05a458bb5f107b03c32d884c82b8acc05003459391b6207

---

## Section 2: TIER 2 — DESIGN CLAIMS WITH PROOF

### 2.1 C-1: WOTS+ Public Key Binding

**Claim:** Changing WOTSPubKey invalidates both signatures.

**Proof (executed 2026-12-06):**

    Canonical hash (original):  876b8eeb...688730bf
    Canonical hash (tampered):  bc925260...098414e4f3  -> DIFFERENT

    Merkle root (original):     c8bcd061...5b624e0edf
    Merkle root (tampered):     cec5a256...05208c1162  -> DIFFERENT

**Proves:** WOTSPubKey is in signed payload and Merkle leaves.
**Does NOT prove:** WOTS+ primitive implementation correctness.

### 2.2 C-2: License Type Signing

**Claim:** Changing license_type invalidates both signatures.
**Evidence:** LicenseType in licenseSigningPayload (field 5) and Merkle leaf license_type=...

### 2.3 C-3: Atomic OTS State Management

**Code proof** (cmd/switch/admin.go, lines 273-287):

    db.AutoMigrate(&chain.OTSState{})
    var otsState chain.OTSState
    txErr := db.Transaction(func(tx *gorm.DB) error {
        tx.FirstOrCreate(&otsState, chain.OTSState{ID: 1})
        currentIndex = otsState.NextIndex
        otsState.NextIndex++
        return tx.Save(&otsState).Error
    })

**Proves:** GORM transaction pattern is correct.
**Does NOT prove:** crash-safety without kill -9 test (Tier 3).

### 2.4 Dual Signature Mathematical Logic

**Claim:** Forging requires breaking BOTH signatures.

**Proof:**

    msg = canonical(license, WOTSPubKey, LicenseType, ...)
    sig_ecdsa = ECDSA(SHA256(msg))
    sig_wots = WOTS(SHA256(msg))

    Change any field -> msg changes -> both signatures invalid
    Attacker must break ECDSA (2^256) + WOTS+ (2^128 quantum)
    Simultaneous breakage is infeasible

### 2.5 Merkle Tree Formula

**Claim:** Binary Merkle uses BinaryRootNoPrefix.

**Code** (internal/merkle/merkle.go):

    leaf   = SHA256(data)
    parent = SHA256(left || right)
    odd    = SHA256(last || last)

**Used in:** Blocks (internal/chain/append.go) and Licenses (cmd/switch/license_sign.go).

**CLARIFICATION NEEDED:** README mentions both RFC 6962 (with prefix) and BinaryRootNoPrefix. Only NoPrefix is used in v1.5.

---

## Section 3: TIER 3 — NEEDS INDEPENDENT VERIFICATION

Stated HONESTLY as not yet fully verified.

| Item | Status | Needed |
|:---|:---|:---|
| 10 critical CVEs | In progress | Go 1.25+ upgrade + Dependabot rescan |
| 100K failure (54.2%) | Documented | Production retest with batch |
| OTS crash-safety | Code claim | kill -9 during signing |
| Full PBFT | Weighted policy | Document stages OR rename |
| WOTS+ implementation | RFC 8391 primitive | Independent code audit |
| Physical Air-Gap | USB only | Verify signing server network isolation |
| FIPS 205 compliance | NOT APPLICABLE | Remove claim (WOTS+ not equal SLH-DSA) |
| Zero-Knowledge | Terminology | Rename to "Offline Key Custody" |
| Merkle as Confidentiality | Misconception | Merkle proves integrity, NOT encryption |
| Timestamp consistency | JSON bug | Fix 2026-12-04T20:27:37Z vs 1796402190 |

---

## Section 4: International Standards (CORRECTED)

| Standard | Use | Status |
|:---|:---|:---|
| SEC 2 v2 (secp256k1) | ECDSA curve | Compliant |
| RFC 6979 (det. ECDSA) | nonce | Compliant |
| BIP-62 (Low-S) | malleability | Compliant |
| FIPS 180-4 (SHA-256) | hash | Compliant |
| RFC 8391 (WOTS+) | PQ OTS | Primitive |
| FIPS 205 (SLH-DSA) | NOT USED | Claim removed |
| ISO 8583 | financial tx | Message format only |
| ISO 20022 | messaging | Message format only |
| Basel III | op risk | Design level |
| GDPR | data | Needs DPIA |

**Corrections:**

- WOTS+ not equal FIPS 205 (FIPS 205 is SLH-DSA/SPHINCS+, which uses WOTS+ internally)
- USB + RAM not equal Zero-Knowledge (correct: "Offline Key Custody")
- Merkle not equal Encryption (Merkle proves integrity)

---

## Section 5: Pre-Bank Checklist

### BLOCKING

- [ ] Fix 10 critical CVEs (Go 1.25+)
- [ ] Remove FIPS 205 claim
- [ ] Replace "Zero-Knowledge" with "Offline Key Custody"
- [ ] Clarify "Merkle not equal Confidentiality"
- [ ] Answer 100K failure rate honestly

### HIGH

- [ ] Clarify Merkle formula per code path
- [ ] Document PBFT stages OR rename
- [ ] Fix timestamp in block hash JSON
- [ ] Document benchmark conditions

### MEDIUM

- [ ] Crash-safety test (kill -9)
- [ ] OTS concurrency test
- [ ] Merkle test vectors
- [ ] Physical Air-Gap documentation

---

## Section 6: What We Have Today

**Tier 1 (Verified):** Chain INTACT, WOTS+ 4288 hex, ECDSA 128 hex, USB works, 727 TPS batch
**Tier 2 (Proven):** C-1 binding, C-2 binding, C-3 code, dual-sig logic
**Tier 3 (Pending):** 10 CVEs, 100K failure, crash-safety, PBFT, WOTS+ audit

---

## Conclusion

Three evidence layers, honestly separated:

1. **Tier 1:** Bank can verify by running commands
2. **Tier 2:** Backed by math/code
3. **Tier 3:** "Not yet verified" — stated honestly

**Recommendation:** Finalize Tier 3 before signing contract. Until then, present this with Tier 3 marked "in progress" — this builds trust.

---

**HORIZON CORE — A Protocol, Not a Product.**
*Evidence Report | v1.5-pq-secure2 | 2026-12-06*

## Security Audit Hardening (2026-12-10)
Following an independent code audit, the system underwent a major security hardening merge (Commit: 2e1f5f9).
- **Unified Hash Formula:** The HZBLK1 hash formula is now identical across Switch, Node 9002, and Guardian.
- **Bypass Path Blocked:** The `cmd/block-produce` path is disabled. Blocks can *only* be produced through the 7-node consensus.
- **Network Isolation:** Nodes are now bound to Loopback (127.0.0.1).
- **Cryptographic Integrity:** Core WOTS+ and ECDSA math tests remain 100% PASS.
- **Known Limitation:** Cryptographic signatures for individual node votes are planned for v2.0. The current consensus counts valid votes but does not yet sign them per node.


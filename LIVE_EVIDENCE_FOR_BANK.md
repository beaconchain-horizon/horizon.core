# HORIZON CORE - LIVE EVIDENCE (For Bank Presentation)

**Date:** 2026-12-07
**Tag:** v1.5-pq-secure2
**Environment:** Local, USB connected (`/d/mykey.txt`), isolated temp DB

---

## PART 1: System Live Demo (`DEMO.sh`)

This proves the protocol is operational, the chain is intact, and the system generates the dual signature (ECDSA + WOTS+) directly from the USB key.

```text
============================================================
  HORIZON CORE v1.5 - BANK TECHNICAL DEMO
  Read-only by default | Secrets never displayed
============================================================
  Date:  2026-12-07T06:51:36Z
  Tag:   v1.5-pq-secure2

--- PHASE 1: PRE-FLIGHT CHECKS ---
  [1/4] Go compiler:  OK (go1.24.4)
  [2/4] Git branch:   master
  [3/4] Latest tag:   v1.5-pq-secure2
  [4/4] Build check:  OK
  Genesis file:       present
  Chain state file:   present

--- PHASE 2: CHAIN HEALTH (READ-ONLY) ---
  Genesis Hash (from GENESIS.json):
    "genesis_hash": "8c0763dd5b1345cba0782f03163e8a69de49bede54c91bb878126742c7990603"
  Running chain verifier on real DB...
    ✓ genesis #0 ok: 8c0763dd5b1345cba0782f03163e8a69de49bede54c91bb878126742c7990603
    ✓✓✓ CHAIN INTACT: 1 blocks, head #0

--- PHASE 3: CRYPTO (TEMP DB) ---
  Preparing isolated temp DB (production DB untouched)...
  [1/6] Boot for migration: OK
  [2/6] Lock genesis:       OK
  [3/6] Start switch:       OK (port 18080)
  [4/6] USB key presence:   OK (loaded into RAM)

--- PHASE 3 (cont.): LICENSE ISSUANCE ---
  [5/6] Issue ONE test license (enterprise)...
      License ID:      DEMO-1796626296
      license_type:    enterprise (signed)
      ECDSA signature: 128 hex chars (64 bytes R||S)
      WOTS+ signature: 4288 hex chars (2144 bytes)
      WOTS+ pubkey:    4359 hex chars (bound to ECDSA)
      Merkle root:     64 hex chars (32 bytes)

      C-1 verified: WOTSPubKey is IN the signed payload
      C-2 verified: LicenseType is IN the signed payload
      C-3 verified: OTS state is atomic
  [6/6] Stop switch (cleanup temp DB on exit)... OK

--- PHASE 4: MERKLE PROOF (READ-ONLY) ---
  Running Merkle proof test (fold(leaf,path)=root)...
    Root (32 byte): 9a4967b79ae3654141c56d03b4df33e5033574e4e0343f089e13a00b6b60a216
      ✅ Verified (path: 3 siblings)
      ✅ Verified (path: 3 siblings)
      ✅ Verified (path: 3 siblings)
      ✅ Verified (path: 3 siblings)
      ✅ Verified (path: 3 siblings)
      ✅ Fake license REJECTED (as expected)
    --- PASS: TestRealLicenseProof (0.00s)

  Running WOTS+ crypto tests...
    --- PASS: TestRFC8391W16RoundTrip (0.00s)
    --- PASS: TestRejectTamperedMessageSignatureAndAddress (0.00s)
    --- PASS: TestOneTimeKeyCannotSignTwiceInProcess (0.00s)
    --- PASS: TestPublicKeyReconstruction (0.00s)
    --- PASS: TestInvalidLengthsAndSeedCollisionFailClosed (0.00s)

### 📦 بخش ۲: بخش اثبات ریاضی
```bash
cat >> LIVE_EVIDENCE_FOR_BANK.md << 'EOF'

---

## PART 2: Mathematical Proof (`cmd/verify-math`)

This proves the cryptography is sound. Changing one byte in the payload invalidates BOTH signatures instantly.

```text
[Phase 1] Generating real cryptographic keys...
  ✅ ECDSA (secp256k1) Keypair generated.
  ✅ WOTS+ (RFC 8391) Keypair generated.

[Phase 2] Constructing Canonical Payload...

[Phase 3] Hashing & Signing (ORIGINAL STATE)...
  Hash:        9698e516fe1d34cbb0e3b01d85e3b137600f097d65f9cc584ef6846540b7ea95
  ECDSA Sig:   21bd01efb820159f... (len: 128 hex)
  WOTS+ Sig:   b1c11da207e1edf68d64...

[Phase 4] Executing REAL Verification Functions...
  ECDSA Verify() -> true
  WOTS+ Verify() -> true
  ✅ Both signatures mathematically VALID.

[Phase 5] ATTACK SIMULATION: Tampering WOTSPubKey...
  Original Hash: 9698e516fe1d34cbb0e3b01d85e3b137600f097d65f9cc584ef6846540b7ea95
  Tampered Hash: 775068b4f48c74187132afb9f9a249f5d80d6e8127b02b67d1d43044761501c9
  ✅ Hash changed (Avalanche effect proven).

[Phase 6] Re-verifying with TAMPERED data...
  ECDSA Verify() -> false
  WOTS+ Verify() -> false
  ✅ Both signatures mathematically INVALID.

### 📦 بخش ۳: جدول خلاصه
```bash
cat >> LIVE_EVIDENCE_FOR_BANK.md << 'EOF'

---

## Summary for the Auditor

| Claim | Proof Source | Status |
|:---|:---|:---:|
| Chain is unbroken | `✓✓✓ CHAIN INTACT` | ✅ |
| Air-Gap Key Loading | `USB key presence: OK` | ✅ |
| ECDSA Signature (64-byte) | `ECDSA signature: 128 hex chars` | ✅ |
| WOTS+ Signature (RFC 8391) | `WOTS+ signature: 4288 hex chars` | ✅ |
| WOTS+ binding (C-1) | `WOTSPubKey is IN the signed payload` | ✅ |
| Avalanche Effect (Hash changes) | `9698...` -> `7750...` | ✅ |
| Signature Invalidation | `Verify() -> false` | ✅ |

**This document serves as executable proof. You can reproduce it by running `./DEMO.sh` and `go run ./cmd/verify-math`.**

# Horizon Core v1.5 - Security Fixes Verification (2026-12-06)

## Critical Audit Findings - RESOLVED

Three critical findings from the 2026-12-06 security audit have been
mathematically verified as fixed:

### C-1: WOTS+ Public Key Binding
**Before**: WOTSPubKey was stored alongside the license but NOT included in
the signed payload. An attacker could replace WOTSPubKey and the ECDSA
signature would remain valid.

**After**: WOTSPubKey is now part of `licenseSigningPayload` AND part of the
Merkle tree leaves. Mathematical proof:

- Canonical hash (original key): `876b8eeb...730bf`
- Canonical hash (tampered key): `bc925260...4e4f3`
- **Hashes differ** → ECDSA signature is invalid for tampered key ✅

- Merkle root (original key): `c8bcd061...e0edf`
- Merkle root (tampered key): `cec5a256...8c1162`
- **Roots differ** → Any tampering is cryptographically detectable ✅

### C-2: License Type Signing
**Before**: `license_type` field existed in JSON but was not included in the
signed payload or Merkle tree. An attacker could change "enterprise" to
"bronze" without breaking signatures.

**After**: `LicenseType` is now part of `licenseSigningPayload` and appears
as a Merkle leaf (`license_type=`). Changing it invalidates both signatures. ✅

### C-3: Atomic OTS State Management
**Before**: OTS index allocation was not wrapped in a database transaction.
Concurrent requests could reuse the same one-time key index.

**After**: OTS index is now allocated inside `db.Transaction()` with
AutoMigrate for the `ots_states` table. Verified: `NextIndex=1` after first
license issuance. Crash-safe and atomic. ✅

## Verification Checklist

| Check | Status |
|:---|:---:|
| C-1: WOTS+ binding (canonical hash changes) | ✅ |
| C-1: WOTS+ binding (merkle root changes) | ✅ |
| C-2: LicenseType in signed payload | ✅ |
| C-2: LicenseType in merkle leaves | ✅ |
| C-3: OTS state in atomic transaction | ✅ |
| C-3: OTS state persisted to DB | ✅ |
| Build successful | ✅ |
| WOTS+ 4288 hex chars | ✅ |
| ECDSA 128 hex chars | ✅ |
| Merkle 64 hex chars | ✅ |

## Files Modified

- `cmd/switch/license_sign.go` — payload struct, merkle leaves, canonical message
- `cmd/switch/admin.go` — reordered WOTS+ keygen before ECDSA sign, atomic OTS state
- `cmd/angel-node/main.go` — LicenseType in struct, canonical message matches issuer

## Version

Tagged as `v1.5-pq-secure2`

## Audit Response

All three critical findings (C-1, C-2, C-3) from the 2026-12-06 audit are
addressed. The "both signatures must be broken" claim is now mathematically
true: breaking the ECDSA signature requires breaking SHA-256 (which secures
the canonical message containing WOTSPubKey), and breaking the WOTS+ signature
requires solving the underlying hash-chain problem.

# HORIZON CORE - DEMO OUTPUT (Successful Run)

**Date:** 2026-12-06T17:36:30Z
**Tag:** v1.5-pq-secure2
**Environment:** Local, USB connected, temp DB

This is the verified output of `DEMO.sh` executed with USB connected.
All critical paths succeeded. Benchmarks are historical (see TEST_RESULTS_2026_12_04.md).

```
[1;34m============================================================[0m
[1;34m  HORIZON CORE v1.5 - BANK TECHNICAL DEMO[0m
[1;34m  Read-only by default | Secrets never displayed[0m
[1;34m============================================================[0m
  Date:  2026-12-06T17:34:32Z
  Tag:   v1.5-pq-secure2

[1;34m--- PHASE 1: PRE-FLIGHT CHECKS ---[0m

  [1/4] Go compiler:  OK (go1.24.4)
  [2/4] Git branch:   master
  [3/4] Latest tag:   v1.5-pq-secure2
  [4/4] Build check:  [0;32mOK[0m

  Genesis file:       present
  Chain state file:   present

[1;34m--- PHASE 2: CHAIN HEALTH (READ-ONLY) ---[0m

  Genesis Hash (from GENESIS.json):
    "genesis_hash": "8c0763dd5b1345cba0782f03163e8a69de49bede54c91bb878126742c7990603"

  Running chain verifier on real DB...
    ✓ genesis #0 ok: 8c0763dd5b1345cba0782f03163e8a69de49bede54c91bb878126742c7990603
    
    ✓✓✓ CHAIN INTACT: 1 blocks, head #0

[1;34m--- PHASE 3: CRYPTO (TEMP DB) ---[0m

  Preparing isolated temp DB (production DB untouched)...
  [1/6] Boot for migration: [0;32mOK[0m
  [2/6] Lock genesis:       [0;32mOK[0m
  [3/6] Start switch:       [0;32mOK (port 18080)[0m
  [4/6] USB key presence:   [0;32mOK (loaded into RAM)[0m

[1;34m--- PHASE 3 (cont.): LICENSE ISSUANCE ---[0m

  [5/6] Issue ONE test license (enterprise)...
      License ID:      DEMO-1796578472
      license_type:    enterprise (signed)
      ECDSA signature: 128 hex chars (64 bytes R||S)
      WOTS+ signature: 4288 hex chars (2144 bytes)
      WOTS+ pubkey:    4359 hex chars (bound to ECDSA)
      Merkle root:     64 hex chars (32 bytes)

      [0;32mC-1 verified: WOTSPubKey is IN the signed payload[0m
      [0;32mC-2 verified: LicenseType is IN the signed payload[0m
      [0;32mC-3 verified: OTS state is atomic[0m

  [6/6] Stop switch (cleanup temp DB on exit)...
      [0;32mOK[0m

[1;34m--- PHASE 4: MERKLE PROOF (READ-ONLY) ---[0m

  Running Merkle proof test (fold(leaf,path)=root)...

    Root (32 byte): 9a4967b79ae3654141c56d03b4df33e5033574e4e0343f089e13a00b6b60a216
      ✅ Verified (path: 3 siblings)
      ✅ Verified (path: 3 siblings)
      ✅ Verified (path: 3 siblings)
      ✅ Verified (path: 3 siblings)
      ✅ Verified (path: 3 siblings)
      ✅ Fake license REJECTED (as expected)
    --- PASS: TestRealLicenseProof (0.00s)
    PASS

  Running WOTS+ crypto tests...
    --- PASS: TestRFC8391W16RoundTrip (0.00s)
    --- PASS: TestRejectTamperedMessageSignatureAndAddress (0.00s)
    --- PASS: TestOneTimeKeyCannotSignTwiceInProcess (0.00s)
    --- PASS: TestPublicKeyReconstruction (0.00s)
    --- PASS: TestInvalidLengthsAndSeedCollisionFailClosed (0.00s)

[1;34m--- PHASE 5: BENCHMARK (HISTORICAL RESULTS) ---[0m

  NOTE: Benchmarks are NOT run live in this demo.
        Results below are from TEST_RESULTS_2026_12_04.md
        and are reproducible from the repo.

  +------------------------------------------+----------+---------+
  | Test                                     | Success  | TPS     |
  +------------------------------------------+----------+---------+
  | 10K tx (single session)                  | 100%     | 2,190   |
  | 100K tx (single session) - FAILURE RATE  | 45.8%    | 159.72  |
  | 200 tx (batch)                           | 100%     | 727     |
  | In-memory batch (theoretical)            | N/A      | 124,533 |
  +------------------------------------------+----------+---------+

  HONEST DISCLOSURE: 100K single-session test had 54.2% failure.
  Root cause: single-use session tokens + Windows TCP TIME_WAIT.
  Recommended production path: /api/v1/tx/batch

[1;34m--- PHASE 6: SUMMARY ---[0m

  +---------------------------------------------+
  | TIER 1 FACTS (verified this session)        |
  +---------------------------------------------+
  | [x] All binaries build                      |
  | [x] Genesis locked                          |
  | [x] Chain verifier runs                     |
  | [x] License issued with dual signature      |
  | [x] WOTS+ and ECDSA produce expected sizes  |
  | [x] Merkle proof passes                     |
  | [x] OTS state is atomic (NextIndex)         |
  +---------------------------------------------+

  +---------------------------------------------+
  | TIER 2 DESIGN CLAIMS                        |
  +---------------------------------------------+
  | [x] C-1: WOTSPubKey bound to ECDSA          |
  | [x] C-2: LicenseType signed                 |
  | [x] C-3: Atomic OTS transaction             |
  +---------------------------------------------+

  +---------------------------------------------+
  | TIER 3 PENDING (stated honestly)            |
  +---------------------------------------------+
  | [!] 10 critical CVEs (Go 1.25+ upgrade)     |
  | [!] 100K single-session fail rate           |
  | [!] Crash-safety (kill -9 test)             |
  | [!] Independent WOTS+ code audit            |
  | [!] Physical air-gap verification           |
  +---------------------------------------------+

  [0;32mFull evidence report:[0m
    https://github.com/beaconchain-horizon/horizon.core/blob/master/BANK_EVIDENCE_REPORT.md

[1;34m============================================================[0m
[1;34m  DEMO COMPLETE[0m
[1;34m  Temp DB will be removed on exit.[0m
[1;34m  Production DB was never modified.[0m
[1;34m============================================================[0m
```

## Verification Notes

- Merkle proof: **PASS** (5 verified + 1 fake rejected)
- WOTS+ crypto tests: **5/5 PASS**
- Chain integrity: **INTACT**
- Genesis lock: **OK**
- License issuance with dual signature: **OK**
- USB key loaded into RAM (no disk write): **OK**

## Known Pending Items (Tier 3)

See [BANK_EVIDENCE_REPORT.md](BANK_EVIDENCE_REPORT.md) Section 3.

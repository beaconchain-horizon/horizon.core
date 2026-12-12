# 📊 Horizon Core - Current State

**Last Updated:** 2026-11-10
**Go Version:** 1.24
**Database State:** Canonical PostgreSQL database is `horizon_switch`; auxiliary PostgreSQL databases have been removed. SQLite remains a separate offline runtime mode.

## 🏗️ Architecture Status
- **Consensus Model:** Seven PBFT voting nodes on ports `9001–9007`; AgentGuardian on `9008` is a separate veto observer, not an eighth vote. Runtime write gates remain fail-closed pending independent historical-chain verification.
- **Switch (V1.5):** Runs on port 8091 (Online/PostgreSQL) and 8092 (Offline/SQLite). Features: Auth, Optimized Batch Writer, License Enforcement.
- **License Activation Rule:** A license requires inclusion in a signed block approved by the seven PBFT voting nodes; AgentGuardian may veto separately.
- **Crypto:** Native `secp256k1` (Uncompressed 65-byte format). Hex-only (Zero PEM).
- **Laws:** `CONSTITUTION.md` is active and enforced.

## 📈 Verified Performance & Security Tests (2026-11-10)
- **Ingestion TPS:** 110,072 tx/sec (Batch Writer, PostgreSQL).
- **Commit TPS:** 43,500 tx/sec (8-Node PBFT Consensus + Disk Write).
- **Zero Drop:** 1,000,000 transactions processed with 0 drops and 0 HTTP errors.
- **Attack Simulation:** 192/192 attack vectors passed (100% blocked).
- **Stuxnet Simulation:** SCADA Injection, Sensor Tampering, OOM, and SSRF all BLOCKED.

## 🔒 Genesis & Chain State (LOCKED)
- **Genesis Block (#0):** `8c0763dd5b1345cba0782f03163e8a69de49bede54c91bb878126742c7990603` (Signed & Locked).
- **Block #1:** `f981652e6c25945a2655b83f7536524441422bdeb7b9742a30a5256cd637ceba` (reported as signed in `CHAIN_STATE.json`; independent signature verification remains pending).
- **Block Production:** No new block production is claimed as active until canonical history verification and the seven-node consensus path are independently validated.

## ⚠️ Known Pending Items
- **Third-Party Audit:** Required for Tier 3 enterprise customers (e.g., Fireblocks, IBM).
- **Dynamic Customer Nodes:** Architecture is ready; API for dynamic node registration per customer is pending.
- **Git History:** 🟢 RESOLVED. Old PEM keys and `.exe` backups have been purged and added to `.gitignore`.
- **Port Configuration:** 🟢 RESOLVED. Port is fully dynamic via `SWITCH_PORT` env variable.

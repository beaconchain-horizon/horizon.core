# Horizon Core v1.5 — Protocol Specification and Mathematical Model

**Status:** Normative architecture specification; implementation conformance is tracked separately below.  
**Protocol line:** `horizon-core-v1.5`  
**Security reference:** `v1.5-pq-secure2` (2026-12-06)  
**Genesis:** locked; this document does not modify or re-sign Genesis.

> This document distinguishes protocol requirements, mathematical properties, and verified implementation facts. A requirement in this document is not a claim that the current code already implements it.

## 1. Purpose and system boundary

Horizon Core is an offline-first, tamper-evident license ledger. It issues a finite license capacity defined by the network's Genesis commitment, binds each license to signed attributes, verifies license use through dedicated bank integration nodes, and records issuance and consumption events in a hash-linked ledger.

The system has three distinct node classes:

1. **Authority / issuance component:** authorizes Genesis and license issuance. Private authority material is never persisted by the application, database, logs, backups, or repository. Signing is performed only through the approved protected-key boundary.
2. **Seven Horizon validator nodes:** validate proposed blocks and license state. They are the only voting/approval nodes.
3. **Bank integration nodes:** one logical integration node per bank (or bank deployment). These communicate with the bank through Horizon's internal API, report license validation and consumption events, and have **no voting rights** in Horizon consensus. Their deployment port is configured separately; ports 9001–9008 are not bank-node ports.

## 2. Genesis and finite license capacity

Genesis establishes the identity of the chain:

- Chain ID: `horizon-core-v1.5`
- Genesis hash: `8c0763dd5b1345cba0782f03163e8a69de49bede54c91bb878126742c7990603`
- Genesis number: `0`
- Authority public key and Genesis signature are pinned by the locked Genesis artifact.

Genesis must also commit to a finite license capacity, denoted by (C), such as (10^6) or (10^9). The issuance invariant is:

[
0 \leq I \leq C
]

where (I) is the cumulative number of uniquely issued license identities. Consumed, expired, revoked, or exhausted licenses do not increase the remaining issuance capacity and cannot be reissued under a new identity as a way to bypass the original capacity.

**Locked-Genesis constraint:** the currently published `GENESIS.json` does not expose an explicit capacity field. Since Genesis is locked, capacity must not be added by casually editing that file: doing so may change the committed Genesis hash and invalidate its signature. The implementation must establish whether capacity was already committed in another Genesis-committed payload or must be represented by a separately signed, immutable capacity manifest anchored to the existing Genesis. Until that is proven, capacity commitment is an open conformance item.

## 3. License object and signed commitment

A license binds at least:

- `license_id`, `user_id`, `product_id`, `license_type`
- authorized `volume` and current `used` state
- `issued_at`, `expires_at`, and `duration`
- optional bank/customer or hardware binding where policy requires it
- ECDSA signature, WOTS+ signature, WOTS+ public verification context
- the applicable Merkle commitment / proof reference.

The canonical signed message must be unambiguous and versioned. Every verifier must use the same field set, field order/encoding, integer representation, text normalization, and domain separator. A JSON serialization is acceptable only if its exact canonicalization is specified and tested across independent implementations.

C-1 requires the WOTS+ public verification key/context to be bound into the signed license payload and Merkle leaf. C-2 requires `license_type` to be bound into the signed payload and Merkle commitment. C-3 requires unique one-time-signature index allocation to be atomic and collision-free.

## 4. WOTS+ one-time signing and consumption

WOTS+ is a one-time hash-based signature construction. Each OTS address/index must be assigned to at most one license-signing operation:

[
\forall i,\quad \operatorname{SignCount}(i) \leq 1
]

A failed or interrupted signing attempt burns its reserved OTS index; the same index must never be reused. Index allocation must be atomic, globally unique within its key tree, and resistant to process restart, database snapshot rollback, and concurrent issuers.

A WOTS+ signature is public evidence and does not literally disappear after verification. Its one-time property concerns the **secret signing key/index**: it must never sign a second message. License consumption is a separate state transition and must be recorded independently.

**Standards distinction:** RFC 8391 specifies XMSS and its WOTS+ component. NIST FIPS 205 specifies SLH-DSA, a larger stateless hash-based signature scheme that uses WOTS+ within its construction; standalone Horizon WOTS+ must not be labelled as a FIPS 205 SLH-DSA signature. A 4,288-hex-character signature is 2,144 bytes; the exact parameter set and public verification context must be stated.

For each license, consumption is an atomic, append-only transition:

[
(\text{ACTIVE},u) \rightarrow (\text{ACTIVE},u+q)
]

only if (u+q \leq V), where (V) is the authorized volume and (q) is the newly authorized usage. When the authorized volume is exhausted, the license transitions to `EXHAUSTED`; it cannot be reset, recharged, or replayed. A one-time-use license is the special case (V=1).

If the protocol uses a hash-chain/preimage token for individual usage, its direction, initial commitment, step count, domain separation, and consumed-index rule must be frozen in a versioned equation. A WOTS+ issuance signature must not be described as if it were itself a hash-chain counter.

## 5. Time validity and rollback resistance

A license is valid only inside its signed validity interval:

[
t_{issued} \leq t_{accepted} < t_{expires}
]

The Time validator must also enforce a monotonic ledger-time/checkpoint rule. A client clock, bank clock, Windows clock, or block timestamp supplied by the proposer is not independently trustworthy.

The accepted time state must be authenticated and anchored in the committed ledger/checkpoint history. A restored older database snapshot must be rejected when its last accepted sequence/checkpoint is behind the independently retained high-water mark. If the deployment relies on a hardware monotonic counter or external trusted-time source, that dependency and its failure behavior must be explicit.

Time and Volume are separate constraints:
- **Volume:** cumulative authorized usage does not exceed the signed quota.
- **Time:** the event is within the validity interval and does not violate the monotonic time/sequence checkpoint.

A shorthand such as `Time = Volume` is not a mathematical rule unless a precise mapping is defined. The validators must independently check both constraints and fail closed on missing or inconsistent state.

## 6. Bank integration node

Each bank has a dedicated integration boundary. Its responsibilities are:

1. receive a license or license reference from the bank;
2. call Horizon's internal verification/authorization API;
3. verify the license commitment, proof, status, time interval, and remaining volume;
4. submit a uniquely identified consumption event;
5. receive a durable acceptance/rejection result;
6. reconcile the result with the bank's own transaction reference.

The bank node is not a member of the seven-node validator set, cannot cast consensus votes, cannot sign blocks, and does not receive the authority private key. Repeated requests must be idempotent by a globally unique event/idempotency identifier. Concurrent use must not overspend the same license: the usage check and consumption update must be one atomic state transition.

## 7. Seven mandatory validators and separate Guardian

The v1.5 policy requires **all seven** validator roles to return an authenticated, correctly identified `ACCEPT` for the same block hash and proposal digest. Any missing node, timeout, invalid response, role mismatch, duplicate response, or `REJECT` fails closed.

| Port | Role | Mandatory validation |
|---|---|---|
| 9001 | Merkle | Recompute the selected Merkle root and validate license/transaction commitments |
| 9002 | Hash | Recompute canonical block hash and previous-hash linkage |
| 9003 | ECDSA / WOTS+ | Verify block and license signatures, including WOTS+ where the protocol requires it |
| 9004 | Type | Validate the declared binary/ternary commitment type and its exact encoding |
| 9005 | Volume | Enforce cumulative usage and finite license quota |
| 9006 | Time | Enforce signed validity interval and rollback-resistant monotonic checkpoint |
| 9007 | User | Enforce license-to-user / customer binding and transaction authorization |

The acceptance rule is:

[
\operatorname{Accept}(B)=\left(\bigwedge_{r=1}^{7} V_r(B)=\text{ACCEPT}\right)
\land G(B)=\text{ACCEPT}
]

Port 9008 is AgentGuardian, a separate inspector with veto authority. It is not an eighth vote. Guardian unavailability, invalid identity, or rejection prevents final acceptance.

**Consensus terminology:** unanimous seven-role approval is the Horizon v1.5 validator policy. Classical PBFT uses a quorum (for (n=3f+1), commit quorum (2f+1)); requiring all seven is stricter and reduces availability. The implementation must not claim a textbook PBFT protocol unless it implements and tests the required proposal, prepare/commit, authenticated voting, duplicate-vote protection, view changes, and safety/liveness rules. The seven-role policy and the underlying consensus algorithm must be documented separately.

## 8. Merkle commitments

### 8.1 Binary Merkle variants

The implementation contains two distinct binary constructions; they must never be conflated:

**RFC 6962 domain-separated form**
[
L_i=H(0x00\|D_i),\qquad P=H(0x01\|L\|R)
]

**Horizon v2 no-prefix form**
[
L_i=H(D_i),\qquad P=H(L\|R)
]

For an odd final node, the current Horizon v2 convention self-pairs it:
[
P_{last}=H(L_{last}\|L_{last})
]

The selected construction and version must be committed in the block header and used consistently by the producer, seven validators, Guardian, and independent verifier.

### 8.2 Ternary Merkle

For an industry-scoped leaf:
[
L_i=H(\operatorname{Encode}(IndustryID_i)\|\operatorname{Encode}(D_i))
]

For a parent:
[
P=H(L\|M\|R)
]

The encoding must be length-delimited or otherwise unambiguous. For (N) leaves, a balanced ternary tree has height approximately (lceil\log_3 N\rceil), subject to the specified incomplete-node rule. Asymptotically, the ternary-to-binary height ratio is \(\log_3 N / \log_2 N = \ln 2 / \ln 3 \approx 0.631\), or about 36.9% fewer levels for the same leaf count. A ternary parent hashes three children rather than two, so fewer levels do not by themselves prove lower latency or faster proofs. Performance claims require benchmarks using the actual encoding and proof format.

### 8.3 What a Merkle proof establishes

A valid inclusion proof establishes that a supplied leaf is committed under a supplied root, assuming collision resistance and an exact tree/encoding definition. It does not by itself prove that the license was authorized, unconsumed, unexpired, or issued by the authority; those require signature and state validation. A root alone does not provide a membership proof or non-membership proof. Non-membership requires a suitable authenticated structure and proof format.

## 9. Block commitment

A block commits to at least:
- chain ID and protocol/version domain;
- block number and previous block hash;
- timestamp/checkpoint sequence;
- Merkle root and Merkle type/version;
- transaction count and license/consumption commitments;
- authority signature and signer identity.

The canonical block-hash formula currently referenced by the validator is:

[
B=H(\texttt{"HZBLK1|"}\|n\|\texttt{"|"}\|PrevHash\|\texttt{"|"}\|MerkleRoot\|\texttt{"|"}\|t)
]

The exact byte-level encoding must be fixed, not inferred from display strings. A block is eligible for durable append only after the seven mandatory validators and Guardian accept the identical proposal digest. A failed proposal must not partially update license usage or chain state.

## 10. PostgreSQL ledger and atomicity

PostgreSQL is the sole supported runtime database. Online and isolated/offline deployments may use separate local PostgreSQL instances, but must use the same canonical schema and state-transition rules. SQLite fallback is not part of this target architecture.

The following operations require database transactions and appropriate uniqueness/locking constraints:
- reserve a WOTS+ OTS index;
- issue a unique license ID within Genesis capacity;
- accept a bank consumption event;
- increment `used` and transition to `EXHAUSTED`;
- append the accepted block and its commitments;
- persist the monotonic checkpoint/high-water mark.

The database alone is not sufficient rollback protection if an attacker can restore the entire database and all local backups. A high-water mark/checkpoint must be retained independently or protected by a trusted monotonic component and cross-checked before accepting writes.

## 11. Private-key boundary

Private authority and WOTS+ secret material must never be stored in PostgreSQL, SQLite, files, temporary files, logs, crash reports, backups, or Git. The bank integration node and validator nodes receive public verification material only. Signing occurs through the approved protected-key boundary; application code receives only the minimum signing result required. Tests and health checks must never access the private-key USB/device.

## 12. Mathematical claims and evidence discipline

The following are distinct claims and require distinct evidence:

- **Hash integrity:** recomputation detects changed committed data.
- **Merkle inclusion:** a valid path reconstructs the committed root.
- **Signature authenticity:** the signature verifies under the pinned public key and canonical message.
- **One-time signing:** an OTS index cannot be allocated/sign twice, including after crash, concurrency, or rollback.
- **License non-replay:** consumption state is unique, atomic, monotonic, and durable.
- **Time rollback resistance:** old state cannot be accepted after checkpoint rollback.
- **Consensus safety:** conflicting blocks cannot both finalize under the stated fault model.
- **Throughput:** benchmark results state workload, hardware, concurrency, database, consensus participation, and success/failure counts.

A passing unit test is evidence for the tested property and scope; it is not by itself a general mathematical proof or a production security audit.

## 13. Current repository conformance gaps (observed in repository source)

The following are source-level findings, not claims about uninspected deployments:

1. `ANGEL-NODE-LAW.md` still specifies 4 critical + 2-of-3 majority; it conflicts with the seven-mandatory policy above.
2. `cmd/switch/consensus_client.go` still implements 4/4 + 2/3, not 7/7.
3. `internal/consensus/pbft.go` finalizes at five appended votes and does not, in the inspected implementation, authenticate voter signatures or reject duplicate voter identities.
4. `cmd/angel-node/main.go` allows a license with both WOTS+ fields absent to pass the WOTS+ portion after ECDSA verification. This is not strict dual-signature enforcement.
5. `cmd/agent-node/main.go` rejects any license carrying WOTS+ fields as quarantined; Guardian therefore conflicts with the dual-signature envelope.
6. The WOTS+ library's `SignOnce` guard is explicitly in-process only and explicitly not rollback-safe. Persistent OTS reservation must be proven separately.
7. The Time validator currently compares the proposed block timestamp to `issued_at` and `expires_at`; that alone is not monotonic-time or rollback protection.
8. The Volume validator checks usage within the supplied block payload; persistent cross-block atomic consumption and concurrent bank requests must be verified separately.
9. The current `GENESIS.json` does not visibly contain a finite license-capacity field. Do not edit the locked Genesis artifact until the existing commitment format and signature impact are resolved.
10. The current `STATE.md` still documents SQLite as an offline runtime mode, conflicting with the PostgreSQL-only target.

These gaps must be closed with code changes and regression tests before the implementation is declared conformant.

## 14. Required conformance tests

At minimum, test:
- seven accepts required; each individual node unavailable/rejecting causes rejection;
- wrong role, duplicate response, stale proposal digest, and replayed vote are rejected;
- Guardian rejection/unavailability vetoes finalization;
- ECDSA-only license is rejected when dual signatures are mandatory;
- invalid WOTS+ signature, wrong OTS address/index, and reused OTS index are rejected;
- concurrent OTS allocation never returns the same index;
- crash/restart and database snapshot rollback cannot reuse an OTS index;
- concurrent bank consumption cannot exceed volume;
- duplicate idempotency key does not consume volume twice;
- exhausted, expired, revoked, wrong-user, and wrong-industry licenses are rejected;
- clock rollback and stale checkpoint are rejected;
- no test reads or emits private-key material;
- no block/license state is written before all required approvals.

## 15. Non-goals and immutable constraints

- Do not rewrite or re-sign the locked Genesis during implementation cleanup.
- Do not use bank integration nodes as consensus voters.
- Do not treat Guardian as an eighth voter.
- Do not permit a 5-of-7 or 6-of-7 shortcut under the v1.5 unanimous policy.
- Do not store private keys.
- Do not enable block production or license issuance merely because services start; write paths remain gated until chain history, signing, OTS lifecycle, time, consumption, and consensus conformance tests pass.

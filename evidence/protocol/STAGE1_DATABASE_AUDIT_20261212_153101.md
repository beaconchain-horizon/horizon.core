# Horizon Core v1.5 — Protocol Proof
## Stage 1: Database Structure Audit

- Result: PASS
- Database: data/horizon-switch.db
- Database access: SQLite read-only
- SQLite integrity_check: ok
- Go version: go1.24.4 windows/amd64
- Database write: NONE
- Genesis modification: NONE
- USB key access: NONE

### Discovered tables

- accounts
- blocks
- chain_blocks
- geneses
- merkle_roots
- ots_states
- transactions

### Important schema finding

The database contains two separate block tables.

`blocks`:
- number
- previous_hash
- merkle_root
- merkle_type
- timestamp
- tx_count
- block_hash
- authority_sig

`chain_blocks`:
- block_num
- prev_hash
- merkle_root
- timestamp
- block_hash

The two tables use different column names and schemas.
This is an architectural finding, not proof that either table
is authoritative or that their records are synchronized.

### Other observed tables

`transactions`:
- tx_id
- block_number
- tx_index
- tx_type
- payload
- signature
- public_key
- merkle_leaf
- merkle_proof
- timestamp
- created_at

`merkle_roots`:
- root_hash
- block_number
- tree_type
- signature
- timestamp

`geneses`:
- chain_id
- authority_pub_key
- timestamp
- signature

`ots_states`:
- next_index

`accounts`:
- bank_id
- balance
- updated_at

### Scope and limitations

This stage confirms SQLite integrity and records the database
schema. It does not prove:
- cryptographic validity of block hashes or signatures;
- Merkle proof correctness;
- consistency between blocks and chain_blocks;
- transaction-to-block linkage;
- Genesis signature validity;
- consensus correctness.

No database rows were modified.
No schema migration was performed.
No verifier was executed.

# Horizon Core v1.5 - Real Test Results (2026-12-04)

## Hardware
- Windows + Git Bash
- SQLite (dev mode) - production: PostgreSQL
- USB key: D:/mykey.txt

## License Generation
- **Count**: 90,002 licenses
- **Time**: 11.7 seconds
- **Rate**: 7,673 licenses/sec
- **Signature**: ECDSA (secp256k1) + WOTS+ (post-quantum)

## Merkle Tree
- **Leaves**: 90,000
- **Depth**: 17 levels
- **Root**: fcaee33490d65e68d05a458bb5f107b03c32d884c82b8acc05003459391b6207
- **Verification**: 17 hash operations (not 90,000)

## Chain
- **Genesis**: 8c0763dd5b1345cba0782f03163e8a69de49bede54c91bb878126742c7990603
- **Block #1**: adc9cbb0ee4f58ff873a13d1e97c8bc5931b48b0952d917c8935690576713273
- **Status**: INTACT (2 blocks, 90,000 txs)

## Throughput
- **Batch size**: 200
- **Processed**: 200 (100%)
- **Failed**: 0
- **Duration**: 275ms
- **Batch TPS**: 727 tx/sec
- **Per-tx latency**: 1.375 ms

## Consensus (7+1 PBFT)
- 7 specialty nodes + 1 inspector
- Independent validation per specialty
- Fail-Closed: each node has specific reason for REJECT
- Tested: 4-5/7 ACCEPT with proper block headers

## Post-Quantum
- WOTS+ (RFC 8391) enabled
- OTS State Manager prevents key reuse
- USB key loaded into RAM only
- Never persisted to disk

## Comparison
- Horizon Core: 727 TPS
- Bitcoin: 7 TPS
- Ethereum: 15-30 TPS
- Speedup vs Bitcoin: ~103x
- Speedup vs Ethereum: ~24-48x

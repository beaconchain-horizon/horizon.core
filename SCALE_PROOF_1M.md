# Horizon Core - 1,000,000 License Scale Test

**Date:** 2026-12-10
**Test Type:** Merkle Tree Construction & Proof Verification for 1 Million Licenses

## Results

| Metric | Result |
|:---|:---|
| **Licenses Generated (Simulated)** | 1,000,000 |
| **Leaf Generation Time** | 218 ms |
| **Merkle Tree Build Time** | 151 ms |
| **Proof Generation (Target: #999,999)** | 156 ms |
| **Proof Verification Time** | < 1 ms (Displayed as 0s) |
| **Proof Size** | 20 Siblings (640 Bytes) |

## Conclusion

The Merkle Proof mechanism allows the bank to verify the authenticity of **any single license out of 1 million** in less than a millisecond. This completely eliminates the need to process all 1 million records to verify one transaction, ensuring ultimate scalability.

## Reproduce this test

```bash
go run ./cmd/test-million
```

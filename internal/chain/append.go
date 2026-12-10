package chain

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"gorm.io/gorm"
)

// PendingTx is a transaction waiting to be included in a block.
type PendingTx struct {
	TxID      string
	TxType    string
	Payload   string
	Signature string
	PublicKey string
}

// AppendBlock creates a new block containing the given transactions,
// links it to the previous block, and persists everything in one
// database transaction. Returns the new block.
// AppendBlock is disabled: this legacy writer cannot attach the required
// Authority signature or enforce the canonical seven-validator + Guardian path.
func AppendBlock(_ *gorm.DB, _ []PendingTx) (*Block, error) {
	return nil, fmt.Errorf("direct internal/chain append is disabled; production blocks must use cmd/switch after validator quorum and AgentGuardian approval")
}

// binaryRoot computes a merkle root over the given leaves.
// Odd levels are self-paired.
func binaryRoot(leaves [][]byte) []byte {
	if len(leaves) == 0 {
		return make([]byte, 32)
	}
	level := make([][]byte, len(leaves))
	copy(level, leaves)

	for len(level) > 1 {
		var next [][]byte
		for i := 0; i < len(level); i += 2 {
			var pair []byte
			if i+1 < len(level) {
				pair = append(level[i], level[i+1]...)
			} else {
				pair = append(level[i], level[i]...)
			}
			h := sha256.Sum256(pair)
			next = append(next, h[:])
		}
		level = next
	}
	return level[0]
}

// buildProof returns sibling hashes from leaf to root.
func buildProof(leaves [][]byte, index int) []string {
	if len(leaves) == 1 {
		return []string{}
	}
	var proof []string
	level := make([][]byte, len(leaves))
	copy(level, leaves)
	idx := index

	for len(level) > 1 {
		var sibling []byte
		if idx%2 == 0 {
			if idx+1 < len(level) {
				sibling = level[idx+1]
			} else {
				sibling = level[idx]
			}
		} else {
			sibling = level[idx-1]
		}
		proof = append(proof, hex.EncodeToString(sibling))

		var next [][]byte
		for i := 0; i < len(level); i += 2 {
			var pair []byte
			if i+1 < len(level) {
				pair = append(level[i], level[i+1]...)
			} else {
				pair = append(level[i], level[i]...)
			}
			h := sha256.Sum256(pair)
			next = append(next, h[:])
		}
		level = next
		idx = idx / 2
	}
	return proof
}

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// تابع هش امن (بدون خطای Capacity)
func hashPair(a, b []byte) []byte {
	h := sha256.New()
	h.Write(a)
	h.Write(b)
	return h.Sum(nil)
}

// ساخت کل درخت و برگرداندن تمام سطوح
func buildMerkleTree(leaves [][]byte) [][][]byte {
	levels := [][][]byte{leaves}
	currentLevel := leaves
	for len(currentLevel) > 1 {
		nextLevel := [][]byte{}
		for i := 0; i < len(currentLevel); i += 2 {
			if i+1 < len(currentLevel) {
				nextLevel = append(nextLevel, hashPair(currentLevel[i], currentLevel[i+1]))
			} else {
				// اگر تعداد فرد بود، آخرین گره با خودش جفت می‌شود
				nextLevel = append(nextLevel, hashPair(currentLevel[i], currentLevel[i]))
			}
		}
		levels = append(levels, nextLevel)
		currentLevel = nextLevel
	}
	return levels
}

// تولید مسیر اثبات برای یک ایندکس خاص
func generateProof(levels [][][]byte, index int) [][]byte {
	proof := [][]byte{}
	idx := index
	for levelIdx := 0; levelIdx < len(levels)-1; levelIdx++ {
		currentLevel := levels[levelIdx]
		var siblingIdx int
		if idx%2 == 0 {
			siblingIdx = idx + 1
		} else {
			siblingIdx = idx - 1
		}
		if siblingIdx < len(currentLevel) {
			proof = append(proof, currentLevel[siblingIdx])
		} else {
			proof = append(proof, currentLevel[idx])
		}
		idx = idx / 2
	}
	return proof
}

// تأیید اثبات
func verifyProof(root []byte, leaf []byte, proof [][]byte, originalIndex int) bool {
	currentHash := leaf
	idx := originalIndex
	for _, sibling := range proof {
		var h []byte
		if idx%2 == 0 {
			h = hashPair(currentHash, sibling)
		} else {
			h = hashPair(sibling, currentHash)
		}
		currentHash = h
		idx = idx / 2
	}
	return hex.EncodeToString(currentHash) == hex.EncodeToString(root)
}

func main() {
	fmt.Println("[1] Simulating 10 Licenses (Generating Hashes)...")
	numLicenses := 10
	leaves := make([][]byte, numLicenses)
	for i := 0; i < numLicenses; i++ {
		data := fmt.Sprintf("WOTS_PUBKEY_DATA_FOR_LICENSE_%d", i)
		hash := sha256.Sum256([]byte(data))
		leaves[i] = hash[:]
	}

	fmt.Println("[2] Building Merkle Tree...")
	levels := buildMerkleTree(leaves)
	root := levels[len(levels)-1][0]
	fmt.Printf("    ► Merkle Root: %x\n", root)
	
	fmt.Printf("    ► Total WOTS+ PubKeys Size (Off-chain): %d Bytes\n", numLicenses * 2144)
	fmt.Printf("    ► On-chain Size (Only Root):            %d Bytes\n", len(root))

	targetIndex := 3
	fmt.Printf("\n[3] Generating Merkle Proof for License #%d...\n", targetIndex)
	proof := generateProof(levels, targetIndex)
	fmt.Printf("    ► Merkle Proof Size: %d Bytes (%d siblings)\n", len(proof)*32, len(proof))
	for i, p := range proof {
		fmt.Printf("      Sibling %d: %s...\n", i+1, hex.EncodeToString(p)[:16])
	}

	fmt.Printf("\n[4] Verifying Proof for License #%d...\n", targetIndex)
	isValid := verifyProof(root, leaves[targetIndex], proof, targetIndex)

	if isValid {
		fmt.Println("    ✅ VERIFICATION PASSED: The proof is valid and reaches the same Root.")
		fmt.Println("\n🎯 RESULT: We can safely drop the 2144-byte PubKeys off-chain.")
		fmt.Println("           The block only needs the 32-byte Merkle Root.")
		fmt.Println("           This reduces on-chain storage by 99.85%.")
	} else {
		fmt.Println("    ❌ VERIFICATION FAILED")
	}
}

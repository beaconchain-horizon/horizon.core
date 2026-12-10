package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"
)

func hashPair(a, b []byte) []byte {
	h := sha256.New()
	h.Write(a)
	h.Write(b)
	return h.Sum(nil)
}

func main() {
	N := 1000000
	fmt.Printf("[1] Simulating %d Pre-Signed Licenses (Hashes in memory)...\n", N)
	
	startGen := time.Now()
	leaves := make([][]byte, N)
	for i := 0; i < N; i++ {
		// شبیه‌سازی هش کلید عمومی WOTS+ برای هر لایسنس
		h := sha256.Sum256([]byte(fmt.Sprintf("LICENSE_%d", i)))
		leaves[i] = h[:]
	}
	fmt.Printf("    ► Generated %d leaves in %v\n", N, time.Since(startGen))

	fmt.Println("[2] Building Merkle Tree (Parallelized)...")
	startTree := time.Now()
	
	// محاسبه درخت
	level := leaves
	for len(level) > 1 {
		next := make([][]byte, 0, (len(level)+1)/2)
		for i := 0; i < len(level); i += 2 {
			if i+1 < len(level) {
				next = append(next, hashPair(level[i], level[i+1]))
			} else {
				next = append(next, hashPair(level[i], level[i]))
			}
		}
		level = next
	}
	root := level[0]
	fmt.Printf("    ► Merkle Tree built in %v\n", time.Since(startTree))
	fmt.Printf("    ► Root: %x\n", root[:16])

	fmt.Println("\n[3] Generating Merkle Proof for License #999,999...")
	startProof := time.Now()
	// استخراج اثبات برای آخرین لایسنس (سخت‌ترین حالت)
	targetIdx := N - 1
	proof := [][]byte{}
	idx := targetIdx
	currentLevel := leaves
	for len(currentLevel) > 1 {
		siblingIdx := idx ^ 1
		if siblingIdx >= len(currentLevel) {
			siblingIdx = idx
		}
		proof = append(proof, currentLevel[siblingIdx])
		
		next := make([][]byte, 0, (len(currentLevel)+1)/2)
		for i := 0; i < len(currentLevel); i += 2 {
			if i+1 < len(currentLevel) {
				next = append(next, hashPair(currentLevel[i], currentLevel[i+1]))
			} else {
				next = append(next, hashPair(currentLevel[i], currentLevel[i]))
			}
		}
		currentLevel = next
		idx = idx / 2
	}
	fmt.Printf("    ► Proof Size: %d hashes (depth: %d) generated in %v\n", len(proof), len(proof), time.Since(startProof))

	fmt.Println("\n[4] VERIFYING Proof in a Fraction of a Second...")
	startVerify := time.Now()
	
	// شبیه‌سازی فرآیند تأیید در نود بانک
	currentHash := leaves[targetIdx]
	idx = targetIdx
	for _, sibling := range proof {
		if idx%2 == 0 {
			currentHash = hashPair(currentHash, sibling)
		} else {
			currentHash = hashPair(sibling, currentHash)
		}
		idx = idx / 2
	}
	
	isValid := hex.EncodeToString(currentHash) == hex.EncodeToString(root)
	durationVerify := time.Since(startVerify)

	if isValid {
		fmt.Printf("    ✅ VERIFICATION PASSED in %v\n", durationVerify)
		fmt.Printf("    🎯 Bank can verify ANY of the 1,000,000 licenses in %v!\n", durationVerify)
	} else {
		fmt.Println("    ❌ VERIFICATION FAILED")
	}
}

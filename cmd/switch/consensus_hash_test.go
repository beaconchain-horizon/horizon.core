package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"
)

func TestComputeBlockHashUsesCanonicalHZBLK1(t *testing.T) {
	const blockNum = int64(17)
	const prevHash = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const merkleRoot = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	const timestamp = int64(1793473000)
	wantDigest := sha256.Sum256([]byte(fmt.Sprintf("HZBLK1|%d|%s|%s|%d", blockNum, prevHash, merkleRoot, timestamp)))
	if got, want := computeBlockHash(blockNum, prevHash, merkleRoot, timestamp), hex.EncodeToString(wantDigest[:]); got != want {
		t.Fatalf("computeBlockHash=%s, want %s", got, want)
	}
}

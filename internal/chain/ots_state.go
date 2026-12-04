package chain

// OTSState tracks the next available index for One-Time Signatures (WOTS+)
type OTSState struct {
	ID        uint `gorm:"primaryKey"`
	NextIndex uint32
}

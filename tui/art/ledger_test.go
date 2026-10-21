package art

import "testing"

func ledgerScenes() []Scene { return []Scene{Ledger(0), Ledger(1)} }

func TestLedger(t *testing.T)      { checkScenes(t, ledgerScenes()) }
func BenchmarkLedger(b *testing.B) { benchScenes(b, ledgerScenes()) }
func TestDumpLedger(t *testing.T)  { dumpScenes(t, ledgerScenes()) }

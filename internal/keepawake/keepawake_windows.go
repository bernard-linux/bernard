//go:build windows

package keepawake

import (
	"runtime"
	"syscall"
)

const (
	esContinuous     = 0x80000000
	esSystemRequired = 0x00000001
)

var setState = syscall.NewLazyDLL("kernel32.dll").NewProc("SetThreadExecutionState")

// Lock représente un verrou actif. Release est sans effet sur un verrou nul.
type Lock struct{ done chan struct{} }

// Acquire empêche la mise en veille. L'état vaut pour le fil d'exécution
// qui le pose : un fil dédié le garde jusqu'à Release.
func Acquire(why string) *Lock {
	if setState.Find() != nil {
		return nil
	}
	l := &Lock{done: make(chan struct{})}
	ok := make(chan bool)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		r, _, _ := setState.Call(esContinuous | esSystemRequired)
		ok <- r != 0
		<-l.done
		setState.Call(esContinuous)
	}()
	if !<-ok {
		close(l.done)
		return nil
	}
	return l
}

// Release rend le verrou.
func (l *Lock) Release() {
	if l == nil {
		return
	}
	close(l.done)
}

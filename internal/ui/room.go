package ui

import (
	"crypto/rand"
	"fmt"
	"math/big"
)

var (
	roomAdjectives = []string{"amber", "brave", "calm", "clever", "cosmic", "crimson", "gentle", "golden", "hidden", "jolly", "lucky", "mellow", "misty", "quiet", "rapid", "silver", "sleepy", "sunny", "swift", "velvet"}
	roomAnimals    = []string{"badger", "crane", "dolphin", "falcon", "ferret", "fox", "gecko", "heron", "koala", "lynx", "marten", "otter", "owl", "panda", "raven", "salmon", "tiger", "turtle", "whale", "wolf"}
)

// newRoomCode makes a hard-to-guess Syncplay room name that is easy to read out
// to a friend. One is made per run, so it is the same for every episode.
func newRoomCode() string {
	pick := func(n int) int {
		v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
		if err != nil {
			panic(err) // crypto/rand does not fail on supported systems
		}
		return int(v.Int64())
	}
	return fmt.Sprintf("%s-%s-%04d", roomAdjectives[pick(len(roomAdjectives))], roomAnimals[pick(len(roomAnimals))], pick(10000))
}

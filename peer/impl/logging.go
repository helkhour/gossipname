package impl

import (
	"io"
	"os"
	"time"
	"github.com/rs/zerolog"
)

var plog zerolog.Logger

const (
	recvTimeout = time.Second
	sendTimeout = time.Second
)

func init() {
	if os.Getenv("GLOG") == "no" {
		plog = zerolog.New(io.Discard)
		return
	}
	plog = zerolog.New(os.Stdout).With().Timestamp().Str("role", "peer").Logger()
}

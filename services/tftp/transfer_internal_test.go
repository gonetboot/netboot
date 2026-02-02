// Copyright Netboot Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package tftp

import (
	"context"
	"errors"
	"net"
	"strings"
	"syscall"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"github.com/gonetboot/netboot/testsupport/check"
)

// pipe is a client at the other end of a pipe, which does with each packet what a test
// tells it to. Time passes at once where a test is about waiting.
func pipe(t *testing.T, client func(conn net.Conn, packet []byte)) net.Conn {
	ours, theirs := net.Pipe()
	t.Cleanup(func() { _ = ours.Close() })
	go func() {
		packet := make([]byte, 2048)
		for {
			n, err := theirs.Read(packet)
			if err != nil {
				return
			}
			client(theirs, packet[:n])
		}
	}()
	return ours
}

func acknowledge(conn net.Conn, packet []byte) {
	_, _ = conn.Write([]byte{0, 4, packet[2], packet[3]})
}

func TestAPacketIsSentAgainAndInTheEndNoMore(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		asked request
		after time.Duration
	}{
		"as it is":           {request{}, 12 * time.Second},
		"as the client asks": {request{options: []option{{"timeout", "5"}}}, 30 * time.Second},
	} {
		synctest.Test(t, func(t *testing.T) {
			sent := 0
			client := pipe(t, func(net.Conn, []byte) { sent++ })
			began := time.Now()
			_, err := send(t.Context(), client, c.asked, strings.NewReader("netboot"), 7)
			synctest.Wait()
			check.Fails(t, err, "sent 6 times and never acknowledged")
			check.Equal(t, name+": how often", sent, 6)
			check.Equal(t, name+": for how long", time.Since(began), c.after)
		})
	}
}

func TestAPacketThatWasLostIsMadeUpFor(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		lost := 0
		client := pipe(t, func(conn net.Conn, packet []byte) {
			if lost++; lost%3 != 0 { // Two in three are.
				return
			}
			acknowledge(conn, packet)
		})
		sent, err := send(t.Context(), client, request{}, strings.NewReader(strings.Repeat("x", 1000)), 1000)
		check.OK(t, err)
		check.Equal(t, "how much arrived", sent, int64(1000))
	})
}

// unsteady is a network that cannot find the client at first, and says so at once.
type unsteady struct {
	net.Conn

	fails int
}

func (u *unsteady) Write(packet []byte) (int, error) {
	if u.fails--; u.fails >= 0 {
		return 0, syscall.EHOSTUNREACH
	}
	return u.Conn.Write(packet)
}

func TestAClientThatCannotBeFoundJustNowIsNotGivenUp(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		began := time.Now()
		client := &unsteady{pipe(t, acknowledge), 5}
		sent, err := send(t.Context(), client, request{}, strings.NewReader("netboot"), 7)
		check.OK(t, err)
		check.Equal(t, "how much arrived", sent, int64(7))
		check.Equal(t, "after how long", time.Since(began), 10*time.Second)

		began = time.Now()
		ctx, cancel := context.WithTimeoutCause(t.Context(), time.Second, errStopped)
		defer cancel()
		_, err = send(ctx, &unsteady{pipe(t, acknowledge), 5}, request{}, strings.NewReader("netboot"), 7)
		check.True(t, "it can be cut short", errors.Is(err, errStopped))
		check.Equal(t, "at once", time.Since(began), time.Second)
	})
}

func TestATransferThatGetsNowhereEnds(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		const each = 700 * time.Millisecond
		client := pipe(t, func(conn net.Conn, packet []byte) {
			time.Sleep(each)
			acknowledge(conn, packet)
		})
		began := time.Now()
		sent, err := send(t.Context(), client, request{}, strings.NewReader(strings.Repeat("x", 1000*usualBlock)), 0)
		check.Fails(t, err, "it took too long")
		check.Equal(t, "after how long", time.Since(began), 10*time.Minute)
		check.Equal(t, "how much arrived until then", sent, int64(longest/each)*usualBlock)
		time.Sleep(each) // for the client to notice
	})
}

func TestATransferIsCutShortWhileItWaits(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx, cut := context.WithCancelCause(t.Context())
		client := pipe(t, func(net.Conn, []byte) { cut(errStopped) })
		began := time.Now()
		_, err := send(ctx, client, request{}, strings.NewReader("netboot"), 7)
		check.True(t, "it says why", errors.Is(err, errStopped))
		check.Equal(t, "after how long", time.Since(began), time.Duration(0))
	})
}

// A block has a number of 16 bits, and a file can have more blocks than that.
func TestTheNumbersOfBlocksStartAgain(t *testing.T) {
	t.Parallel()
	numbers := map[string]int{}
	client := pipe(t, func(conn net.Conn, packet []byte) {
		numbers[string(packet[2:4])]++
		acknowledge(conn, packet)
	})
	const size = (1<<16 + 1) * usualBlock
	sent, err := send(t.Context(), client, request{}, strings.NewReader(strings.Repeat("x", size)), size)
	check.OK(t, err)
	check.Equal(t, "how much arrived", sent, int64(size))
	check.Equal(t, "how many numbers there are", len(numbers), 1<<16)
	check.Equal(t, "how often 1, 2 and 3 came", []int{numbers["\x00\x01"], numbers["\x00\x02"], numbers["\x00\x03"]}, []int{2, 2, 1})
}

func TestAFileThatCannotBeReadIsToldOf(t *testing.T) {
	t.Parallel()
	said := make(chan string, 1)
	client := pipe(t, func(_ net.Conn, packet []byte) { said <- string(packet) })
	_, err := send(t.Context(), client, request{}, iotest.ErrReader(errors.New("a worn out disk")), 7)
	check.Fails(t, err, "read the file", "a worn out disk")
	check.Equal(t, "what the client is told", <-said, "\x00\x05\x00\x00could not read the file\x00")
}

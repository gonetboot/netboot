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
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	// Clients ask for blocks of up to askedBlock bytes, and have to take what they are told. A
	// full block goes into one Ethernet frame with all its headers, because firmware is bad at
	// putting a packet together that came in pieces.
	usualBlock = 512
	fullBlock  = 1468
	askedBlock = 65464

	// Every packet waits for the last one to be acknowledged, so one that is lost holds up the
	// file until it is sent again.
	usualWait   = 2 * time.Second
	longestWait = 10 * time.Second
	timesSent   = 6

	// longest is for a client that keeps on acknowledging and never gets anywhere.
	longest = 10 * time.Minute
)

var (
	errCancelled = errors.New("the client cancelled it")
	errTooLong   = errors.New("it took too long")
)

// agree settles how a file is sent, going by what the client asked for, and which options to
// confirm. One that is not among them is declined, as RFC 2347 has it, and the file is sent
// without it.
func agree(asked request, size int64) (block int, wait time.Duration, confirmed []option) {
	block, wait = usualBlock, usualWait
	if n, ok := asked.number("blksize", usualBlock, askedBlock); ok {
		block = min(n, fullBlock)
		confirmed = append(confirmed, option{"blksize", strconv.Itoa(block)})
	}
	if n, ok := asked.number("timeout", 1, int(longestWait/time.Second)); ok {
		wait = time.Duration(n) * time.Second
		confirmed = append(confirmed, option{"timeout", strconv.Itoa(n)})
	}
	// Firmware wants to know whether a file fits before it loads it.
	if _, ok := asked.option("tsize"); ok {
		confirmed = append(confirmed, option{"tsize", strconv.FormatInt(size, 10)})
	}
	return block, wait, confirmed
}

// number is an option that is a number. One that is not, or is out of bounds, counts as not
// asked for.
func (r request) number(name string, lowest, highest int) (int, bool) {
	value, _ := r.option(name)
	n, err := strconv.Atoi(strings.TrimSpace(value))
	return n, err == nil && n >= lowest && n <= highest
}

// line is the way to a client, and to nobody else.
type line struct {
	conn   net.Conn
	wait   time.Duration // for an answer, before a packet is sent again
	answer []byte
}

// send sends a whole file, and says how much of it the client has acknowledged.
func send(ctx context.Context, conn net.Conn, asked request, file io.Reader, size int64) (sent int64, err error) {
	ctx, cancel := context.WithTimeoutCause(ctx, longest, errTooLong)
	defer cancel()
	// Closing it is what ends a wait for the client.
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()

	block, wait, confirmed := agree(asked, size)
	client := line{conn: conn, wait: wait, answer: make([]byte, fullBlock)}
	if len(confirmed) > 0 {
		// The client acknowledges these as if they were a block before the first.
		if err := client.deliver(ctx, optionsPacket(confirmed), 0); err != nil {
			return 0, err
		}
	}
	packet := make([]byte, dataHeader+block)
	// The number has 16 bits. After the highest it goes on from 0, as every client expects.
	for number := uint16(1); ; number++ {
		n, err := io.ReadFull(file, packet[dataHeader:])
		if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
			_, _ = conn.Write(errorPacket(codeOther, "could not read the file"))
			return sent, fmt.Errorf("read the file: %w", err)
		}
		numberBlock(packet, number)
		if err := client.deliver(ctx, packet[:dataHeader+n], number); err != nil {
			return sent, err
		}
		sent += int64(n)
		// A block that is not full is the last. A file whose last block is full therefore ends
		// with an empty one.
		if n < block {
			return sent, nil
		}
	}
}

// deliver sends a packet, again and again if it has to, until its block is acknowledged.
func (l *line) deliver(ctx context.Context, packet []byte, number uint16) error {
	var err error
	for range timesSent {
		again := time.Now().Add(l.wait)
		err = l.exchange(packet, number, again)
		switch {
		case err == nil, errors.Is(err, errCancelled):
			return err
		case ctx.Err() != nil:
			return context.Cause(ctx)
		case errors.Is(err, syscall.ECONNREFUSED):
			return fmt.Errorf("the client is gone: %w", err)
		}
		// Not every error takes as long as a client has to answer. A network that cannot find it
		// just now says so at once, and may find it later.
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-time.After(time.Until(again)):
		}
	}
	return fmt.Errorf("block %d was sent %d times and never acknowledged: %w", number, timesSent, err)
}

// exchange sends a packet once, and waits until its block is acknowledged or the time is up.
func (l *line) exchange(packet []byte, number uint16, until time.Time) error {
	if err := l.conn.SetDeadline(until); err != nil {
		return err
	}
	if _, err := l.conn.Write(packet); err != nil {
		return err
	}
	for {
		n, err := l.conn.Read(l.answer)
		if err != nil {
			return err
		}
		switch answer := l.answer[:n]; {
		case kind(answer) == opError:
			return errCancelled
		case acknowledges(answer, number):
			return nil
		}
		// Whatever else comes is passed over. An older block that is acknowledged once more was
		// sent twice, and to answer that would be to send everything after it twice as well.
	}
}

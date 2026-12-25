package gateway

import (
	"bufio"
	"io"
	"strings"
	"time"

	openaiws "github.com/DR-lin-eng/sub2api-no2api/internal/application/openaiws"
	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
)

// The local HTTP bridge returns a bare error immediately. Read a bounded
// trailing terminal frame for recovery attribution without forwarding another
// client error or changing the successful streaming path.
func observeInvalidEncryptedTerminal(scanner *bufio.Scanner, body io.ReadCloser, tracker *openAIInvalidEncryptedTurnTracker) {
	if tracker == nil || tracker.targeted || len(tracker.pending) == 0 {
		return
	}
	timer := time.AfterFunc(100*time.Millisecond, func() { _ = body.Close() })
	defer timer.Stop()
	bytesRead := 0
	for lines := 0; lines < 32 && scanner.Scan(); lines++ {
		line := scanner.Text()
		bytesRead += len(line)
		if bytesRead > 64*1024 {
			return
		}
		payload, ok := gatewayprotocol.ExtractOpenAISSEDataLine(line)
		if !ok {
			continue
		}
		if strings.TrimSpace(payload) == "[DONE]" {
			return
		}
		message := []byte(payload)
		event, _, _ := openaiws.ParseOpenAIWSEventEnvelope(message)
		if event == "error" || event == "response.failed" {
			tracker.observe(message)
		}
		if openaiws.IsOpenAIWSTerminalEvent(event) {
			return
		}
	}
}

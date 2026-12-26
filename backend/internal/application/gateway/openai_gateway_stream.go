package gateway

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	gatewayprotocol "github.com/DR-lin-eng/sub2api-no2api/internal/application/protocol"
	"github.com/DR-lin-eng/sub2api-no2api/internal/domain"
	"github.com/DR-lin-eng/sub2api-no2api/internal/shared/apicompat"
	"github.com/gin-gonic/gin"
)

// errOpenAISSEPanic is delivered through the existing scan-error path when the
// async SSE reader goroutine panics. It is a plain error: it must not book an
// upstream account failure or fail over to another account.
var errOpenAISSEPanic = gatewayprotocol.ErrSSEReaderPanic

// openaiStreamingResult streaming response result
type openaiStreamingResult struct {
	usage            *domain.OpenAIUsage
	firstTokenMs     *int
	responseID       string
	imageCount       int
	imageOutputSizes []string
	// searchCount is the number of xAI server-side search calls (Grok only).
	searchCount int
}

func (s *OpenAIGatewayService) handleStreamingResponse(ctx context.Context, resp *http.Response, c *gin.Context, account *domain.Account, startTime time.Time, originalModel, mappedModel string) (*openaiStreamingResult, error) {
	return s.handleStreamingResponseWithReasoning(ctx, resp, c, account, startTime, originalModel, mappedModel, "")
}

func (s *OpenAIGatewayService) handleStreamingResponseWithReasoning(ctx context.Context, resp *http.Response, c *gin.Context, account *domain.Account, startTime time.Time, originalModel, mappedModel, reasoningEffort string) (*openaiStreamingResult, error) {
	s.adaptOpenAIHTTP200JSONError(resp, !isEventStreamResponse(resp.Header) && openAIHTTPToolResultRequest(c))
	beginOpenAITimingObservation(c)
	visibleOutputTTFT := s.useOpenAIVisibleOutputTTFT(ctx)
	observer := gatewayprotocol.UpstreamResponseModelObserverFromContext(c)
	if observer == nil {
		observer = gatewayprotocol.BeginUpstreamResponseModelObservation(c)
	}
	firstOutputTimeout := time.Duration(0)
	if account != nil && account.Platform == domain.PlatformOpenAI {
		firstOutputTimeout = s.openAIFirstOutputTimeoutWithContext(ctx, reasoningEffort)
	}
	guardFirstOutput := firstOutputTimeout > 0

	stream := openAIResponsesStream{
		service: s, ctx: ctx, c: c, account: account,
		upstreamBody: resp.Body, upstreamHeaders: resp.Header,
		startTime: startTime, originalModel: originalModel, mappedModel: mappedModel, reasoningEffort: reasoningEffort,
		visibleOutputTTFT: visibleOutputTTFT, modelObserver: observer,
		firstOutputTimeout: firstOutputTimeout, guardFirstOutput: guardFirstOutput,
		stageFirstOutput: account != nil && account.Platform == domain.PlatformOpenAI,
	}
	if err := stream.prepareDownstream(); err != nil {
		return nil, err
	}
	defer stream.closeFirstOutputStage()
	defer func() { _ = stream.clientMessageWriter.Finish() }()
	stream.prepareUsage()
	return stream.readResponse()
}

// openAIResponsesStream owns the downstream state of one upstream HTTP attempt.
// The scan goroutine only uses the scanner, the scan guard, and its bounded queue.
type openAIResponsesStream struct {
	service         *OpenAIGatewayService
	ctx             context.Context
	c               *gin.Context
	account         *domain.Account
	upstreamBody    io.ReadCloser
	upstreamHeaders http.Header
	startTime       time.Time
	originalModel   string
	mappedModel     string
	reasoningEffort string
	modelObserver   *gatewayprotocol.UpstreamResponseModelObserver

	writer                http.ResponseWriter
	clientMessageWriter   *openAIResponsesSSEMessageWriter
	finishingOutput       bool
	flusher               http.Flusher
	bufferedWriter        bufio.Writer
	attemptHeaders        http.Header
	lastDownstreamWriteAt time.Time
	clientDisconnected    bool // Drain upstream to collect usage after a downstream write failure.
	clientOutputStarted   bool
	errorEventSent        bool

	stageFirstOutput            bool
	guardFirstOutput            bool
	firstOutputStage            openAIFirstOutputStage
	firstOutputTimeout          time.Duration
	firstOutputTimer            *time.Timer
	firstOutputCh               <-chan time.Time
	firstOutputProgressObserved bool
	maxLineSize                 int
	scanGuard                   *atomic.Bool
	event                       openAIResponsesSSEEvent

	visibleOutputTTFT     bool
	visibleOutputObserved bool
	firstTokenMs          *int
	// A control event can supply local TTFT, but only a successful terminal event promotes it.
	localFirstEventTTFTMs *int

	upstreamKeepalive                openAIUpstreamKeepalive
	pendingErrorEvent                bool
	seenUpstreamDataEvent            bool
	sawOutputProgressEvent           bool
	semanticOutputSeen               bool
	sawTerminalEvent                 bool
	sawFailedEvent                   bool
	failureRules                     openAIStreamRuleState
	sawResponseFailedEvent           bool
	successfulTerminalEvent          bool
	capacityFailoverSuppressedLogged bool
	upstreamRequestID                string
	failedMessage                    string
	earlyErr                         error

	usage             *domain.OpenAIUsage
	responseID        string
	imageCounter      gatewayprotocol.OpenAIImageOutputCounter
	countGrokSearch   bool
	searchCount       int
	searchSeen        map[string]struct{}
	needModelReplace  bool
	createdAtStamper  gatewayprotocol.ResponsesCreatedAtStamper
	outputAccumulator apicompat.BufferedResponseAccumulator
	doneItems         gatewayprotocol.ResponsesStreamOutputItems
	imageOutputs      []json.RawMessage
	seenImages        map[string]struct{}
}

// openAIResponsesSSEEvent accumulates flags for the current frame until its blank line.
type openAIResponsesSSEEvent struct {
	inProgress                bool
	startsClientOutput        bool
	completesFirstOutput      bool
	startsVisibleOutput       bool
	startsTTFT                bool
	startsLocalFirstEventTTFT bool
	completesControlOutput    bool
	controlOutput             bool
	shouldFlush               bool
}

func (f *openAIResponsesStream) prepareUsage() {
	f.usage = &domain.OpenAIUsage{}
	f.imageCounter = *gatewayprotocol.NewOpenAIImageOutputCounter()
	f.countGrokSearch = f.account != nil && f.account.IsGrok()
	if f.countGrokSearch {
		f.searchSeen = make(map[string]struct{})
	}
	f.needModelReplace = f.originalModel != f.mappedModel
	f.outputAccumulator.XAIServerSideSearch = f.countGrokSearch
	f.upstreamRequestID = strings.TrimSpace(f.upstreamHeaders.Get("x-request-id"))
}

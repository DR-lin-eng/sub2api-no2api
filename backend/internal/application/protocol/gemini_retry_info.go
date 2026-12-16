package protocol

import (
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/tidwall/gjson"
)

func GeminiRetryInfoResetTime(body []byte) *int64 {
	var reset *int64
	gjson.GetBytes(body, "error.details").ForEach(func(_, detail gjson.Result) bool {
		if !strings.HasSuffix(detail.Get("@type").String(), "/google.rpc.RetryInfo") {
			return true
		}
		delay, err := time.ParseDuration(detail.Get("retryDelay").String())
		if err != nil || delay <= 0 || delay > 24*time.Hour {
			return true
		}
		ts := time.Now().Unix() + int64(math.Ceil(delay.Seconds()))
		reset = &ts
		return false
	})
	return reset
}

var geminiSubsecondRetryRE = regexp.MustCompile(`Please retry in ([0-9.]+(?:ms|us|µs|μs|ns))[.,]?(?:[[:space:]]|$)`)

func ParseGeminiSubsecondRetryResetTime(body []byte) *int64 {
	return parseGeminiSubsecondRetryResetTimeAt(body, time.Now())
}

func parseGeminiSubsecondRetryResetTimeAt(body []byte, now time.Time) *int64 {
	msg := gjson.GetBytes(body, "error.message")
	match := geminiSubsecondRetryRE.FindStringSubmatch(msg.Str)
	if match == nil {
		return nil
	}
	dur, err := time.ParseDuration(match[1])
	if err != nil || dur <= 0 {
		return nil
	}
	deadline := now.Add(min(dur, 24*time.Hour))
	ts := deadline.Unix()
	if deadline.Nanosecond() != 0 {
		ts++
	}
	return &ts
}

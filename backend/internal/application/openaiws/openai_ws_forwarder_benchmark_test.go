package openaiws

import (
	"testing"
)

func BenchmarkOpenAIWSEventEnvelopeParse(b *testing.B) {
	event := []byte(`{"type":"response.completed","response":{"id":"resp_bench_1","model":"gpt-5.1","usage":{"input_tokens":12,"output_tokens":8}}}`)
	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		eventType, responseID, response := ParseOpenAIWSEventEnvelope(event)
		benchmarkOpenAIWSEventTypeSink = eventType
		benchmarkOpenAIWSStringSink = responseID
		benchmarkOpenAIWSBoolSink = response.Exists()
	}
}

func BenchmarkOpenAIWSErrorEventFieldReuse(b *testing.B) {
	event := []byte(`{"type":"error","error":{"type":"invalid_request_error","code":"invalid_request","message":"invalid input"}}`)
	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		codeRaw, errTypeRaw, errMsgRaw := ParseOpenAIWSErrorEventFields(event)
		benchmarkOpenAIWSClassifiedCodeSink, benchmarkOpenAIWSClassifiedBoolSink = ClassifyOpenAIWSErrorEventFromRaw(codeRaw, errTypeRaw, errMsgRaw)
		code, errType, errMsg := SummarizeOpenAIWSErrorEventFieldsFromRaw(codeRaw, errTypeRaw, errMsgRaw)
		benchmarkOpenAIWSSummaryCodeSink = code
		benchmarkOpenAIWSSummaryTypeSink = errType
		benchmarkOpenAIWSStringSink = errMsg
		benchmarkOpenAIWSBoolSink = OpenAIWSErrorHTTPStatusFromRaw(codeRaw, errTypeRaw) > 0
	}
}

func BenchmarkReplaceOpenAIWSMessageModel_NoMatchFastPath(b *testing.B) {
	event := []byte(`{"type":"response.output_text.delta","delta":"hello world"}`)
	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		benchmarkOpenAIWSBytesSink = ReplaceOpenAIWSMessageModel(event, "gpt-5.1", "custom-model")
	}
}

func BenchmarkReplaceOpenAIWSMessageModel_DualReplace(b *testing.B) {
	event := []byte(`{"type":"response.completed","model":"gpt-5.1","response":{"id":"resp_1","model":"gpt-5.1"}}`)
	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		benchmarkOpenAIWSBytesSink = ReplaceOpenAIWSMessageModel(event, "gpt-5.1", "custom-model")
	}
}

var (
	benchmarkOpenAIWSStringSink string
	benchmarkOpenAIWSBoolSink   bool
	benchmarkOpenAIWSBytesSink  []byte
)

var (
	benchmarkOpenAIWSEventTypeSink      string
	benchmarkOpenAIWSClassifiedCodeSink string
	benchmarkOpenAIWSClassifiedBoolSink bool
	benchmarkOpenAIWSSummaryCodeSink    string
	benchmarkOpenAIWSSummaryTypeSink    string
)

package domain

type OpenAISessionIDAdmissionDecision struct {
	Allowed           bool
	Existing          bool
	RetryAfterSeconds int
}

package domain

import (
	"errors"
)

var ErrOpenAIWSIngressLeaseLost = errors.New("openai websocket ingress lease lost")

package agent

import (
	"context"
	"errors"
	"net"
	"syscall"
)

type AgentClientErrorClass int

const (
	NonRetriable AgentClientErrorClass = iota
	Retriable
)

type AgentClientErrorClassifier struct{}

func NewAgentClientErrorClassifier() *AgentClientErrorClassifier {
	return &AgentClientErrorClassifier{}
}

func (c *AgentClientErrorClassifier) Classify(err error) AgentClientErrorClass {
	if err == nil {
		return NonRetriable
	}

	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() ||
		errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, syscall.ECONNREFUSED) {
		return Retriable
	}

	return NonRetriable
}

// Package finalresponse selects the answer from a buffered turn's completed items.
package finalresponse

import (
	"strings"

	"github.com/hishamkaram/codex-agent-sdk-go/types"
)

type priority uint8

// Nonblank text wins first, then explicit final answers, then arrival order.
const (
	ignored priority = iota
	blankLegacy
	blankFinal
	legacy
	final
)

// Selection holds the best answer observed so far. Its zero value starts a turn.
type Selection struct {
	text string
	rank priority
}

// With returns the selection after one completed item, retaining no item pointers.
func (s Selection) With(item types.ThreadItem) Selection {
	msg, ok := item.(*types.AgentMessage)
	if !ok {
		return s
	}
	rank := priorityOf(msg)
	if rank == ignored || rank < s.rank {
		return s
	}
	return Selection{text: msg.Text, rank: rank}
}

// Text returns the original text, or an empty string if no answer qualified.
func (s Selection) Text() string { return s.text }

func priorityOf(msg *types.AgentMessage) priority {
	switch msg.Phase {
	case "final_answer":
		if strings.TrimSpace(msg.Text) == "" {
			return blankFinal
		}
		return final
	case "":
		if strings.TrimSpace(msg.Text) == "" {
			return blankLegacy
		}
		return legacy
	default:
		return ignored
	}
}

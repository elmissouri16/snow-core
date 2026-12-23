package agent

// maxLengthContinuations bounds how often one user instruction asks the model
// to finish a response that hit the provider's output limit.
const maxLengthContinuations = 3

const lengthContinueText = "Your previous response was cut off by the output length limit. Continue exactly where it stopped, without repeating what you already wrote. If you were about to call a tool with a large argument, split the work into smaller calls."

const lengthExhaustedMessage = "the response hit the output length limit and may be incomplete"

// requestLengthContinue reports whether a response cut off by the output limit
// should be continued.
func (a *Agent) requestLengthContinue() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.finish.continuations >= maxLengthContinuations {
		return false
	}
	a.finish.continuations++
	a.finish.cutOff = true
	return true
}

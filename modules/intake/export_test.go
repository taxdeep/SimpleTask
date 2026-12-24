package intake

import "time"

// HurryUp shortens the wait before a busy service is asked again.
func (s *Service) HurryUp() { s.ai.wait = time.Millisecond }

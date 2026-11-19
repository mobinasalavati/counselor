package students

import "context"

// Subject is defined fully in Task 3.
type Subject struct {
	ID int64 `json:"id"`
}

func (s *Service) listSubjects(ctx context.Context, counselorID, studentID int64, archived bool) ([]Subject, error) {
	return []Subject{}, nil
}

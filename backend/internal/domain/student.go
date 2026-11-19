package domain

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"konkoor/internal/store"
)

// ClassifyMissingStudent explains why an ownership-scoped INSERT ... SELECT FROM students matched no
// row: ErrNotFound when the student does not exist or is another counselor's, ErrStudentArchived
// when it is the counselor's but archived. The lookup is itself scoped by counselor_id, so it
// reveals nothing about other counselors' students.
func ClassifyMissingStudent(ctx context.Context, q *store.Queries, counselorID, studentID int64) error {
	archived, err := q.GetOwnedStudentState(ctx, store.GetOwnedStudentStateParams{ID: studentID, CounselorID: counselorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if archived {
		return ErrStudentArchived
	}
	return fmt.Errorf("domain: student %d is owned and active but the guarded statement matched nothing", studentID)
}

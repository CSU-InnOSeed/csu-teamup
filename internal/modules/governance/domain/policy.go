package domain

import "csu-teamup/internal/shared"

func (p Policy) Validate() error {
	if p.VerificationMonths < 1 || p.VerificationMonths > 12 || p.ReviewTimeoutDays < 1 || p.ReviewTimeoutDays > 30 ||
		p.MaxCapacity < 2 || p.MaxCapacity > 100 || !shared.ValidLength(p.ReviewHours, 0, 200) || !shared.ValidLength(p.AppealHelp, 0, 300) {
		return shared.ErrInvalid
	}
	return nil
}

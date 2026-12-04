package services

// Ограничения бизнес-логики.
const (
	MaxActiveLoansPerReader = 5
	LoanPeriodDays          = 14
	MinBookYear             = 1
	MinReaderAge            = 6
	MaxReaderAge            = 120
	MinUsernameLen          = 3
	MaxUsernameLen          = 50
	MinPasswordLen          = 8
	MaxPasswordBytes        = 72 // ограничение bcrypt
)

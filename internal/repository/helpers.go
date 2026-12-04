package repository

import "database/sql"

// checkAffected возвращает ErrNotFound, если UPDATE/DELETE не затронул ни одной строки.
func checkAffected(res sql.Result, err error) error {
	if err != nil {
		return translate(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return translate(err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

package dbstore

func AddRemoteUser(email, accessCode string) error {

	query := `
        INSERT INTO remote_user (email, access_code)
        VALUES (?, ?)
    `

	_, err := DB.Exec(query, email, accessCode)

	return err
}

func GetRemoteUser() (string, string, error) {

	var email string
	var accessCode string

	query := `
        SELECT email, access_code
        FROM remote_user
        LIMIT 1
    `

	err := DB.QueryRow(query).Scan(&email, &accessCode)

	return email, accessCode, err
}

func UpdateAccessCode(email, newCode string) error {

	query := `
        UPDATE remote_user
        SET access_code = ?
        WHERE email = ?
    `

	_, err := DB.Exec(query, newCode, email)

	return err
}

func DeleteRemoteUser(email string) error {

	query := `
        DELETE FROM remote_user
        WHERE email = ?
    `

	_, err := DB.Exec(query, email)

	return err
}

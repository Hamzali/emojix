package main

import (
	"database/sql"
	"emojix/repository"
	"emojix/service"
	"emojix/usecase"
	"fmt"
	"os"
	"strings"
)

func newAdmin(passwordFile string, db *sql.DB) (usecase.AdminUsecase, error) {
	if passwordFile == "" {
		return nil, nil
	}
	password, err := readAdminPassword(passwordFile)
	if err != nil {
		return nil, err
	}
	return usecase.NewAdminUsecase(password, repository.NewWordRepository(db), repository.NewUnitOfWorkFactory(db), service.NewRealClock()), nil
}

const shortestAdminPassword = 12

func readAdminPassword(path string) (string, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("-admin-password-file: %w", err)
	}
	password := strings.TrimSpace(string(content))
	if len(password) < shortestAdminPassword {
		return "", fmt.Errorf("-admin-password-file: the password in %s must be at least %d characters", path, shortestAdminPassword)
	}
	return password, nil
}

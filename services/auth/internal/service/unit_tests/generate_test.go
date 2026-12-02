package service

//go:generate go run go.uber.org/mock/mockgen@v0.6.0 -destination=service_mocks_test.go -package=service dating-app/services/auth/internal/service UserRepository,ProfileMissingChecker,SessionRepository,PasswordHasher,AccessTokenIssuer

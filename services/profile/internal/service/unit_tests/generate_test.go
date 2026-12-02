package service

//go:generate go run go.uber.org/mock/mockgen@v0.6.0 -destination=service_mocks_test.go -package=service dating-app/services/profile/internal/service ProfileRepository,PhotoStorage,PhotoURLProvider,CompatibilityService,FilterRepository,PsychoTestRepository,ProfileReader

//go:generate go run go.uber.org/mock/mockgen@v0.6.0 -source=../location_service.go -destination=location_mocks_test.go -package=service

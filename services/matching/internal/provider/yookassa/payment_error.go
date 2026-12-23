package yookassa

// import (
// 	"encoding/json"
// 	"fmt"
// 	"io"
// 	"net/http"
//
// 	"dating-app/services/matching/internal/model"
// )
//
// const maxErrorResponseSize = 8 << 10
//
// type paymentErrorResponse struct {
// 	ID        string `json:"id"`
// 	Code      string `json:"code"`
// 	Parameter string `json:"parameter"`
// }
//
// func paymentRequestError(response *http.Response) error {
//
// 	data, err := io.ReadAll(io.LimitReader(response.Body, maxErrorResponseSize+1))
// 	var details paymentErrorResponse
//
// 	if err != nil || len(data) > maxErrorResponseSize || json.Unmarshal(data, &details) != nil {
// 		return fmt.Errorf("yookassa returned status %d: %w", response.StatusCode, model.ErrPaymentProviderRequestFailed)
// 	}
//
// 	return fmt.Errorf("yookassa returned status %d (code=%q, parameter=%q, error_id=%q): %w",
// 		response.StatusCode, details.Code, details.Parameter, details.ID, model.ErrPaymentProviderRequestFailed)
// }

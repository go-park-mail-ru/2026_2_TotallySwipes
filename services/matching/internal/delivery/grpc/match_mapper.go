package grpc

import (
	matchpb "dating-app/services/matching/api/gen/go/match/v1"
	"dating-app/services/matching/internal/model"
	profilepb "dating-app/services/profile/api/gen/go/profile/v1"
	"strconv"

	"google.golang.org/protobuf/types/known/timestamppb"
)

func meetupAvailabilityToProto(availability *model.MeetupAvailability) *matchpb.GetMeetupAvailabilityResponse {
	return &matchpb.GetMeetupAvailabilityResponse{CanMeetup: availability.CanMeetup}
}

func superlikesBalanceToProto(balance *model.SuperlikesBalance) *matchpb.GetSuperlikesBalanceResponse {

	return &matchpb.GetSuperlikesBalanceResponse{Balance: balance.Balance, Version: balance.Version}
}

func paymentNotificationFromProto(request *matchpb.HandlePaymentNotificationRequest) (model.PaymentNotification, error) {

	notification := model.PaymentNotification{
		Event:             request.GetEvent(),
		ProviderPaymentID: request.GetProviderPaymentId(),
	}

	switch request.GetStatus() {
	case matchpb.SuperlikesPaymentStatus_SUPERLIKES_PAYMENT_STATUS_SUCCEEDED:
		notification.Status = model.PaymentStatusSucceeded
	case matchpb.SuperlikesPaymentStatus_SUPERLIKES_PAYMENT_STATUS_CANCELED:
		notification.Status = model.PaymentStatusCanceled
	default:
		return model.PaymentNotification{}, model.ErrInvalidPaymentNotification
	}

	if err := notification.Validate(); err != nil {
		return model.PaymentNotification{}, err
	}

	return notification, nil
}

func createSuperlikesPaymentFromProto(request *matchpb.CreateSuperlikesPaymentRequest) model.CreateSuperlikesPaymentInput {
	return model.CreateSuperlikesPaymentInput{
		Quantity:       int(request.GetQuantity()),
		IdempotencyKey: request.GetIdempotencyKey(),
	}
}

func superlikesMoneyToProto(amount model.Money) *matchpb.SuperlikesMoney {
	return &matchpb.SuperlikesMoney{Value: amount.Value, Currency: amount.Currency}
}

func superlikesPriceToProto(price *model.SuperlikesPrice) *matchpb.GetSuperlikesPriceResponse {
	return &matchpb.GetSuperlikesPriceResponse{
		Quantity:  int32(price.Quantity),
		UnitPrice: price.UnitPrice,
		Amount:    superlikesMoneyToProto(price.Amount),
	}
}

func superlikesPaymentToProto(payment *model.SuperlikesPaymentResult) *matchpb.SuperlikesPayment {

	status := matchpb.SuperlikesPaymentStatus_SUPERLIKES_PAYMENT_STATUS_UNSPECIFIED

	switch payment.Status {
	case model.PaymentStatusCreating:
		status = matchpb.SuperlikesPaymentStatus_SUPERLIKES_PAYMENT_STATUS_CREATING
	case model.PaymentStatusPending:
		status = matchpb.SuperlikesPaymentStatus_SUPERLIKES_PAYMENT_STATUS_PENDING
	case model.PaymentStatusSucceeded:
		status = matchpb.SuperlikesPaymentStatus_SUPERLIKES_PAYMENT_STATUS_SUCCEEDED
	case model.PaymentStatusCanceled:
		status = matchpb.SuperlikesPaymentStatus_SUPERLIKES_PAYMENT_STATUS_CANCELED
	}

	return &matchpb.SuperlikesPayment{
		PaymentId:       payment.PaymentID,
		Status:          status,
		Quantity:        int32(payment.Quantity),
		Amount:          superlikesMoneyToProto(payment.Amount),
		ConfirmationUrl: payment.ConfirmationURL,
		Credited:        payment.Credited,
		Balance:         payment.Balance.Balance,
		BalanceVersion:  payment.Balance.Version,
	}
}

func optionalInt32(value *int) *int32 {

	if value == nil {
		return nil
	}

	result := int32(*value)
	return &result
}

func optionalString[T ~string](value *T) *string {

	if value == nil {
		return nil
	}

	result := string(*value)
	return &result
}

func matchToProto(item model.Match) *matchpb.MatchItem {

	result := &matchpb.MatchItem{
		MatchId:         item.ID,
		UserId:          item.UserID,
		Name:            item.Name,
		Age:             optionalInt32(item.Age),
		PhotoUrl:        item.MainPhotoURL,
		Compatibility:   item.Compatibility,
		IsNew:           item.IsNew,
		PartnerFinished: item.PartnerFinished,
		CanMeetup:       item.CanMeetup,
		CreatedAt:       timestamppb.New(item.CreatedAt),
	}

	if item.ChatID != nil {

		chatID := strconv.FormatInt(*item.ChatID, 10)
		result.ChatId = &chatID
	}

	return result
}

func feedItemToProto(item model.FeedItem) *matchpb.FeedItem {

	result := &matchpb.FeedItem{UserId: item.UserID, Name: item.Name, Age: int32(item.Age), DatingGoal: string(item.DatingGoal), Compatibility: item.Compatibility, AboutMe: item.AboutMe, Education: optionalString(item.Education), Work: item.Work, Smoking: optionalString(item.Smoking), Alcohol: optionalString(item.Alcohol), Height: optionalInt32(item.Height), Tags: item.Tags, Photos: make([]*profilepb.Photo, 0, len(item.Photos)), LikedMe: item.LikedMe, City: item.City}

	for _, photo := range item.Photos {
		result.Photos = append(result.Photos, &profilepb.Photo{Id: photo.ID, Url: photo.URL})
	}

	return result
}

func searchStateToProto(state *model.SearchEventsState) *matchpb.SearchEventsState {

	if state == nil {
		return nil
	}

	result := &matchpb.SearchEventsState{SearchId: state.SearchID.String(), ExpiresAt: timestamppb.New(state.ExpiresAt), City: state.City, CurrentUserLikedEventIds: state.CurrentUserLikedEventIDs, CurrentUserFinished: state.CurrentUserFinished, PartnerFinished: state.PartnerFinished, Events: eventsToProto(state.Events), Matches: eventsToProto(state.Matches)}

	switch state.Status {
	case model.SearchStatusVoting:

		result.Status = matchpb.SearchStatus_SEARCH_STATUS_VOTING

	case model.SearchStatusWaitingPartner:

		result.Status = matchpb.SearchStatus_SEARCH_STATUS_WAITING_PARTNER

	case model.SearchStatusCompleted:

		result.Status = matchpb.SearchStatus_SEARCH_STATUS_COMPLETED

	case model.SearchStatusCancelled:

		result.Status = matchpb.SearchStatus_SEARCH_STATUS_CANCELLED
	}

	return result
}

func eventsToProto(events []model.TimepadEvent) []*matchpb.Event {

	result := make([]*matchpb.Event, 0, len(events))

	for _, event := range events {
		item := &matchpb.Event{Id: event.ID, Name: event.Name, StartsAt: timestamppb.New(event.StartsAt), ImageUrl: event.ImageURL, Url: event.URL, Location: &matchpb.EventLocation{City: event.Location.City, Address: event.Location.Address}, Categories: make([]*matchpb.EventCategory, 0, len(event.Categories))}

		for _, category := range event.Categories {
			item.Categories = append(item.Categories, &matchpb.EventCategory{Id: category.ID, Name: category.Name})
		}

		result = append(result, item)
	}

	return result
}

func swipeResultToProto(result *model.SwipeResult) *matchpb.SwipeResponse {

	action := matchpb.SwipeAction_SWIPE_ACTION_UNSPECIFIED

	switch result.Action {
	case model.SwipeLike:
		action = matchpb.SwipeAction_SWIPE_ACTION_LIKE
	case model.SwipeDislike:
		action = matchpb.SwipeAction_SWIPE_ACTION_DISLIKE
	case model.SwipeSuperLike:
		action = matchpb.SwipeAction_SWIPE_ACTION_SUPER_LIKE
	}

	response := &matchpb.SwipeResponse{
		TargetUserId: result.TargetID,
		Action:       action,
		Superlikes:   &matchpb.SuperlikesBalance{Balance: result.Superlikes.Balance, Version: result.Superlikes.Version},
	}

	if result.Match != nil {
		response.Match = &matchpb.SwipeMatch{MatchId: result.Match.MatchID, Created: result.Match.Created, Reason: string(result.Match.Reason)}
	}

	return response
}

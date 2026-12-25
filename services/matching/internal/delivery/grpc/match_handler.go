package grpc

import (
	"context"
	"fmt"

	matchpb "dating-app/services/matching/api/gen/go/match/v1"
	"dating-app/services/matching/internal/model"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type MatchService interface {
	GetMeetupAvailability(ctx context.Context, userID, matchID int64) (*model.MeetupAvailability, error)
	GetMatches(ctx context.Context, userID int64, limit int, cursor *int64, filter model.MatchFilter) (*model.MatchPage, error)
	GetSummary(ctx context.Context, userID int64) (*model.MatchSummary, error)
	MarkSeen(ctx context.Context, userID, matchID int64) error
	GetMatchedProfile(ctx context.Context, viewerID, targetID int64) (*model.MatchedProfile, error)
}

type FeedService interface {
	GetNextFeed(ctx context.Context, userID int64, limit int, cursor *int64) (*model.FeedPage, error)
}
type SwipeService interface {
	Swipe(ctx context.Context, swipe *model.Swipe) (*model.SwipeResult, error)
}
type EventService interface {
	SearchEventsByCity(ctx context.Context, userID, matchID int64, city string) (*model.SearchEventsState, bool, error)
	GetSearchEvents(ctx context.Context, userID, matchID int64, searchID uuid.UUID) (*model.SearchEventsState, error)
	SubmitResults(ctx context.Context, userID, matchID int64, searchID uuid.UUID, likedEventIDs []int64) (*model.SearchEventsState, error)
}

type SuperlikesService interface {
	GetBalance(ctx context.Context, userID int64) (*model.SuperlikesBalance, error)
	CalculatePrice(ctx context.Context, quantity int) (*model.SuperlikesPrice, error)
	CreatePayment(ctx context.Context, userID int64, input model.CreateSuperlikesPaymentInput) (*model.SuperlikesPaymentResult, bool, error)
	GetPayment(ctx context.Context, userID, paymentID int64) (*model.SuperlikesPaymentResult, error)
	HandlePaymentNotification(ctx context.Context, notification model.PaymentNotification) error
}

type MatchHandler struct {
	matchpb.UnimplementedMatchServiceServer
	matches    MatchService
	feed       FeedService
	swipes     SwipeService
	events     EventService
	superlikes SuperlikesService
}

func NewMatchHandler(matches MatchService, feed FeedService, swipes SwipeService, events EventService, superlikes SuperlikesService) *MatchHandler {
	return &MatchHandler{
		matches:    matches,
		feed:       feed,
		swipes:     swipes,
		events:     events,
		superlikes: superlikes,
	}
}

func (h *MatchHandler) GetMeetupAvailability(ctx context.Context, request *matchpb.GetMeetupAvailabilityRequest) (*matchpb.GetMeetupAvailabilityResponse, error) {

	if request == nil {
		return nil, missingRequest()
	}

	availability, err := h.matches.GetMeetupAvailability(ctx, request.GetUserId(), request.GetMatchId())

	if err != nil {
		return nil, matchError(ctx, err)
	}

	if availability == nil {
		return nil, matchError(ctx, fmt.Errorf("missing meetup availability"))
	}

	return meetupAvailabilityToProto(availability), nil
}

func (h *MatchHandler) HandlePaymentNotification(ctx context.Context, request *matchpb.HandlePaymentNotificationRequest) (*matchpb.HandlePaymentNotificationResponse, error) {

	if request == nil {
		return nil, missingRequest()
	}

	notification, err := paymentNotificationFromProto(request)

	if err != nil {
		return nil, matchError(ctx, err)
	}

	if h.superlikes == nil {
		return nil, status.Error(codes.Unimplemented, "superlikes service is not configured")
	}

	if err := h.superlikes.HandlePaymentNotification(ctx, notification); err != nil {
		return nil, matchError(ctx, err)
	}

	return &matchpb.HandlePaymentNotificationResponse{}, nil
}

func (h *MatchHandler) GetSuperlikesBalance(ctx context.Context, request *matchpb.GetSuperlikesBalanceRequest) (*matchpb.GetSuperlikesBalanceResponse, error) {

	if request == nil {
		return nil, missingRequest()
	}

	if h.superlikes == nil {
		return nil, status.Error(codes.Unimplemented, "superlikes service is not configured")
	}

	balance, err := h.superlikes.GetBalance(ctx, request.GetUserId())

	if err != nil {
		return nil, matchError(ctx, err)
	}

	if balance == nil {
		return nil, matchError(ctx, fmt.Errorf("missing superlikes balance"))
	}

	return superlikesBalanceToProto(balance), nil
}

func (h *MatchHandler) GetSuperlikesPrice(ctx context.Context, request *matchpb.GetSuperlikesPriceRequest) (*matchpb.GetSuperlikesPriceResponse, error) {

	if request == nil {
		return nil, missingRequest()
	}

	if h.superlikes == nil {
		return nil, status.Error(codes.Unimplemented, "superlikes service is not configured")
	}

	price, err := h.superlikes.CalculatePrice(ctx, int(request.GetQuantity()))

	if err != nil {
		return nil, matchError(ctx, err)
	}

	if price == nil {
		return nil, matchError(ctx, fmt.Errorf("missing superlikes price"))
	}

	return superlikesPriceToProto(price), nil
}

func (h *MatchHandler) CreateSuperlikesPayment(ctx context.Context, request *matchpb.CreateSuperlikesPaymentRequest) (*matchpb.CreateSuperlikesPaymentResponse, error) {
	if request == nil {
		return nil, missingRequest()
	}

	if h.superlikes == nil {
		return nil, status.Error(codes.Unimplemented, "superlikes service is not configured")
	}

	payment, created, err := h.superlikes.CreatePayment(ctx, request.GetUserId(), createSuperlikesPaymentFromProto(request))

	if err != nil {
		return nil, matchError(ctx, err)
	}

	if payment == nil {
		return nil, matchError(ctx, fmt.Errorf("missing superlikes payment"))
	}

	return &matchpb.CreateSuperlikesPaymentResponse{Payment: superlikesPaymentToProto(payment), Created: created}, nil
}

func (h *MatchHandler) GetSuperlikesPayment(ctx context.Context, request *matchpb.GetSuperlikesPaymentRequest) (*matchpb.GetSuperlikesPaymentResponse, error) {

	if request == nil {
		return nil, missingRequest()
	}

	if h.superlikes == nil {
		return nil, status.Error(codes.Unimplemented, "superlikes service is not configured")
	}

	payment, err := h.superlikes.GetPayment(ctx, request.GetUserId(), request.GetPaymentId())

	if err != nil {
		return nil, matchError(ctx, err)
	}

	if payment == nil {
		return nil, matchError(ctx, fmt.Errorf("missing superlikes payment"))
	}

	return &matchpb.GetSuperlikesPaymentResponse{Payment: superlikesPaymentToProto(payment)}, nil
}

func missingRequest() error {
	return status.Error(codes.InvalidArgument, "missing request")
}

func (h *MatchHandler) GetMatches(ctx context.Context, request *matchpb.GetMatchesRequest) (*matchpb.GetMatchesResponse, error) {

	if request == nil {
		return nil, missingRequest()
	}

	limit := model.MatchesDefaultLimit

	if request.Limit != nil {
		limit = int(request.GetLimit())
	}

	filter := model.MatchFilter{}

	if value := request.GetFilter(); value != nil {
		filter.Name, filter.Sex = value.Name, value.Sex

		if value.AgeFrom != nil {
			age := int(value.GetAgeFrom())
			filter.AgeFrom = &age
		}

		if value.AgeTo != nil {
			age := int(value.GetAgeTo())
			filter.AgeTo = &age
		}
	}

	page, err := h.matches.GetMatches(ctx, request.GetUserId(), limit, request.Cursor, filter)

	if err != nil {
		return nil, matchError(ctx, err)
	}

	result := &matchpb.GetMatchesResponse{Items: make([]*matchpb.MatchItem, 0, len(page.Items)), Total: int64(page.Total), NextCursor: page.NextCursor}

	for _, item := range page.Items {
		result.Items = append(result.Items, matchToProto(item))
	}

	return result, nil
}

func (h *MatchHandler) GetSummary(ctx context.Context, request *matchpb.GetSummaryRequest) (*matchpb.GetSummaryResponse, error) {

	if request == nil {
		return nil, missingRequest()
	}

	result, err := h.matches.GetSummary(ctx, request.GetUserId())

	if err != nil {
		return nil, matchError(ctx, err)
	}

	return &matchpb.GetSummaryResponse{Total: int64(result.Total), NewCount: int64(result.New), HasNew: result.New > 0}, nil
}

func (h *MatchHandler) MarkSeen(ctx context.Context, request *matchpb.MarkSeenRequest) (*matchpb.MarkSeenResponse, error) {

	if request == nil {
		return nil, missingRequest()
	}

	if err := h.matches.MarkSeen(ctx, request.GetUserId(), request.GetMatchId()); err != nil {
		return nil, matchError(ctx, err)
	}

	return &matchpb.MarkSeenResponse{}, nil
}

func (h *MatchHandler) GetNextFeed(ctx context.Context, request *matchpb.GetNextFeedRequest) (*matchpb.GetNextFeedResponse, error) {

	if request == nil {
		return nil, missingRequest()
	}

	limit := 10

	if request.Limit != nil {
		limit = int(request.GetLimit())
	}

	page, err := h.feed.GetNextFeed(ctx, request.GetUserId(), limit, request.Cursor)

	if err != nil {
		return nil, matchError(ctx, err)
	}

	result := &matchpb.GetNextFeedResponse{Items: make([]*matchpb.FeedItem, 0, len(page.Items)), NextCursor: page.NextCursor}

	for _, item := range page.Items {
		result.Items = append(result.Items, feedItemToProto(item))
	}

	return result, nil
}

func (h *MatchHandler) GetMatchedProfile(ctx context.Context, request *matchpb.GetMatchedProfileRequest) (*matchpb.GetMatchedProfileResponse, error) {

	if request == nil {
		return nil, missingRequest()
	}

	result, err := h.matches.GetMatchedProfile(ctx, request.GetUserId(), request.GetTargetUserId())

	if err != nil {
		return nil, matchError(ctx, err)
	}

	return &matchpb.GetMatchedProfileResponse{MatchId: result.MatchID, Item: feedItemToProto(result.Item)}, nil
}

func (h *MatchHandler) Swipe(ctx context.Context, request *matchpb.SwipeRequest) (*matchpb.SwipeResponse, error) {

	if request == nil {
		return nil, missingRequest()
	}

	action := model.SwipeAction("")

	switch request.GetAction() {
	case matchpb.SwipeAction_SWIPE_ACTION_LIKE:
		action = model.SwipeLike
	case matchpb.SwipeAction_SWIPE_ACTION_DISLIKE:
		action = model.SwipeDislike
	case matchpb.SwipeAction_SWIPE_ACTION_SUPER_LIKE:
		action = model.SwipeSuperLike
	default:
		return nil, matchError(ctx, model.ErrInvalidSwipe)
	}

	result, err := h.swipes.Swipe(ctx, &model.Swipe{AuthorID: request.GetUserId(), TargetID: request.GetTargetUserId(), Action: action, IdempotencyKey: request.GetIdempotencyKey()})

	if err != nil {
		return nil, matchError(ctx, err)
	}

	if result == nil {
		return nil, matchError(ctx, fmt.Errorf("missing swipe result"))
	}

	return swipeResultToProto(result), nil
}

func (h *MatchHandler) SearchEventsByCity(ctx context.Context, request *matchpb.SearchEventsByCityRequest) (*matchpb.SearchEventsByCityResponse, error) {

	if request == nil {
		return nil, missingRequest()
	}

	result, created, err := h.events.SearchEventsByCity(ctx, request.GetUserId(), request.GetMatchId(), request.GetCity())

	if err != nil {
		return nil, matchError(ctx, err)
	}

	return &matchpb.SearchEventsByCityResponse{State: searchStateToProto(result), Created: created}, nil
}

func parseSearchID(value string) (uuid.UUID, error) {

	id, err := uuid.Parse(value)

	if err != nil || id == uuid.Nil {
		return uuid.Nil, status.Error(codes.InvalidArgument, "invalid search_id")
	}

	return id, nil
}

func (h *MatchHandler) GetSearchEvents(ctx context.Context, request *matchpb.GetSearchEventsRequest) (*matchpb.GetSearchEventsResponse, error) {

	if request == nil {
		return nil, missingRequest()
	}

	searchID, err := parseSearchID(request.GetSearchId())

	if err != nil {
		return nil, err
	}

	result, err := h.events.GetSearchEvents(ctx, request.GetUserId(), request.GetMatchId(), searchID)

	if err != nil {
		return nil, matchError(ctx, err)
	}

	return &matchpb.GetSearchEventsResponse{State: searchStateToProto(result)}, nil
}

func (h *MatchHandler) SubmitResults(ctx context.Context, request *matchpb.SubmitResultsRequest) (*matchpb.SubmitResultsResponse, error) {

	if request == nil {
		return nil, missingRequest()
	}

	searchID, err := parseSearchID(request.GetSearchId())

	if err != nil {
		return nil, err
	}

	result, err := h.events.SubmitResults(ctx, request.GetUserId(), request.GetMatchId(), searchID, request.GetLikedEventIds())

	if err != nil {
		return nil, matchError(ctx, err)
	}

	if result == nil {
		return nil, matchError(ctx, fmt.Errorf("missing search result"))
	}

	return &matchpb.SubmitResultsResponse{State: searchStateToProto(result)}, nil
}

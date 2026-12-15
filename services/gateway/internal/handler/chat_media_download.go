package handler

import (
	"fmt"
	"net/http"
	"net/url"
)

// GetMedia проверяет доступ через Chat Service и потоково отдаёт объект MinIO.
func (h *ChatHTTPHandler) GetMedia(w http.ResponseWriter, r *http.Request, userID int64) {

	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")

	chatID, ok := readChatPathID(w, r, "chat_id")
	if !ok {
		return
	}
	messageID, ok := readChatPathID(w, r, "message_id")
	if !ok {
		return
	}

	downloadURL, err := h.svc.GetMedia(r.Context(), userID, chatID, messageID)

	if err != nil {
		writeChatServiceError(r.Context(), w, "get chat media URL", err, true)
		return
	}

	target, err := url.Parse(downloadURL)

	if err != nil || target.Host == "" || target.User != nil || target.Scheme != "http" && target.Scheme != "https" {
		writeChatServiceError(r.Context(), w, "get chat media URL", fmt.Errorf("proto: invalid download_url"), true)
		return
	}

	request, err := http.NewRequestWithContext(r.Context(), http.MethodGet, target.String(), nil)

	if err != nil {
		writeChatServiceError(r.Context(), w, "create media request", err, true)
		return
	}

	request.Header.Set("Accept-Encoding", "identity")

	response, err := h.mediaClient.Do(request)

	if err != nil {
		writeChatServiceError(r.Context(), w, "download chat media", err, true)
		return
	}
	defer response.Body.Close()

	writeChatMediaResponse(r.Context(), w, response)

}

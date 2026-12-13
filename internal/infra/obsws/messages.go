package obsws

import "encoding/json"

// Op codes (obs-websocket v5).
const (
	opHello         = 0
	opIdentify      = 1
	opIdentified    = 2
	opReidentify    = 3
	opEvent         = 5
	opRequest       = 6
	opResponse      = 7
	opRequestBatch  = 8
	opBatchResponse = 9
)

// Subprotocol is the JSON encoding of obs-websocket.
const Subprotocol = "obswebsocket.json"

type envelope struct {
	Op int             `json:"op"`
	D  json.RawMessage `json:"d"`
}

type hello struct {
	OBSWebSocketVersion string `json:"obsWebSocketVersion"`
	RPCVersion          int    `json:"rpcVersion"`
	Authentication      *struct {
		Challenge string `json:"challenge"`
		Salt      string `json:"salt"`
	} `json:"authentication"`
}

type identify struct {
	RPCVersion         int    `json:"rpcVersion"`
	Authentication     string `json:"authentication,omitempty"`
	EventSubscriptions uint32 `json:"eventSubscriptions"`
}

type request struct {
	RequestType string         `json:"requestType"`
	RequestID   string         `json:"requestId"`
	RequestData map[string]any `json:"requestData,omitempty"`
}

type response struct {
	RequestType   string `json:"requestType"`
	RequestID     string `json:"requestId"`
	RequestStatus struct {
		Result  bool   `json:"result"`
		Code    int    `json:"code"`
		Comment string `json:"comment"`
	} `json:"requestStatus"`
	ResponseData json.RawMessage `json:"responseData"`
}

type event struct {
	EventType string          `json:"eventType"`
	EventData json.RawMessage `json:"eventData"`
}

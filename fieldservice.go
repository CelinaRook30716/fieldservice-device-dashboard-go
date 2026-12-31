package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"time"
)

type DeviceUpdate struct {
	DeviceID  string `json:"device_id"`
	Status    string `json:"status"`
	WorkOrder string `json:"work_order"`
}

type DispatchDecision struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}

func decideDispatch(update DeviceUpdate) DispatchDecision {
	if update.Status == "offline" {
		return DispatchDecision{Status: "follow_up", Reason: "device is offline"}
	}
	return DispatchDecision{Status: "monitor", Reason: "device is reporting"}
}

type apiEnvelope struct {
	OK       bool            `json:"ok"`
	Data     json.RawMessage `json:"data"`
	Error    json.RawMessage `json:"error"`
	Metadata json.RawMessage `json:"metadata"`
}

type InfraiClient struct {
	baseURL         string
	key             string
	realtimeChannel string
	http            *http.Client
}

func NewInfraiClient() (*InfraiClient, error) {
	key := os.Getenv("INFRAI_API_KEY")
	if key == "" {
		return nil, errors.New("INFRAI_API_KEY is required")
	}
	channel := os.Getenv("INFRAI_REALTIME_CHANNEL")
	if channel == "" {
		return nil, errors.New("INFRAI_REALTIME_CHANNEL is required")
	}
	return &InfraiClient{baseURL: "https://api.infrai.cc", key: key, realtimeChannel: channel, http: &http.Client{Timeout: 10 * time.Second}}, nil
}

func (c *InfraiClient) request(ctx context.Context, method, path string, body any, out any) error {
	var payload []byte
	if body == nil {
		payload = nil
	} else {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}
	for attempt := 0; attempt < 3; attempt++ {
		req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+c.key)
		req.Header.Set("Content-Type", "application/json")
		res, err := c.http.Do(req)
		if err != nil {
			return err
		}
		var env apiEnvelope
		decodeErr := json.NewDecoder(res.Body).Decode(&env)
		res.Body.Close()
		if decodeErr != nil {
			return decodeErr
		}
		if !env.OK {
			if res.StatusCode == http.StatusTooManyRequests && attempt < 2 {
				delay := time.Duration(1<<attempt) * 200 * time.Millisecond
				if seconds, parseErr := strconv.Atoi(res.Header.Get("Retry-After")); parseErr == nil {
					delay = time.Duration(seconds) * time.Second
				}
				time.Sleep(delay)
				continue
			}
			return fmt.Errorf("infrai request rejected (%d): %s", res.StatusCode, string(env.Error))
		}
		if out != nil {
			return json.Unmarshal(env.Data, out)
		}
		return nil
	}
	return errors.New("request retry budget exhausted")
}

func (c *InfraiClient) publishStatus(ctx context.Context, update DeviceUpdate, accountID string) error {
	// realtime.publish carries the device event to the dashboard channel.
	data, err := json.Marshal(update)
	if err != nil {
		return err
	}
	return c.request(ctx, http.MethodPost, "/v1/realtime/publish", map[string]any{
		"channel": c.realtimeChannel, "event": "device.status", "data": json.RawMessage(data), "account_id": accountID,
	}, nil)
}

func (c *InfraiClient) reportMetric(ctx context.Context, update DeviceUpdate) error {
	value := 0.0
	if update.Status != "offline" {
		value = 1
	}
	return c.request(ctx, http.MethodPost, "/v1/metrics/report", map[string]any{
		"name":  "field_service.device_status",
		"value": value,
		"type":  "gauge",
		"tags":  map[string]string{"device_id": update.DeviceID, "work_order": update.WorkOrder, "status": update.Status},
	}, nil)
}

func handleStatus(client *InfraiClient, accountID string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var update DeviceUpdate
		if err := json.NewDecoder(r.Body).Decode(&update); err != nil {
			http.Error(w, "invalid device update", http.StatusBadRequest)
			return
		}
		decision := decideDispatch(update)
		ctx := r.Context()
		if err := client.publishStatus(ctx, update, accountID); err != nil {
			http.Error(w, "failed to publish status: "+err.Error(), http.StatusBadGateway)
			return
		}
		if err := client.reportMetric(ctx, update); err != nil {
			http.Error(w, "failed to report metric: "+err.Error(), http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(decision)
	}
}

func main() {
	client, err := NewInfraiClient()
	if err != nil {
		fmt.Println(err)
		return
	}
	http.HandleFunc("/device-status", handleStatus(client, os.Getenv("INFRAI_ACCOUNT_ID")))
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	fmt.Println("field-service dashboard listening on :" + port)
	if err := http.ListenAndServe(":"+port, nil); err != nil {
		fmt.Println(err)
	}
}

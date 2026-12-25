package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/google/uuid"
	"github.com/open-dingtalk/dingtalk-stream-sdk-go/card"
	"github.com/open-dingtalk/dingtalk-stream-sdk-go/chatbot"
	"github.com/open-dingtalk/dingtalk-stream-sdk-go/payload"
	"github.com/open-dingtalk/dingtalk-stream-sdk-go/utils"
)

// 复用官方 Stream 帧、订阅和回执类型；套接字复用本站安全拨号与容量控制。
func (p *PrivateIM) dingEndpoint(ctx context.Context) (string, error) {
	sub := []*payload.SubscriptionModel{{Type: "CALLBACK", Topic: payload.BotMessageCallbackTopic}}
	if p.Channel.Settings["im_cards"] == "true" {
		sub = append(sub, &payload.SubscriptionModel{Type: "CALLBACK", Topic: payload.CardInstanceCallbackTopic})
	}
	body, _ := json.Marshal(payload.ConnectionEndpointRequest{ClientId: p.Channel.Settings["app_id"], ClientSecret: p.secret["app_secret"], UserAgent: "IKUN2api/1", Subscriptions: sub})
	v, e := p.sender.call(ctx, http.MethodPost, utils.DefaultOpenApiHost+utils.GetConnectionEndpointAPIUrl, nil, body, "webhook", false)
	var endpoint payload.ConnectionEndpointResponse
	if e != nil || json.Unmarshal([]byte(v.Raw), &endpoint) != nil || endpoint.Valid() != nil {
		return "", errIM
	}
	u, e := url.Parse(endpoint.Endpoint)
	if e != nil {
		return "", errIM
	}
	q := u.Query()
	q.Set("ticket", endpoint.Ticket)
	u.RawQuery = q.Encode()
	return u.String(), nil
}
func (p *PrivateIM) dingFrame(ctx context.Context, data []byte) *payload.DataFrameResponse {
	f, e := payload.DecodeDataFrame(data)
	if e != nil || f == nil || f.GetMessageId() == "" {
		return nil
	}
	ack := payload.NewDataFrameAckPong(f.GetMessageId())
	if f.Type == "SYSTEM" {
		if f.GetTopic() == "disconnect" {
			return nil
		}
		ack.Data = f.Data
		return ack
	}
	ack.Data = "{}"
	if f.Type != "CALLBACK" {
		return ack
	}
	s := p.Channel.Settings
	switch f.GetTopic() {
	case payload.BotMessageCallbackTopic:
		var b struct {
			chatbot.BotCallbackDataModel
			RobotCode string `json:"robotCode"`
		}
		if json.Unmarshal([]byte(f.Data), &b) != nil || b.Msgtype != "text" || b.ConversationType != "1" || b.ChatbotCorpId != s["tenant_id"] ||
			b.SenderCorpId != s["tenant_id"] || b.RobotCode != s["robot_code"] || b.SenderId == b.ChatbotUserId {
			return ack
		}
		e = p.receive(ctx, IMEvent{ID: b.MsgId, Created: b.CreateAt, Sender: b.SenderStaffId, Chat: b.ConversationId, Text: b.Text.Content})
	case payload.CardInstanceCallbackTopic:
		var b card.CardRequest
		if s["im_cards"] != "true" || json.Unmarshal([]byte(f.Data), &b) != nil || b.CorpId != s["tenant_id"] || !strings.EqualFold(b.SpaceType, "IM_ROBOT") ||
			b.UserIdType != 1 || b.OutTrackId == "" || (b.SpaceId != b.UserId && b.SpaceId != "dtv1.card//im_robot."+b.UserId) || json.Unmarshal([]byte(b.Content), &b.CardActionData) != nil {
			return ack
		}
		d := b.CardActionData.CardPrivateData
		key, _ := d.Params["action"].(string)
		if len(d.ActionIdList) != 1 || d.ActionIdList[0] != "confirm" || key == "" || len(d.Params) != 1 {
			return ack
		}
		e = p.receive(ctx, IMEvent{ID: f.GetMessageId(), Created: f.GetTimestamp(), Sender: b.UserId, Chat: b.UserId, Action: key, Message: b.OutTrackId})
		ack.Data = `{"response":{}}`
	}
	if e != nil {
		ack.Code = 500
		ack.Message = "busy"
	}
	return ack
}

func (p *PrivateIM) dingCard(ctx context.Context, uid string, m IMPost) (Result, error) {
	s := p.Channel.Settings
	token, e := p.sender.accessToken(ctx, p.Channel, p.credentials())
	if e != nil {
		return Result{}, e
	}
	track := uuid.NewString()
	raw, _ := json.Marshal(map[string]any{
		"callbackType": "STREAM", "cardTemplateId": s["card_template"], "outTrackId": track, "userIdType": 1,
		"openSpaceId": "dtv1.card//im_robot." + uid, "imRobotOpenDeliverModel": map[string]string{"robotCode": s["robot_code"], "spaceType": "IM_ROBOT"},
		"imRobotOpenSpaceModel": map[string]bool{"supportForward": false},
		"cardData":              map[string]any{"cardParamMap": map[string]string{"title": m.Title, "body": m.Body, "button": m.Button, "action": m.Action, "url": m.URL}},
	})
	data, e := p.sender.call(ctx, http.MethodPost, utils.DefaultOpenApiHost+"/v1.0/card/instances/createAndDeliver", map[string]string{"x-acs-dingtalk-access-token": token}, raw, "webhook", false)
	if e != nil {
		return Result{}, e
	}
	if !data.Get("success").Bool() || data.Get("result.outTrackId").String() != track || !data.Get("result.deliverResults.0.success").Bool() {
		return Result{}, &Failure{Class: "uncertain", Uncertain: true}
	}
	return Result{track}, nil
}

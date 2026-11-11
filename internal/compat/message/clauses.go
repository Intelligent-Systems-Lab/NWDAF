package message

import (
	"encoding/json"
	"fmt"
	"time"
)

// The single-message clauses of TS 29.520 that the Release 18 OpenAPI does
// not express. A clause that needs the state of a resource, such as whether
// "roundInd" is the expected round (C-02), or the negotiated features, belongs
// to the backend that owns the resource (D10).

// onEventDetection is the notifMethod that applies when "eventReq" or its
// "notifMethod" is omitted (TS 29.523 table 5.6.2.4-1). Go uses it only to
// decide the clauses; the message is forwarded as received.
const onEventDetection = "ON_EVENT_DETECTION"

// mlEventNotif is MLEventNotif (TS 29.520 table 5.4.6.2.6-1).
type mlEventNotif struct {
	AddModelInfo    json.RawMessage `json:"addModelInfo"`
	ValidityPeriod  json.RawMessage `json:"validityPeriod"`
	SpatialValidity json.RawMessage `json:"spatialValidity"`
}

// trainingNotif is NwdafMLModelTrainNotif (TS 29.520 table 5.5.6.2.8-1).
type trainingNotif struct {
	DelayEventNotif json.RawMessage `json:"delayEventNotif"`
	MLModelInfos    []mlEventNotif  `json:"mLModelInfos"`
	TermTrainReq    json.RawMessage `json:"termTrainReq"`
}

// trainingSubscription is NwdafMLModelTrainSubsc (TS 29.520 table
// 5.5.6.2.2-1) and, for the members it shares, NwdafMLModelTrainSubscPatch
// (table 5.5.6.2.3-1).
type trainingSubscription struct {
	EventReq struct {
		NotifMethod string `json:"notifMethod"`
	} `json:"eventReq"`
	MLTrainRepInfo json.RawMessage `json:"mLTrainRepInfo"`
	MLEventSubscs  []struct {
		ModelInterInfo json.RawMessage `json:"modelInterInfo"`
	} `json:"mLEventSubscs"`
	MLPreFlag         bool `json:"mLPreFlag"`
	MLModelTrainInfos []struct {
		DataAvReq json.RawMessage `json:"dataAvReq"`
		TimeAvReq json.RawMessage `json:"timeAvReq"`
	} `json:"mLModelTrainInfos"`
	MLModelInfos []mlEventNotif `json:"mLModelInfos"`
	ImmReport    *trainingNotif `json:"immReport"`
}

// namedMember is a member of a decoded object with its name.
type namedMember struct {
	name  string
	value json.RawMessage
}

// decode decodes body, which the schema has accepted, into a value of T.
func decode[T any](body []byte) (T, bool) {
	var value T
	return value, json.Unmarshal(body, &value) == nil
}

// trainingNotification: at least one of "delayEventNotif", "mLModelInfos"
// and "termTrainReq"; "delayEventNotif" excludes the other two (TS 29.520
// table 5.5.6.2.8-1 NOTE 1). Candidate members such as "flTopologyReport" do
// not count (D19).
func trainingNotification(body []byte) []Violation {
	notif, ok := decode[trainingNotif](body)
	if !ok {
		return nil
	}
	return notif.violations("")
}

func (n *trainingNotif) violations(at string) []Violation {
	delay := len(n.DelayEventNotif) > 0
	models := len(n.MLModelInfos) > 0
	termination := len(n.TermTrainReq) > 0
	var violations []Violation
	if !delay && !models && !termination {
		violations = append(violations, Violation{
			Param:   at,
			Reason:  "requires one of delayEventNotif, mLModelInfos or termTrainReq (TS 29.520 table 5.5.6.2.8-1 NOTE 1)",
			Missing: true,
		})
	}
	if delay && (models || termination) {
		violations = append(violations, Violation{
			Param:  at + "/delayEventNotif",
			Reason: "excludes mLModelInfos and termTrainReq (TS 29.520 table 5.5.6.2.8-1 NOTE 1)",
		})
	}
	return append(violations, modelInfos(at+"/mLModelInfos", n.MLModelInfos)...)
}

// modelInfos: an MLEventNotif with "addModelInfo" has neither
// "validityPeriod" nor "spatialValidity" (TS 29.520 table 5.4.6.2.6-1 NOTE 1).
func modelInfos(at string, infos []mlEventNotif) []Violation {
	var violations []Violation
	for i, info := range infos {
		if len(info.AddModelInfo) == 0 {
			continue
		}
		for _, member := range []namedMember{
			{"validityPeriod", info.ValidityPeriod}, {"spatialValidity", info.SpatialValidity},
		} {
			if len(member.value) > 0 {
				violations = append(violations, Violation{
					Param:  fmt.Sprintf("%s/%d/%s", at, i, member.name),
					Reason: "is not allowed with addModelInfo (TS 29.520 table 5.4.6.2.6-1 NOTE 1)",
				})
			}
		}
	}
	return violations
}

// trainingSubscriptionResource checks a training subscription that a request
// creates or replaces, or that a response returns.
func trainingSubscriptionResource(body []byte) []Violation {
	subscription, ok := decode[trainingSubscription](body)
	if !ok {
		return nil
	}
	var violations []Violation
	if subscription.MLTrainRepInfo != nil && subscription.notifMethod() != onEventDetection {
		violations = append(violations, Violation{
			Param:  "/mLTrainRepInfo",
			Reason: "requires the notifMethod ON_EVENT_DETECTION (TS 29.520 table 5.5.6.2.2-1)",
		})
	}
	for i, event := range subscription.MLEventSubscs {
		if len(event.ModelInterInfo) == 0 {
			violations = append(violations, Violation{
				Param:   fmt.Sprintf("/mLEventSubscs/%d/modelInterInfo", i),
				Reason:  "is mandatory in a training subscription (TS 29.520 table 5.5.6.2.2-1)",
				Missing: true,
			})
		}
	}
	violations = append(violations, subscription.preparation()...)
	violations = append(violations, modelInfos("/mLModelInfos", subscription.MLModelInfos)...)
	if subscription.ImmReport != nil {
		violations = append(violations, subscription.ImmReport.violations("/immReport")...)
	}
	return violations
}

// trainingSubscriptionRequest: "immReport" is only in the response of a
// subscription creation or update (TS 29.520 table 5.5.6.2.2-1).
func trainingSubscriptionRequest(body []byte) []Violation {
	subscription, ok := decode[trainingSubscription](body)
	if !ok || subscription.ImmReport == nil {
		return nil
	}
	return []Violation{{Param: "/immReport", Reason: "is only in a response (TS 29.520 table 5.5.6.2.2-1)"}}
}

// trainingSubscriptionPatch checks a merge patch: an omitted member keeps the
// value of the resource, so only a "notifMethod" in the patch decides
// "mLTrainRepInfo" (RFC 7396).
func trainingSubscriptionPatch(body []byte) []Violation {
	patch, ok := decode[trainingSubscription](body)
	if !ok {
		return nil
	}
	var violations []Violation
	method := patch.EventReq.NotifMethod
	if patch.MLTrainRepInfo != nil && method != "" && method != onEventDetection {
		violations = append(violations, Violation{
			Param:  "/mLTrainRepInfo",
			Reason: "requires the notifMethod ON_EVENT_DETECTION (TS 29.520 table 5.5.6.2.3-1)",
		})
	}
	violations = append(violations, patch.preparation()...)
	return append(violations, modelInfos("/mLModelInfos", patch.MLModelInfos)...)
}

func (s *trainingSubscription) notifMethod() string {
	if s.EventReq.NotifMethod == "" {
		return onEventDetection
	}
	return s.EventReq.NotifMethod
}

// preparation: with "mLPreFlag" true, each MLModelTrainInfo has "dataAvReq"
// and "timeAvReq" (TS 29.520 table 5.5.6.2.5-1).
func (s *trainingSubscription) preparation() []Violation {
	if !s.MLPreFlag {
		return nil
	}
	var violations []Violation
	for i, info := range s.MLModelTrainInfos {
		for _, member := range []namedMember{{"dataAvReq", info.DataAvReq}, {"timeAvReq", info.TimeAvReq}} {
			if len(member.value) == 0 {
				violations = append(violations, Violation{
					Param:   fmt.Sprintf("/mLModelTrainInfos/%d/%s", i, member.name),
					Reason:  "is mandatory when mLPreFlag is true (TS 29.520 table 5.5.6.2.5-1)",
					Missing: true,
				})
			}
		}
	}
	return violations
}

// provisionSubscription checks the ML model information of a provision
// subscription.
func provisionSubscription(body []byte) []Violation {
	subscription, ok := decode[struct {
		MLEventNotifs []mlEventNotif `json:"mLEventNotifs"`
	}](body)
	if !ok {
		return nil
	}
	return modelInfos("/mLEventNotifs", subscription.MLEventNotifs)
}

// provisionNotifications checks the ML model information of provision
// notifications.
func provisionNotifications(body []byte) []Violation {
	notifications, ok := decode[[]struct {
		EventNotifs []mlEventNotif `json:"eventNotifs"`
	}](body)
	if !ok {
		return nil
	}
	var violations []Violation
	for i, notification := range notifications {
		violations = append(violations, modelInfos(fmt.Sprintf("/%d/eventNotifs", i), notification.EventNotifs)...)
	}
	return violations
}

// accuracyInfo is MLModelAccuracyInfo (TS 29.520 table 5.6.6.2.5-1).
type accuracyInfo struct {
	AdrfID    json.RawMessage `json:"adrfId"`
	AdrfSetID json.RawMessage `json:"adrfSetId"`
}

// accuracyInfos: "adrfId" and "adrfSetId" are mutually exclusive (TS 29.520
// table 5.6.6.2.5-1 NOTE).
func accuracyInfos(at string, infos []accuracyInfo) []Violation {
	var violations []Violation
	for i, info := range infos {
		if len(info.AdrfID) > 0 && len(info.AdrfSetID) > 0 {
			violations = append(violations, Violation{
				Param:  fmt.Sprintf("%s/%d/adrfSetId", at, i),
				Reason: "excludes adrfId (TS 29.520 table 5.6.6.2.5-1 NOTE)",
			})
		}
	}
	return violations
}

func monitorNotification(body []byte) []Violation {
	notify, ok := decode[struct {
		ModelAccuInfos []accuracyInfo `json:"modelAccuInfos"`
	}](body)
	if !ok {
		return nil
	}
	return accuracyInfos("/modelAccuInfos", notify.ModelAccuInfos)
}

func monitorSubscription(body []byte) []Violation {
	subscription, ok := decode[struct {
		ImmReport struct {
			ModelAccuInfos []accuracyInfo `json:"modelAccuInfos"`
		} `json:"immReport"`
	}](body)
	if !ok {
		return nil
	}
	return accuracyInfos("/immReport/modelAccuInfos", subscription.ImmReport.ModelAccuInfos)
}

// eventsSubscriptionRequest: "evtReq" is supplied in the requests that create
// or update a subscription (TS 29.520 table 5.1.6.2.2-1).
func eventsSubscriptionRequest(body []byte) []Violation {
	subscription, ok := decode[struct {
		EvtReq json.RawMessage `json:"evtReq"`
	}](body)
	if !ok || subscription.EvtReq != nil {
		return nil
	}
	return []Violation{{
		Param:   "/evtReq",
		Reason:  "is mandatory in a request that creates or updates a subscription (TS 29.520 table 5.1.6.2.2-1)",
		Missing: true,
	}}
}

// eventNotification is EventNotification (TS 29.520 table 5.1.6.2.5-1).
type eventNotification struct {
	Start  string `json:"start"`
	Expiry string `json:"expiry"`
}

// eventNotifications: "expiry" is not earlier than "start" (TS 29.520 table
// 5.1.6.2.5-1 NOTE 1).
func eventNotifications(at string, notifications []eventNotification) []Violation {
	var violations []Violation
	for i, notification := range notifications {
		start, startErr := time.Parse(time.RFC3339, notification.Start)
		expiry, expiryErr := time.Parse(time.RFC3339, notification.Expiry)
		if startErr == nil && expiryErr == nil && expiry.Before(start) {
			violations = append(violations, Violation{
				Param:  fmt.Sprintf("%s/%d/expiry", at, i),
				Reason: "is earlier than start (TS 29.520 table 5.1.6.2.5-1 NOTE 1)",
			})
		}
	}
	return violations
}

func eventsSubscription(body []byte) []Violation {
	subscription, ok := decode[struct {
		EventNotifications []eventNotification `json:"eventNotifications"`
	}](body)
	if !ok {
		return nil
	}
	return eventNotifications("/eventNotifications", subscription.EventNotifications)
}

func eventsNotifications(body []byte) []Violation {
	notifications, ok := decode[[]struct {
		EventNotifications []eventNotification `json:"eventNotifications"`
	}](body)
	if !ok {
		return nil
	}
	var violations []Violation
	for i, notification := range notifications {
		violations = append(violations,
			eventNotifications(fmt.Sprintf("/%d/eventNotifications", i), notification.EventNotifications)...)
	}
	return violations
}

// suppliedFeatures: the member with the supported features "shall be
// supplied" in the POST request that creates a subscription and in the
// NWDAF's reply to it (TS 29.520 tables 5.1.6.2.2-1, 5.4.6.2.2-1 and
// 5.5.6.2.2-1). An update does not need it.
func suppliedFeatures(member, table string) clause {
	return func(body []byte) []Violation {
		object, ok := decode[map[string]json.RawMessage](body)
		if !ok {
			return nil
		}
		if _, present := object[member]; present {
			return nil
		}
		return []Violation{{
			Param:   "/" + member,
			Reason:  "is mandatory in the creation of a subscription and its reply (TS 29.520 table " + table + ")",
			Missing: true,
		}}
	}
}

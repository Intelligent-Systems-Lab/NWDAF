package mlmodeltraining

import (
	"math/big"
)

const (
	HierarchicalFLOrchestrationFeature = 3
	HierarchicalFLOrchestrationMask    = "4"
	CandidateTopologyMaxDepth          = 16
	CandidateTopologyMaxNodes          = 1024
)

type FlTopologyNode struct {
	NFInstanceID          string           `json:"nfInstanceId"`
	Enabled               *bool            `json:"enabled,omitempty"`
	Priority              *int64           `json:"priority,omitempty"`
	Policy                *FlPolicy        `json:"policy,omitempty"`
	Strategy              *FlStrategy      `json:"strategy,omitempty"`
	ReportAfter           *FlReportAfter   `json:"reportAfter,omitempty"`
	RetainedResultRequest *bool            `json:"retainedResultReq,omitempty"`
	Children              []FlTopologyNode `json:"children,omitempty"`
}

type FlPolicy struct {
	AllowAdditionalCandidates   *bool    `json:"allowAdditionalCandidates,omitempty"`
	AdditionalCandidatePriority *int64   `json:"additionalCandidatePriority,omitempty"`
	SelectionMethod             string   `json:"selectionMethod,omitempty"`
	MinimumAvailableNodes       *int64   `json:"minAvailableNodes,omitempty"`
	FractionTrain               *float64 `json:"fractionTrain,omitempty"`
	MinimumTrainNodes           *int64   `json:"minTrainNodes,omitempty"`
	AcceptFailures              *bool    `json:"acceptFailures,omitempty"`
	MinimumCompletionRate       *float64 `json:"minCompletionRate,omitempty"`
}

type FlStrategy struct {
	Method           string             `json:"method"`
	Aggregation      string             `json:"aggregation"`
	MethodParameters *FedProxParameters `json:"methodParameters"`
}

type FedProxParameters struct {
	ProximalMu *float64 `json:"proximalMu"`
}

type FlReportAfter struct {
	Count int64  `json:"count"`
	Unit  string `json:"unit"`
}

type FlTopologyReport struct {
	NFInstanceID string                 `json:"nfInstanceId"`
	Policy       *FlPolicy              `json:"policy,omitempty"`
	Strategy     *FlStrategy            `json:"strategy,omitempty"`
	ReportAfter  *FlReportAfter         `json:"reportAfter,omitempty"`
	Children     []FlTopologyReportNode `json:"children,omitempty"`
}

type FlTopologyReportNode struct {
	NFInstanceID    string                 `json:"nfInstanceId"`
	Status          string                 `json:"status"`
	StatusTimestamp string                 `json:"statusTimestamp"`
	StatusCause     string                 `json:"statusCause,omitempty"`
	Policy          *FlPolicy              `json:"policy,omitempty"`
	Strategy        *FlStrategy            `json:"strategy,omitempty"`
	ReportAfter     *FlReportAfter         `json:"reportAfter,omitempty"`
	Children        []FlTopologyReportNode `json:"children,omitempty"`
}

func HasCandidateNotificationFields(value *NwdafMLModelTrainNotif) bool {
	return value != nil && (value.FLTopologyReport != nil || value.RetainedResultStatus != "")
}

func boolValue(value *bool) bool {
	return value != nil && *value
}

func parseSupportedFeatures(mask string) (*big.Int, bool) {
	if mask == "" {
		return new(big.Int), true
	}
	for _, value := range mask {
		if (value < '0' || value > '9') &&
			(value < 'a' || value > 'f') &&
			(value < 'A' || value > 'F') {
			return nil, false
		}
	}
	value := new(big.Int)
	_, ok := value.SetString(mask, 16)
	return value, ok
}

package factory

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/free5gc/openapi/models"
)

var (
	mccPattern = regexp.MustCompile(`^[0-9]{3}$`)
	mncPattern = regexp.MustCompile(`^[0-9]{2,3}$`)
	tacPattern = regexp.MustCompile(`^(?:[0-9A-Fa-f]{4}|[0-9A-Fa-f]{6})$`)
	sdPattern  = regexp.MustCompile(`^[0-9A-Fa-f]{6}$`)
)

// NwdafInfoConfig mirrors the Release 18 NwdafInfo wire property names used
// by NF registration. It is configuration input, not a second capability
// model; internal/context converts it to the Release 18 profile type.
type NwdafInfoConfig struct {
	NwdafEvents     []models.NwdafEvent     `yaml:"nwdafEvents,omitempty"`
	MLAnalyticsList []MLAnalyticsInfoConfig `yaml:"mlAnalyticsList,omitempty"`
}

type MLAnalyticsInfoConfig struct {
	MLAnalyticsIDs              []models.NwdafEvent            `yaml:"mlAnalyticsIds,omitempty"`
	SNSSAIList                  []models.Snssai                `yaml:"snssaiList,omitempty"`
	TrackingAreaList            []models.Tai                   `yaml:"trackingAreaList,omitempty"`
	MLModelInteroperabilityInfo *MLModelInteroperabilityConfig `yaml:"mlModelInterInfo,omitempty"`
	FLCapabilityType            string                         `yaml:"flCapabilityType,omitempty"`
	FLTimeInterval              *models.TimeWindow             `yaml:"flTimeInterval,omitempty"`
	NFTypeList                  []models.NrfNfManagementNfType `yaml:"nfTypeList,omitempty"`
	NFSetIDList                 []string                       `yaml:"nfSetIdList,omitempty"`
}

type MLModelInteroperabilityConfig struct {
	VendorList []string `yaml:"vendorList,omitempty"`
}

func (c *NwdafInfoConfig) normalizeAndValidate() error {
	errs := []error{c.normalizeEvents()}

	seenEntries := make(map[string]struct{}, len(c.MLAnalyticsList))
	for index := range c.MLAnalyticsList {
		entry := &c.MLAnalyticsList[index]
		if err := entry.normalizeAndValidate(); err != nil {
			errs = append(errs, fmt.Errorf("nwdafInfo.mlAnalyticsList[%d]: %w", index, err))
			continue
		}
		canonical, err := json.Marshal(entry)
		if err != nil {
			errs = append(errs, fmt.Errorf("nwdafInfo.mlAnalyticsList[%d]: encode normalized entry: %w", index, err))
			continue
		}
		if _, duplicate := seenEntries[string(canonical)]; duplicate {
			errs = append(errs, fmt.Errorf("nwdafInfo.mlAnalyticsList[%d] duplicates an equivalent entry", index))
			continue
		}
		seenEntries[string(canonical)] = struct{}{}
	}

	if c.MLAnalyticsList != nil && len(c.MLAnalyticsList) == 0 {
		errs = append(errs, errors.New("nwdafInfo.mlAnalyticsList must contain at least one entry when present"))
	}
	return errors.Join(errs...)
}

func (c *NwdafInfoConfig) normalizeEvents() error {
	if c.NwdafEvents == nil {
		return nil
	}
	if len(c.NwdafEvents) == 0 {
		return errors.New("nwdafInfo.nwdafEvents must contain at least one entry when present")
	}
	var errs []error
	normalized := make([]models.NwdafEvent, 0, len(c.NwdafEvents))
	for index, event := range c.NwdafEvents {
		value := models.NwdafEvent(strings.TrimSpace(string(event)))
		if value != models.NwdafEvent_UE_COMMUNICATION {
			errs = append(errs, fmt.Errorf(
				"nwdafInfo.nwdafEvents[%d] %q is not supported by the current runtime",
				index,
				event,
			))
			continue
		}
		if !slices.Contains(normalized, value) {
			normalized = append(normalized, value)
		}
	}
	c.NwdafEvents = normalized
	return errors.Join(errs...)
}

func (c *MLAnalyticsInfoConfig) normalizeAndValidate() error {
	errs := []error{
		c.normalizeAnalyticsIDs(),
		c.normalizeSNSSAIs(),
		c.normalizeTrackingAreas(),
	}
	if c.MLModelInteroperabilityInfo != nil {
		c.MLModelInteroperabilityInfo.VendorList = normalizeStrings(c.MLModelInteroperabilityInfo.VendorList)
	}
	errs = append(errs, c.normalizeFLFields())
	return errors.Join(errs...)
}

func (c *MLAnalyticsInfoConfig) normalizeAnalyticsIDs() error {
	c.MLAnalyticsIDs = normalizeSorted(c.MLAnalyticsIDs)
	if len(c.MLAnalyticsIDs) == 0 {
		return errors.New("mlAnalyticsIds must contain at least one entry")
	}
	var errs []error
	for index, event := range c.MLAnalyticsIDs {
		if event != models.NwdafEvent_UE_COMMUNICATION && string(event) != NwdafExperimentalEventImageClass {
			errs = append(errs, fmt.Errorf("mlAnalyticsIds[%d] %q is not supported by the current runtime", index, event))
		}
	}
	return errors.Join(errs...)
}

func (c *MLAnalyticsInfoConfig) normalizeSNSSAIs() error {
	var errs []error
	for index := range c.SNSSAIList {
		snssai := &c.SNSSAIList[index]
		snssai.Sd = strings.ToUpper(strings.TrimSpace(snssai.Sd))
		if snssai.Sst < 0 || snssai.Sst > 255 {
			errs = append(errs, fmt.Errorf("snssaiList[%d].sst must be between 0 and 255", index))
		}
		if snssai.Sd != "" && !sdPattern.MatchString(snssai.Sd) {
			errs = append(errs, fmt.Errorf("snssaiList[%d].sd must contain six hexadecimal digits", index))
		}
	}
	slices.SortFunc(c.SNSSAIList, func(left, right models.Snssai) int {
		if left.Sst != right.Sst {
			return int(left.Sst - right.Sst)
		}
		return strings.Compare(left.Sd, right.Sd)
	})
	c.SNSSAIList = slices.Compact(c.SNSSAIList)
	return errors.Join(errs...)
}

func (c *MLAnalyticsInfoConfig) normalizeTrackingAreas() error {
	var errs []error
	for index := range c.TrackingAreaList {
		tai := &c.TrackingAreaList[index]
		tai.Tac = strings.ToUpper(strings.TrimSpace(tai.Tac))
		if tai.PlmnId == nil {
			errs = append(errs, fmt.Errorf("trackingAreaList[%d].plmnId is required", index))
			continue
		}
		tai.PlmnId.Mcc = strings.TrimSpace(tai.PlmnId.Mcc)
		tai.PlmnId.Mnc = strings.TrimSpace(tai.PlmnId.Mnc)
		if !mccPattern.MatchString(tai.PlmnId.Mcc) {
			errs = append(errs, fmt.Errorf("trackingAreaList[%d].plmnId.mcc must contain three digits", index))
		}
		if !mncPattern.MatchString(tai.PlmnId.Mnc) {
			errs = append(errs, fmt.Errorf("trackingAreaList[%d].plmnId.mnc must contain two or three digits", index))
		}
		if !tacPattern.MatchString(tai.Tac) {
			errs = append(errs, fmt.Errorf("trackingAreaList[%d].tac must contain four or six hexadecimal digits", index))
		}
	}
	slices.SortFunc(c.TrackingAreaList, func(left, right models.Tai) int {
		return strings.Compare(taiSortKey(left), taiSortKey(right))
	})
	c.TrackingAreaList = slices.CompactFunc(c.TrackingAreaList, func(left, right models.Tai) bool {
		return taiSortKey(left) == taiSortKey(right)
	})
	return errors.Join(errs...)
}

func (c *MLAnalyticsInfoConfig) normalizeFLFields() error {
	var errs []error
	c.NFTypeList = normalizeSorted(c.NFTypeList)
	for index, nfType := range c.NFTypeList {
		if nfType != models.NrfNfManagementNfType_UPF {
			errs = append(errs, fmt.Errorf(
				"nfTypeList[%d] %q is not supported as a local training data source",
				index,
				nfType,
			))
		}
	}
	c.NFSetIDList = normalizeStrings(c.NFSetIDList)
	c.FLCapabilityType = strings.TrimSpace(c.FLCapabilityType)
	if c.FLCapabilityType == "" &&
		(c.FLTimeInterval != nil || len(c.NFTypeList) > 0 || len(c.NFSetIDList) > 0) {
		errs = append(errs, errors.New("flTimeInterval, nfTypeList and nfSetIdList require flCapabilityType"))
	}
	return errors.Join(errs...)
}

// normalizeSorted trims, sorts, and de-duplicates string-valued enumerations.
// A nil input stays nil so that an omitted list is not advertised as empty.
func normalizeSorted[T ~string](values []T) []T {
	if values == nil {
		return nil
	}
	normalized := make([]T, 0, len(values))
	for _, value := range values {
		normalized = append(normalized, T(strings.TrimSpace(string(value))))
	}
	slices.Sort(normalized)
	return slices.Compact(normalized)
}

func normalizeStrings(values []string) []string {
	return normalizeSorted(values)
}

func taiSortKey(value models.Tai) string {
	if value.PlmnId == nil {
		return "\x00" + value.Tac
	}
	return value.PlmnId.Mcc + "\x00" + value.PlmnId.Mnc + "\x00" + value.Tac + "\x00" + value.Nid
}

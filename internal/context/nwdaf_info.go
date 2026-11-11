package context

import (
	"errors"
	"fmt"
	"slices"

	compatnrf "github.com/free5gc/nwdaf/internal/compat/nrf"
	"github.com/free5gc/nwdaf/pkg/factory"
	"github.com/free5gc/openapi/models"
)

// NwdafInfoFromConfig converts the configured nwdafInfo into the Release 18
// profile type and applies the Release 18 field rules that the configuration
// format does not express. It returns nil when nwdafInfo is not configured.
func NwdafInfoFromConfig(
	info *factory.NwdafInfoConfig,
	serviceNames []models.ServiceName,
) (*compatnrf.NwdafInfo, error) {
	if info == nil {
		return nil, nil
	}
	value := &compatnrf.NwdafInfo{
		NwdafInfo: models.NwdafInfo{NwdafEvents: info.NwdafEvents},
	}
	var errs []error
	if info.MLAnalyticsList != nil {
		value.MLAnalyticsList = make([]compatnrf.MLAnalyticsInfo, len(info.MLAnalyticsList))
	}
	for index, entry := range info.MLAnalyticsList {
		converted := mlAnalyticsInfoFromConfig(entry)
		if converted.FLCapabilityType != "" && !compatnrf.IsKnownFLCapability(converted.FLCapabilityType) {
			errs = append(errs, fmt.Errorf(
				"nwdafInfo.mlAnalyticsList[%d]: flCapabilityType %q is not a supported Release 18 value",
				index,
				converted.FLCapabilityType,
			))
		}
		if err := compatnrf.ValidateMLAnalyticsInfo(converted); err != nil {
			errs = append(errs, fmt.Errorf("nwdafInfo.mlAnalyticsList[%d]: %w", index, err))
		}
		value.MLAnalyticsList[index] = converted
	}
	if slices.Contains(serviceNames, nwdafMLModelTrainingServiceName) && !advertisesFLClient(value) {
		errs = append(errs, errors.New("serviceNameList nnwdaf-mlmodeltraining requires FL_CLIENT capability"))
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return value, nil
}

func mlAnalyticsInfoFromConfig(entry factory.MLAnalyticsInfoConfig) compatnrf.MLAnalyticsInfo {
	var interoperability *compatnrf.MLModelInteroperabilityInfo
	if entry.MLModelInteroperabilityInfo != nil {
		interoperability = &compatnrf.MLModelInteroperabilityInfo{
			VendorList: append([]string(nil), entry.MLModelInteroperabilityInfo.VendorList...),
		}
	}
	return compatnrf.MLAnalyticsInfo{
		MLAnalyticsIDs:              append([]models.NwdafEvent(nil), entry.MLAnalyticsIDs...),
		SNSSAIList:                  append([]models.Snssai(nil), entry.SNSSAIList...),
		TrackingAreaList:            append([]models.Tai(nil), entry.TrackingAreaList...),
		MLModelInteroperabilityInfo: interoperability,
		FLCapabilityType:            compatnrf.FLCapabilityType(entry.FLCapabilityType),
		FLTimeInterval:              entry.FLTimeInterval,
		NFTypeList:                  append([]models.NrfNfManagementNfType(nil), entry.NFTypeList...),
		NFSetIDList:                 append([]string(nil), entry.NFSetIDList...),
	}
}

func advertisesFLClient(info *compatnrf.NwdafInfo) bool {
	return slices.ContainsFunc(info.MLAnalyticsList, func(entry compatnrf.MLAnalyticsInfo) bool {
		return entry.FLCapabilityType == compatnrf.FLCapabilityTypeClient ||
			entry.FLCapabilityType == compatnrf.FLCapabilityTypeServerAndClient
	})
}

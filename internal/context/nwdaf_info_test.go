package context

import (
	"strings"
	"testing"

	compatnrf "github.com/free5gc/nwdaf/internal/compat/nrf"
	"github.com/free5gc/nwdaf/pkg/factory"
	"github.com/free5gc/openapi/models"
)

func TestNwdafInfoFromConfigAppliesRelease18Rules(t *testing.T) {
	training := []models.ServiceName{nwdafMLModelTrainingServiceName}
	tests := []struct {
		name     string
		info     factory.MLAnalyticsInfoConfig
		services []models.ServiceName
		wantErr  string
	}{
		{name: "known capability", info: factory.MLAnalyticsInfoConfig{FLCapabilityType: "FL_CLIENT"}, services: training},
		{
			name:    "unknown capability",
			info:    factory.MLAnalyticsInfoConfig{FLCapabilityType: "FL_ROOT"},
			wantErr: `flCapabilityType "FL_ROOT" is not a supported Release 18 value`,
		},
		{
			name: "invalid vendor ID",
			info: factory.MLAnalyticsInfoConfig{
				MLModelInteroperabilityInfo: &factory.MLModelInteroperabilityConfig{VendorList: []string{"vendor"}},
			},
			wantErr: "six-digit Vendor ID",
		},
		{
			name:     "training requires an FL client",
			info:     factory.MLAnalyticsInfoConfig{FLCapabilityType: "FL_SERVER"},
			services: training,
			wantErr:  "requires FL_CLIENT capability",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			test.info.MLAnalyticsIDs = []models.NwdafEvent{models.NwdafEvent_UE_COMMUNICATION}
			info, err := NwdafInfoFromConfig(
				&factory.NwdafInfoConfig{MLAnalyticsList: []factory.MLAnalyticsInfoConfig{test.info}},
				test.services,
			)
			if test.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantErr) {
					t.Fatalf("NwdafInfoFromConfig() error = %v, want %q", err, test.wantErr)
				}
				return
			}
			if err != nil || info.MLAnalyticsList[0].FLCapabilityType != compatnrf.FLCapabilityTypeClient {
				t.Fatalf("NwdafInfoFromConfig() = %+v, %v", info, err)
			}
		})
	}
}

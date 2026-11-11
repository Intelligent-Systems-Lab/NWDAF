package mlmodeltraining

import "testing"

func TestFLPreparationStatusReportOnlyNotificationIsRejected(t *testing.T) {
	t.Parallel()

	_, err := ParseNwdafMLModelTrainNotif([]byte(`{
		"notifCorreId":"preparation-client-a",
		"mlCorreId":"fl-process-001",
		"statusReport":{
			"trainInDataInfo":{"samplRatio":100}
		}
	}`))
	if err == nil {
		t.Fatal("statusReport-only preparation notification unexpectedly passed validation")
	}
}

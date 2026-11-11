package message

const (
	eventsAPI    = "TS29520_Nnwdaf_EventsSubscription.yaml"
	provisionAPI = "TS29520_Nnwdaf_MLModelProvision.yaml"
	monitorAPI   = "TS29520_Nnwdaf_MLModelMonitor.yaml"
	trainingAPI  = "TS29520_Nnwdaf_MLModelTraining.yaml"
)

// The supported features of the subscriptions that a POST creates (TS 29.520
// tables 5.1.6.2.2-1, 5.4.6.2.2-1 and 5.5.6.2.2-1).
var (
	eventsFeatures    = suppliedFeatures("supportedFeatures", "5.1.6.2.2-1")
	provisionFeatures = suppliedFeatures("suppFeats", "5.4.6.2.2-1")
	trainingFeatures  = suppliedFeatures("suppFeats", "5.5.6.2.2-1")
)

// The NWDAF messages. A request body that creates or replaces a resource
// differs from the representation in a response only where a clause tells
// them apart; the creation of a subscription and the reply to it carry its
// supported features.
var (
	EventsSubscriptionCreation = newMessage(eventsAPI, "NnwdafEventsSubscription",
		eventsSubscriptionRequest, eventsSubscription, eventsFeatures)
	EventsSubscriptionRequest = newMessage(eventsAPI, "NnwdafEventsSubscription",
		eventsSubscriptionRequest, eventsSubscription)
	EventsSubscriptionCreated = newMessage(eventsAPI, "NnwdafEventsSubscription", eventsSubscription, eventsFeatures)
	EventsSubscription        = newMessage(eventsAPI, "NnwdafEventsSubscription", eventsSubscription)
	EventsNotifications       = newArrayMessage(eventsAPI, "NnwdafEventsSubscriptionNotification",
		eventsNotifications)

	// ProvisionSubscriptionCreation is both the creation and its reply.
	ProvisionSubscriptionCreation = newMessage(provisionAPI, "NwdafMLModelProvSubsc",
		provisionSubscription, provisionFeatures)
	ProvisionSubscription  = newMessage(provisionAPI, "NwdafMLModelProvSubsc", provisionSubscription)
	ProvisionNotifications = newArrayMessage(provisionAPI, "NwdafMLModelProvNotif", provisionNotifications)

	MonitorRegistration = newMessage(monitorAPI, "MLModelMonitorReg")
	MonitorSubscription = newMessage(monitorAPI, "MLModelMonitorSub", monitorSubscription)
	MonitorNotification = newMessage(monitorAPI, "MLModelMonitorNotify", monitorNotification)

	TrainingSubscriptionCreation = newMessage(trainingAPI, "NwdafMLModelTrainSubsc",
		trainingSubscriptionRequest, trainingSubscriptionResource, trainingFeatures)
	TrainingSubscriptionRequest = newMessage(trainingAPI, "NwdafMLModelTrainSubsc",
		trainingSubscriptionRequest, trainingSubscriptionResource)
	TrainingSubscriptionCreated = newMessage(trainingAPI, "NwdafMLModelTrainSubsc",
		trainingSubscriptionResource, trainingFeatures)
	TrainingSubscription      = newMessage(trainingAPI, "NwdafMLModelTrainSubsc", trainingSubscriptionResource)
	TrainingSubscriptionPatch = newMessage(trainingAPI, "NwdafMLModelTrainSubscPatch",
		trainingSubscriptionPatch)
	TrainingNotification = newMessage(trainingAPI, "NwdafMLModelTrainNotif", trainingNotification)
)

// The messages of the other NFs that the backends reach through Go. Their
// single-message clauses are not checked.
var (
	SearchResult        = newMessage("TS29510_Nnrf_NFDiscovery.yaml", "SearchResult")
	GroupIdentifiers    = newMessage("TS29503_Nudm_SDM.yaml", "GroupIdentifiers")
	SmfRegistrationInfo = newMessage("TS29503_Nudm_UECM.yaml", "SmfRegistrationInfo")
	EventExposure       = newMessage("TS29508_Nsmf_EventExposure.yaml", "NsmfEventExposure")
	UPFNotification     = newMessage("TS29564_Nupf_EventExposure.yaml", "NotificationData")

	DataStoreRecord           = newMessage("TS29575_Nadrf_DataManagement.yaml", "NadrfDataStoreRecord")
	DataRetrievalSubscription = newMessage("TS29575_Nadrf_DataManagement.yaml",
		"NadrfDataRetrievalSubscription")
	MLModelStoreRecord   = newMessage("TS29575_Nadrf_MLModelManagement.yaml", "NadrfMLModelStoreRecord")
	MLModelDeleteResults = newArrayMessage("TS29575_Nadrf_MLModelManagement.yaml", "MLModelDelResult")
)

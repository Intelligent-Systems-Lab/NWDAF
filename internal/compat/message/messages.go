package message

import (
	"github.com/free5gc/openapi/models"
)

// The NWDAF messages (TS 29.520). A subscription, its creation and its
// representation in a response are one message.
var (
	EventsSubscription = Message[models.NnwdafEventsSubscription]{
		missing: func(s *models.NnwdafEventsSubscription) []string {
			return absent(ie{"eventSubscriptions", s.EventSubscriptions == nil})
		},
	}
	EventsNotifications = Message[[]models.NnwdafEventsSubscriptionNotification]{
		missing: func(n *[]models.NnwdafEventsSubscriptionNotification) []string {
			return eachMissing(*n, func(item *models.NnwdafEventsSubscriptionNotification) []string {
				return absent(ie{"subscriptionId", item.SubscriptionId == ""})
			})
		},
	}

	ProvisionSubscription = Message[models.NwdafMlModelProvSubsc]{
		missing: func(s *models.NwdafMlModelProvSubsc) []string {
			return absent(ie{"mLEventSubscs", s.MLEventSubscs == nil}, ie{"notifUri", s.NotifUri == ""})
		},
	}
	ProvisionNotifications = Message[[]models.NwdafMlModelProvNotif]{
		missing: func(n *[]models.NwdafMlModelProvNotif) []string {
			return eachMissing(*n, func(item *models.NwdafMlModelProvNotif) []string {
				return absent(ie{"eventNotifs", item.EventNotifs == nil}, ie{"subscriptionId", item.SubscriptionId == ""})
			})
		},
	}

	MonitorRegistration = Message[MLModelMonitorReg]{
		missing: func(r *MLModelMonitorReg) []string {
			return absent(ie{"modelId", r.ModelId == nil})
		},
	}
	MonitorSubscription = Message[MLModelMonitorSub]{
		missing: func(s *MLModelMonitorSub) []string {
			return absent(ie{"modelIds", s.ModelIds == nil}, ie{"notificationUri", s.NotificationUri == ""},
				ie{"notifCorrId", s.NotifCorrId == ""})
		},
	}
	MonitorNotification = Message[MLModelMonitorNotify]{
		missing: func(n *MLModelMonitorNotify) []string {
			return absent(ie{"notifCorrId", n.NotifCorrId == ""})
		},
	}

	TrainingSubscription = Message[NwdafMLModelTrainSubsc]{
		missing: func(s *NwdafMLModelTrainSubsc) []string {
			return absent(ie{"mLEventSubscs", s.MLEventSubscs == nil}, ie{"notifUri", s.NotifUri == ""},
				ie{"notifCorreId", s.NotifCorreId == ""})
		},
	}
	TrainingSubscriptionPatch = Message[object]{}
	TrainingNotification      = Message[NwdafMLModelTrainNotif]{
		missing: func(n *NwdafMLModelTrainNotif) []string {
			return absent(ie{"notifCorreId", n.NotifCorreId == ""})
		},
	}
)

// The messages of the other NFs that Go reaches for itself or for a backend.
var (
	SearchResult        = Message[models.SearchResult]{}
	GroupIdentifiers    = Message[models.UdmSdmGroupIdentifiers]{}
	SmfRegistrationInfo = Message[models.SmfRegistrationInfo]{}
	EventExposure       = Message[models.NsmfEventExposure]{
		missing: func(s *models.NsmfEventExposure) []string {
			return absent(ie{"notifId", s.NotifId == ""}, ie{"notifUri", s.NotifUri == ""},
				ie{"eventSubs", s.EventSubs == nil})
		},
	}
	UPFNotification = Message[NotificationData]{
		missing: func(n *NotificationData) []string {
			return absent(ie{"notificationItems", n.NotificationItems == nil})
		},
	}

	DataStoreRecord           = Message[object]{}
	DataRetrievalSubscription = Message[NadrfDataRetrievalSubscription]{
		missing: func(s *NadrfDataRetrievalSubscription) []string {
			return absent(ie{"notifCorrId", s.NotifCorrId == ""}, ie{"notificationURI", s.NotificationURI == ""},
				ie{"timePeriod", s.TimePeriod == nil})
		},
	}
	MLModelStoreRecord   = Message[object]{}
	MLModelDeleteResults = Message[[]object]{}
)

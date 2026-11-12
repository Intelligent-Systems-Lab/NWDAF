package sbi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/free5gc/nwdaf/internal/compat/message"
	"github.com/free5gc/nwdaf/internal/sbi/processor"
	"github.com/free5gc/openapi/models"
)

const mlModelMonitorServiceName models.ServiceName = "nnwdaf-mlmodelmonitor"

func (s *Server) getMLModelProvisionRoutes() []Route {
	return []Route{
		{
			Name: "CreateNWDAFMLModelProvisionSubscription", Method: http.MethodPost,
			Pattern: "/subscriptions", APIFunc: s.HandleCreateMLModelProvision,
		},
		{
			Name: "ReplaceNWDAFMLModelProvisionSubscription", Method: http.MethodPut,
			Pattern: "/subscriptions/:subscriptionId", APIFunc: s.HandleReplaceMLModelProvision,
		},
		{
			Name: "DeleteNWDAFMLModelProvisionSubscription", Method: http.MethodDelete,
			Pattern: "/subscriptions/:subscriptionId", APIFunc: s.HandleDeleteMLModelProvision,
		},
	}
}

func (s *Server) getMLModelMonitorRoutes() []Route {
	return []Route{
		{
			Name: "CreateNWDAFMLModelMonitoringRegistration", Method: http.MethodPost,
			Pattern: "/registrations", APIFunc: s.HandleCreateMLModelMonitorRegistration,
		},
		{
			Name: "DeleteNWDAFMLModelMonitoringRegistration", Method: http.MethodDelete,
			Pattern: "/registrations/:registrationId", APIFunc: s.HandleDeleteMLModelMonitorRegistration,
		},
		{
			Name: "CreateNWDAFMLModelMonitoringSubscription", Method: http.MethodPost,
			Pattern: "/subscriptions", APIFunc: s.HandleCreateMLModelMonitorSubscription,
		},
		{
			Name: "ReplaceNWDAFMLModelMonitoringSubscription", Method: http.MethodPut,
			Pattern: "/subscriptions/:subscriptionId", APIFunc: s.HandleReplaceMLModelMonitorSubscription,
		},
		{
			Name: "DeleteNWDAFMLModelMonitoringSubscription", Method: http.MethodDelete,
			Pattern: "/subscriptions/:subscriptionId", APIFunc: s.HandleDeleteMLModelMonitorSubscription,
		},
	}
}

func (s *Server) HandleCreateMLModelProvision(c *gin.Context) {
	s.forwardWithBody(c, processor.ProvisionSubscribe, jsonMediaType, message.ProvisionSubscription.Check)
}

func (s *Server) HandleReplaceMLModelProvision(c *gin.Context) {
	s.forwardWithBody(c, processor.ProvisionUpdate, jsonMediaType, message.ProvisionSubscription.Check)
}

func (s *Server) HandleDeleteMLModelProvision(c *gin.Context) {
	s.forward(c, processor.ProvisionUnsubscribe, nil)
}

func (s *Server) HandleCreateMLModelMonitorRegistration(c *gin.Context) {
	s.forwardWithBody(c, processor.MonitorRegister, jsonMediaType, message.MonitorRegistration.Check)
}

func (s *Server) HandleDeleteMLModelMonitorRegistration(c *gin.Context) {
	s.forward(c, processor.MonitorDeregister, nil)
}

func (s *Server) HandleCreateMLModelMonitorSubscription(c *gin.Context) {
	s.forwardWithBody(c, processor.MonitorSubscribe, jsonMediaType, message.MonitorSubscription.Check)
}

func (s *Server) HandleReplaceMLModelMonitorSubscription(c *gin.Context) {
	s.forwardWithBody(c, processor.MonitorUpdate, jsonMediaType, message.MonitorSubscription.Check)
}

func (s *Server) HandleDeleteMLModelMonitorSubscription(c *gin.Context) {
	s.forward(c, processor.MonitorUnsubscribe, nil)
}
